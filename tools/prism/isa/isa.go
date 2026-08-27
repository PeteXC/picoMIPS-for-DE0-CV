// Package isa is the single source of truth for the PRISM-16 instruction set:
// register names, encoding formats, and the instruction table. The assembler,
// disassembler, emulator and compiler all encode through this package, and the
// SystemVerilog decoder header is generated from it (see EmitSystemVerilog), so
// hardware and software cannot drift apart.
//
// The architecture is specified in docs/prism16-isa.md.
package isa

import (
	"fmt"
	"strings"
)

// Architectural constants.
const (
	InstBytes  = 2      // every instruction is exactly one 16-bit word
	NumRegs    = 8      // x0..x7, x0 hardwired to zero
	WordBits   = 16     // data path width
	MMIOBase   = 0xFF00 // start of the memory-mapped I/O window
	CodeBase   = 0x0000 // reset vector; code and rodata live here
	DataBase   = 0x8000 // read/write data in the reference SoC
	ShamtMask  = 0x000F // only the low 4 bits of a shift amount are used
	AddrMask   = 0xFFFF // 64 KiB address space
	ResetPC    = 0x0000
	StackTop   = 0xC000 // default initial sp in the reference environment
	MMIOLED    = 0xFF00
	MMIOSwitch = 0xFF02
	MMIOUart   = 0xFF04
	MMIOCycleL = 0xFF06
	MMIOCycleH = 0xFF08
	MMIOHex    = 0xFF0A
)

// ecall numbers understood by the reference emulator (a0 selects, a1 argument).
const (
	SysExit    = 0
	SysPutchar = 1
	SysGetchar = 2
)

// Register numbers, by role.
const (
	RegZero = 0
	RegRA   = 1
	RegSP   = 2
	RegA0   = 3
	RegA1   = 4
	RegT0   = 5
	RegT1   = 6
	RegS0   = 7
)

// ABINames maps a register number to its canonical ABI name.
var ABINames = [NumRegs]string{"zero", "ra", "sp", "a0", "a1", "t0", "t1", "s0"}

// regAliases lists every spelling the assembler accepts for a register.
var regAliases = map[string]int{
	"x0": 0, "x1": 1, "x2": 2, "x3": 3, "x4": 4, "x5": 5, "x6": 6, "x7": 7,
	"zero": 0, "ra": 1, "sp": 2, "a0": 3, "a1": 4, "t0": 5, "t1": 6, "s0": 7,
	"fp": 7, // s0 doubles as the frame pointer
}

// LookupRegister resolves a register name (any accepted spelling) to its number.
func LookupRegister(name string) (int, bool) {
	r, ok := regAliases[strings.ToLower(name)]
	return r, ok
}

// RegName returns the ABI name of a register number.
func RegName(r uint8) string {
	if int(r) < len(ABINames) {
		return ABINames[r]
	}
	return fmt.Sprintf("x?%d", r)
}

// Format is an instruction encoding shape. See docs/prism16-isa.md §2.
type Format int

const (
	FormatR Format = iota // op | rd  | rs1 | rs2 | fn
	FormatI               // op | rd  | rs1 | imm6
	FormatS               // op | rs2 | rs1 | imm6
	FormatB               // op | rs2 | rs1 | imm6 (pc-relative, halfwords)
	FormatF               // op | rd  | rs1 | fn2 | shamt4
	FormatM               // op | rd  | h   | imm8
	FormatJ               // op | L   | imm11 (pc-relative, halfwords)
	FormatY               // op | rd  | rs1 | fn6
)

var formatNames = map[Format]string{
	FormatR: "R", FormatI: "I", FormatS: "S", FormatB: "B",
	FormatF: "F", FormatM: "M", FormatJ: "J", FormatY: "Y",
}

func (f Format) String() string { return formatNames[f] }

// Primary opcodes, instr[15:12].
const (
	OpALU  = 0x0
	OpALX  = 0x1
	OpADDI = 0x2
	OpANDI = 0x3
	OpORI  = 0x4
	OpSLTI = 0x5
	OpSHFI = 0x6
	OpLI   = 0x7
	OpLW   = 0x8
	OpSW   = 0x9
	OpLB   = 0xA
	OpSB   = 0xB
	OpBEQ  = 0xC
	OpBNE  = 0xD
	OpJAL  = 0xE
	OpSYS  = 0xF
)

// Secondary function codes for op=SYS (instr[5:0]).
const (
	SysFnJALR   = 0x00
	SysFnECALL  = 0x01
	SysFnEBREAK = 0x02
	SysFnHALT   = 0x03
)

// ArgKind describes one assembly-level operand of an instruction.
type ArgKind int

const (
	ArgRd     ArgKind = iota // destination register
	ArgRs1                   // first source register
	ArgRs2                   // second source register
	ArgImm                   // plain immediate or a label reference
	ArgMemRef                // "offset(base)" pair
)

