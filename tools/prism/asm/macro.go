package asm

import (
	"fmt"

	"github.com/PeteXC/picoMIPS-for-DE0-CV/tools/prism/isa"
)

// expander builds the instruction sequence for one source statement. Every
// instruction knows its own address, so a macro that ends in a branch computes
// the branch displacement from the branch's own position.
type expander struct {
	a     *assembler
	s     *stmt
	base  int
	res   resolver
	out   []isa.Inst
	grew  bool
	final bool // emit pass: unresolved symbols are errors, not "not yet known"
	err   error
}

func (e *expander) pc() int { return e.base + len(e.out)*isa.InstBytes }

func (e *expander) emit(name string, in isa.Inst) {
	in.Op = isa.MustLookup(name)
	e.out = append(e.out, in)
}

func (e *expander) fail(format string, args ...any) {
	if e.err == nil {
		e.err = fmt.Errorf(format, args...)
	}
}

// reg returns operand i as a register number.
func (e *expander) reg(i int) uint8 {
	if i >= len(e.s.ops) {
		e.fail("%s: missing operand %d", e.s.mnem, i+1)
		return 0
	}
	op := e.s.ops[i]
	if op.kind != opReg {
		e.fail("%s: operand %d (%s) must be a register", e.s.mnem, i+1, op.text)
		return 0
	}
	return op.reg
}

// value returns operand i as an integer, and whether it is known yet.
func (e *expander) value(i int) (int, bool) {
	if i >= len(e.s.ops) {
		e.fail("%s: missing operand %d", e.s.mnem, i+1)
		return 0, true
	}
	op := e.s.ops[i]
	if op.kind == opReg {
		e.fail("%s: operand %d must be a value, not a register", e.s.mnem, i+1)
		return 0, true
	}
	if op.off == nil {
		return 0, true
	}
	v, ok, err := op.off.eval(e.res)
	if err != nil {
		e.fail("%s: %v", e.s.mnem, err)
		return 0, true
	}
	if !ok && e.final {
		e.fail("%s: unresolved symbol in %q", e.s.mnem, op.text)
		return 0, true
	}
	return v, ok
}

// mem returns operand i as an (offset, base register) pair. A bare expression
// is accepted and treated as an absolute address off x0.
func (e *expander) mem(i int) (int, bool, uint8) {
	if i >= len(e.s.ops) {
		e.fail("%s: missing operand %d", e.s.mnem, i+1)
		return 0, true, 0
	}
	op := e.s.ops[i]
	switch op.kind {
	case opMem:
		if op.off == nil {
			return 0, true, op.reg
		}
		v, ok, err := op.off.eval(e.res)
		if err != nil {
			e.fail("%s: %v", e.s.mnem, err)
			return 0, true, op.reg
		}
		if !ok && e.final {
			e.fail("%s: unresolved symbol in %q", e.s.mnem, op.text)
			return 0, true, op.reg
		}
		return v, ok, op.reg
	case opExpr:
		v, ok, err := op.off.eval(e.res)
		if err != nil {
			e.fail("%s: %v", e.s.mnem, err)
			return 0, true, isa.RegZero
		}
		if !ok && e.final {
			e.fail("%s: unresolved symbol in %q", e.s.mnem, op.text)
			return 0, true, isa.RegZero
		}
		return v, ok, isa.RegZero
	}
	e.fail("%s: operand %d must be offset(register)", e.s.mnem, i+1)
	return 0, true, 0
}

func (e *expander) wantOperands(n int) bool {
	if len(e.s.ops) != n {
		e.fail("%s takes %d operand(s), got %d", e.s.mnem, n, len(e.s.ops))
		return false
	}
	return true
}

func toSigned8(v int) int {
	v &= 0xFF
	if v >= 0x80 {
		v -= 0x100
	}
	return v
}

// li loads a 16-bit constant, in one instruction when it fits in a signed byte.
// The two-instruction decision is latched in the statement so that a symbol
// whose value is not known during the first layout pass cannot make the
// statement shrink later (which would break relaxation).
func (e *expander) li(rd uint8, v int, known bool) {
	if !known || v < -128 || v > 127 {
		e.s.liTwo = true
	}
	if !e.s.liTwo {
		e.emit("li", isa.Inst{Rd: rd, Imm: v})
		return
	}
	e.emit("li", isa.Inst{Rd: rd, Imm: toSigned8(v)})
	e.emit("lhi", isa.Inst{Rd: rd, Imm: toSigned8((v >> 8) & 0xFF)})
}