// ImmSpec describes how an immediate is encoded.
type ImmSpec struct {
	Bits   int  // width of the encoded field
	Scale  int  // bytes (or units) per encoded step: 1 or 2
	Signed bool // sign-extended on decode
	PCRel  bool // immediate is relative to the address of the instruction
}

// Range returns the inclusive range of values (after scaling) the field holds.
func (s ImmSpec) Range() (lo, hi int) {
	if s.Signed {
		half := 1 << (s.Bits - 1)
		return -half * s.Scale, (half - 1) * s.Scale
	}
	return 0, ((1 << s.Bits) - 1) * s.Scale
}

// Fits reports whether v is representable, i.e. in range and correctly aligned.
func (s ImmSpec) Fits(v int) bool {
	lo, hi := s.Range()
	if v < lo || v > hi {
		return false
	}
	return v%s.Scale == 0
}

// Op is one architectural instruction: an encoding plus its assembly syntax.
type Op struct {
	Name   string
	Format Format
	Opcode uint16 // instr[15:12]
	Fn     uint16 // fn (R), fn2 (F), h (M), L (J) or fn6 (Y); 0 otherwise
	Args   []ArgKind
	Imm    *ImmSpec // nil when the instruction has no immediate
	Ext    string   // "" for the base ISA, "M" for the multiply extension
	Doc    string
}

// HasImm reports whether the instruction carries an immediate field.
func (o *Op) HasImm() bool { return o.Imm != nil }

var (
	immI     = ImmSpec{Bits: 6, Scale: 1, Signed: true}
	immWord  = ImmSpec{Bits: 6, Scale: 2, Signed: true}
	immShamt = ImmSpec{Bits: 4, Scale: 1, Signed: false}
	imm8     = ImmSpec{Bits: 8, Scale: 1, Signed: true}
	immBr    = ImmSpec{Bits: 6, Scale: 2, Signed: true, PCRel: true}
	immJump  = ImmSpec{Bits: 11, Scale: 2, Signed: true, PCRel: true}
)

func rrr() []ArgKind        { return []ArgKind{ArgRd, ArgRs1, ArgRs2} }
func rri() []ArgKind        { return []ArgKind{ArgRd, ArgRs1, ArgImm} }
func loadArgs() []ArgKind   { return []ArgKind{ArgRd, ArgMemRef} }
func storeArgs() []ArgKind  { return []ArgKind{ArgRs2, ArgMemRef} }
func branchArgs() []ArgKind { return []ArgKind{ArgRs1, ArgRs2, ArgImm} }