// branch emits a conditional branch, growing to an inverted branch over an
// unconditional jump when the target is out of reach.
func (e *expander) branch(op string, rs1, rs2 uint8, target int, known bool) {
	inverse := map[string]string{"beq": "bne", "bne": "beq"}[op]
	if !e.s.long {
		off := 0
		if known {
			off = target - e.pc()
		}
		if !known || isa.MustLookup(op).Imm.Fits(off) {
			e.emit(op, isa.Inst{Rs1: rs1, Rs2: rs2, Imm: off})
			return
		}
		// Out of reach: latch the long form and report growth so the layout
		// pass runs again.
		e.s.long = true
		e.grew = true
	}
	// Long form: skip the jump when the (inverted) condition holds.
	e.emit(inverse, isa.Inst{Rs1: rs1, Rs2: rs2, Imm: 2 * isa.InstBytes})
	jumpOff := 0
	if known {
		jumpOff = target - e.pc()
	}
	if known && !isa.MustLookup("j").Imm.Fits(jumpOff) {
		e.fail("branch target 0x%04X is %d bytes away, out of reach even for a long branch", target, jumpOff)
	}
	e.emit("j", isa.Inst{Imm: jumpOff})
}

// callFar emits a call, falling back to an indirect jump through t1 when the
// target is beyond the +-2 KiB reach of jal. This is the only macro that grows
// a call, and the only reason `call` is documented as clobbering t1.
func (e *expander) callFar(target int, known bool) {
	if !e.s.long {
		off := 0
		if known {
			off = target - e.pc()
		}
		if !known || isa.MustLookup("jal").Imm.Fits(off) {
			e.emit("jal", isa.Inst{Imm: off})
			return
		}
		e.s.long = true
		e.grew = true
	}
	e.li(isa.RegT1, target, known)
	e.emit("jalr", isa.Inst{Rd: isa.RegRA, Rs1: isa.RegT1})
}

// jump emits j/jal to an absolute target.
func (e *expander) jump(op string, target int, known bool) {
	off := 0
	if known {
		off = target - e.pc()
	}
	if known && !isa.MustLookup(op).Imm.Fits(off) {
		e.fail("%s target 0x%04X is %d bytes away; the jump displacement is limited to +-2 KiB", op, target, off)
	}
	e.emit(op, isa.Inst{Imm: off})
}

// expansionFor returns the instructions a statement assembles to. It also
// reports whether a relaxation decision changed, which forces another layout
// pass.
func (a *assembler) expansionFor(s *stmt, addr int, res resolver) ([]isa.Inst, bool, error) {
	return a.expandStmt(s, addr, res, false)
}

// expansionForEmit is expansionFor for the final pass, where a symbol that is
// still unknown is an error rather than a forward reference.
func (a *assembler) expansionForEmit(s *stmt, addr int, res resolver) ([]isa.Inst, bool, error) {
	return a.expandStmt(s, addr, res, true)
}

func (a *assembler) expandStmt(s *stmt, addr int, res resolver, final bool) ([]isa.Inst, bool, error) {
	e := &expander{a: a, s: s, base: addr, res: res, final: final}
	e.expand()
	if e.err != nil {
		return nil, e.grew, e.err
	}
	return e.out, e.grew, nil
}

func (e *expander) expand() {
	switch e.s.mnem {
	// ---- macros -------------------------------------------------------
	case "nop":
		if e.wantOperands(0) {
			e.emit("add", isa.Inst{})
		}
	case "mv", "move":
		if e.wantOperands(2) {
			e.emit("addi", isa.Inst{Rd: e.reg(0), Rs1: e.reg(1), Imm: 0})
		}
	case "not":
		if e.wantOperands(2) {
			e.emit("nor", isa.Inst{Rd: e.reg(0), Rs1: e.reg(1), Rs2: isa.RegZero})
		}
	case "neg":
		if e.wantOperands(2) {
			e.emit("sub", isa.Inst{Rd: e.reg(0), Rs1: isa.RegZero, Rs2: e.reg(1)})
		}
	case "snez":
		if e.wantOperands(2) {
			e.emit("sltu", isa.Inst{Rd: e.reg(0), Rs1: isa.RegZero, Rs2: e.reg(1)})
		}
	case "seqz":
		if e.wantOperands(2) {
			rd, rs := e.reg(0), e.reg(1)
			e.li(isa.RegT1, 1, true)
			e.emit("sltu", isa.Inst{Rd: rd, Rs1: rs, Rs2: isa.RegT1})
		}
	case "la":
		if e.wantOperands(2) {
			rd := e.reg(0)
			v, known := e.value(1)
			e.s.liTwo = true // an address always needs both halves
			e.li(rd, v, known)
		}
	case "ret":
		if e.wantOperands(0) {
			e.emit("jalr", isa.Inst{Rd: isa.RegZero, Rs1: isa.RegRA})
		}
	case "jr":
		if e.wantOperands(1) {
			e.emit("jalr", isa.Inst{Rd: isa.RegZero, Rs1: e.reg(0)})
		}
	case "call":
		if e.wantOperands(1) {
			target, known := e.value(0)
			e.callFar(target, known)
		}
	case "beqz", "bnez":
		if e.wantOperands(2) {
			op := "beq"
			if e.s.mnem == "bnez" {
				op = "bne"
			}
			rs := e.reg(0)
			target, known := e.value(1)
			e.branch(op, rs, isa.RegZero, target, known)
		}
	case "blt", "bge", "bltu", "bgeu", "bgt", "ble", "bgtu", "bleu":
		e.orderedBranch()
	case "xori":
		if e.wantOperands(3) {
			rd, rs := e.reg(0), e.reg(1)
			v, known := e.value(2)
			e.li(isa.RegT1, v, known)
			e.emit("xor", isa.Inst{Rd: rd, Rs1: rs, Rs2: isa.RegT1})
		}
	case "sltiu":
		if e.wantOperands(3) {
			rd, rs := e.reg(0), e.reg(1)
			v, known := e.value(2)
			e.li(isa.RegT1, v, known)
			e.emit("sltu", isa.Inst{Rd: rd, Rs1: rs, Rs2: isa.RegT1})
		}
	case "lbu":
		if e.wantOperands(2) {
			rd := e.reg(0)
			off, _, base := e.mem(1)
			e.emit("lb", isa.Inst{Rd: rd, Rs1: base, Imm: off})
			e.emit("slli", isa.Inst{Rd: rd, Rs1: rd, Imm: 8})
			e.emit("srli", isa.Inst{Rd: rd, Rs1: rd, Imm: 8})
		}
	case "push":
		if e.wantOperands(1) {
			rs := e.reg(0)
			e.emit("addi", isa.Inst{Rd: isa.RegSP, Rs1: isa.RegSP, Imm: -2})
			e.emit("sw", isa.Inst{Rs2: rs, Rs1: isa.RegSP, Imm: 0})
		}
	case "pop":
		if e.wantOperands(1) {
			rd := e.reg(0)
			e.emit("lw", isa.Inst{Rd: rd, Rs1: isa.RegSP, Imm: 0})
			e.emit("addi", isa.Inst{Rd: isa.RegSP, Rs1: isa.RegSP, Imm: 2})
		}

	// ---- architectural instructions -----------------------------------
	default:
		e.expandReal()
	}
}

// orderedBranch implements blt/bge/bgt/ble and their unsigned forms with
// slt/sltu into t1 followed by an equality branch.
func (e *expander) orderedBranch() {
	if !e.wantOperands(3) {
		return
	}
	rs1, rs2 := e.reg(0), e.reg(1)
	target, known := e.value(2)

	unsigned := false
	branchOp := "bne" // branch when slt is true
	switch e.s.mnem {
	case "blt":
	case "bltu":
		unsigned = true
	case "bge":
		branchOp = "beq"
	case "bgeu":
		branchOp, unsigned = "beq", true
	case "bgt":
		rs1, rs2 = rs2, rs1
	case "bgtu":
		rs1, rs2, unsigned = rs2, rs1, true
	case "ble":
		rs1, rs2, branchOp = rs2, rs1, "beq"
	case "bleu":
		rs1, rs2, branchOp, unsigned = rs2, rs1, "beq", true
	}
	cmp := "slt"
	if unsigned {
		cmp = "sltu"
	}
	e.emit(cmp, isa.Inst{Rd: isa.RegT1, Rs1: rs1, Rs2: rs2})
	e.branch(branchOp, isa.RegT1, isa.RegZero, target, known)
}

// expandReal encodes a real instruction from its operands, using the argument
// list in the ISA table.
func (e *expander) expandReal() {
	op, ok := isa.Lookup(e.s.mnem)
	if !ok {
		e.fail("unknown instruction or macro %q", e.s.mnem)
		return
	}
	if !e.wantOperands(len(op.Args)) {
		return
	}

	// li is the one instruction with a macro form: a constant that does not fit
	// in a signed byte becomes li+lhi.
	if op.Name == "li" {
		rd := e.reg(0)
		v, known := e.value(1)
		if known && (v < -32768 || v > 65535) {
			e.fail("li: constant %d does not fit in 16 bits", v)
			return
		}
		e.li(rd, v, known)
		return
	}

	in := isa.Inst{}
	argIdx := 0
	for _, kind := range op.Args {
		switch kind {
		case isa.ArgRd:
			in.Rd = e.reg(argIdx)
		case isa.ArgRs1:
			in.Rs1 = e.reg(argIdx)
		case isa.ArgRs2:
			in.Rs2 = e.reg(argIdx)
		case isa.ArgMemRef:
			off, _, base := e.mem(argIdx)
			in.Rs1 = base
			in.Imm = off
		case isa.ArgImm:
			v, known := e.value(argIdx)
			if op.Imm != nil && op.Imm.PCRel {
				switch op.Name {
				case "beq", "bne":
					// Handled below, where relaxation can grow the statement.
					e.branch(op.Name, in.Rs1, in.Rs2, v, known)
					return
				default:
					e.jump(op.Name, v, known)
					return
				}
			}
			if op.Name == "lhi" {
				v = toSigned8(v)
			}
			in.Imm = v
		}
		argIdx++
	}
	e.emit(op.Name, in)
}