// Ops is the complete instruction table, in opcode order.
var Ops = []*Op{
	// op = 0x0: ALU, register-register
	{Name: "add", Format: FormatR, Opcode: OpALU, Fn: 0, Args: rrr(), Doc: "rd = rs1 + rs2"},
	{Name: "sub", Format: FormatR, Opcode: OpALU, Fn: 1, Args: rrr(), Doc: "rd = rs1 - rs2"},
	{Name: "and", Format: FormatR, Opcode: OpALU, Fn: 2, Args: rrr(), Doc: "rd = rs1 & rs2"},
	{Name: "or", Format: FormatR, Opcode: OpALU, Fn: 3, Args: rrr(), Doc: "rd = rs1 | rs2"},
	{Name: "xor", Format: FormatR, Opcode: OpALU, Fn: 4, Args: rrr(), Doc: "rd = rs1 ^ rs2"},
	{Name: "slt", Format: FormatR, Opcode: OpALU, Fn: 5, Args: rrr(), Doc: "rd = (rs1 < rs2) signed"},
	{Name: "sltu", Format: FormatR, Opcode: OpALU, Fn: 6, Args: rrr(), Doc: "rd = (rs1 < rs2) unsigned"},
	{Name: "nor", Format: FormatR, Opcode: OpALU, Fn: 7, Args: rrr(), Doc: "rd = ~(rs1 | rs2)"},

	// op = 0x1: shifts and multiply, register-register
	{Name: "sll", Format: FormatR, Opcode: OpALX, Fn: 0, Args: rrr(), Doc: "rd = rs1 << rs2[3:0]"},
	{Name: "srl", Format: FormatR, Opcode: OpALX, Fn: 1, Args: rrr(), Doc: "rd = rs1 >> rs2[3:0] logical"},
	{Name: "sra", Format: FormatR, Opcode: OpALX, Fn: 2, Args: rrr(), Doc: "rd = rs1 >> rs2[3:0] arithmetic"},
	{Name: "mul", Format: FormatR, Opcode: OpALX, Fn: 3, Args: rrr(), Ext: "M", Doc: "rd = low16(rs1 * rs2)"},
	{Name: "mulh", Format: FormatR, Opcode: OpALX, Fn: 4, Args: rrr(), Ext: "M", Doc: "rd = high16(rs1 * rs2) signed"},
	{Name: "mulhu", Format: FormatR, Opcode: OpALX, Fn: 5, Args: rrr(), Ext: "M", Doc: "rd = high16(rs1 * rs2) unsigned"},

	// op = 0x2..0x5: ALU, register-immediate
	{Name: "addi", Format: FormatI, Opcode: OpADDI, Args: rri(), Imm: &immI, Doc: "rd = rs1 + imm"},
	{Name: "andi", Format: FormatI, Opcode: OpANDI, Args: rri(), Imm: &immI, Doc: "rd = rs1 & imm"},
	{Name: "ori", Format: FormatI, Opcode: OpORI, Args: rri(), Imm: &immI, Doc: "rd = rs1 | imm"},
	{Name: "slti", Format: FormatI, Opcode: OpSLTI, Args: rri(), Imm: &immI, Doc: "rd = (rs1 < imm) signed"},

	// op = 0x6: shift-immediate
	{Name: "slli", Format: FormatF, Opcode: OpSHFI, Fn: 0, Args: rri(), Imm: &immShamt, Doc: "rd = rs1 << shamt"},
	{Name: "srli", Format: FormatF, Opcode: OpSHFI, Fn: 1, Args: rri(), Imm: &immShamt, Doc: "rd = rs1 >> shamt logical"},
	{Name: "srai", Format: FormatF, Opcode: OpSHFI, Fn: 2, Args: rri(), Imm: &immShamt, Doc: "rd = rs1 >> shamt arithmetic"},

	// op = 0x7: constant construction
	{Name: "li", Format: FormatM, Opcode: OpLI, Fn: 0, Args: []ArgKind{ArgRd, ArgImm}, Imm: &imm8, Doc: "rd = sext(imm8)"},
	{Name: "lhi", Format: FormatM, Opcode: OpLI, Fn: 1, Args: []ArgKind{ArgRd, ArgImm}, Imm: &imm8, Doc: "rd = (imm8 << 8) | (rd & 0xFF)"},

	// op = 0x8..0xB: loads and stores
	{Name: "lw", Format: FormatI, Opcode: OpLW, Args: loadArgs(), Imm: &immWord, Doc: "rd = mem16[rs1 + off]"},
	{Name: "sw", Format: FormatS, Opcode: OpSW, Args: storeArgs(), Imm: &immWord, Doc: "mem16[rs1 + off] = rs2"},
	{Name: "lb", Format: FormatI, Opcode: OpLB, Args: loadArgs(), Imm: &immI, Doc: "rd = sext(mem8[rs1 + off])"},
	{Name: "sb", Format: FormatS, Opcode: OpSB, Args: storeArgs(), Imm: &immI, Doc: "mem8[rs1 + off] = rs2[7:0]"},

	// op = 0xC, 0xD: conditional branches
	{Name: "beq", Format: FormatB, Opcode: OpBEQ, Args: branchArgs(), Imm: &immBr, Doc: "if rs1 == rs2: pc += off"},
	{Name: "bne", Format: FormatB, Opcode: OpBNE, Args: branchArgs(), Imm: &immBr, Doc: "if rs1 != rs2: pc += off"},

	// op = 0xE: jumps
	{Name: "j", Format: FormatJ, Opcode: OpJAL, Fn: 0, Args: []ArgKind{ArgImm}, Imm: &immJump, Doc: "pc += off"},
	{Name: "jal", Format: FormatJ, Opcode: OpJAL, Fn: 1, Args: []ArgKind{ArgImm}, Imm: &immJump, Doc: "ra = pc + 2; pc += off"},

	// op = 0xF: system escape
	{Name: "jalr", Format: FormatY, Opcode: OpSYS, Fn: SysFnJALR, Args: []ArgKind{ArgRd, ArgRs1}, Doc: "rd = pc + 2; pc = rs1 & ~1"},
	{Name: "ecall", Format: FormatY, Opcode: OpSYS, Fn: SysFnECALL, Args: nil, Doc: "environment call"},
	{Name: "ebreak", Format: FormatY, Opcode: OpSYS, Fn: SysFnEBREAK, Args: nil, Doc: "breakpoint"},
	{Name: "halt", Format: FormatY, Opcode: OpSYS, Fn: SysFnHALT, Args: nil, Doc: "stop the machine, a0 = status"},
}

var opsByName = func() map[string]*Op {
	m := make(map[string]*Op, len(Ops))
	for _, o := range Ops {
		m[o.Name] = o
	}
	return m
}()

// Lookup finds an architectural instruction by mnemonic.
func Lookup(name string) (*Op, bool) {
	o, ok := opsByName[strings.ToLower(name)]
	return o, ok
}

// MustLookup is Lookup for callers that know the mnemonic exists.
func MustLookup(name string) *Op {
	o, ok := Lookup(name)
	if !ok {
		panic("isa: unknown instruction " + name)
	}
	return o
}
