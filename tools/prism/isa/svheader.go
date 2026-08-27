package isa

import (
	"fmt"
	"sort"
	"strings"
)

// EmitSystemVerilog renders a SystemVerilog header describing the encoding, so
// that the RTL decoder and the Go tools are provably derived from one table.
// `make -C hw/prism16 check-isa` fails if the checked-in header differs from
// this output.
func EmitSystemVerilog() string {
	var b strings.Builder

	p := func(format string, args ...any) {
		fmt.Fprintf(&b, format+"\n", args...)
	}

	p("// PRISM-16 encoding constants.")
	p("//")
	p("// GENERATED FILE - do not edit by hand.")
	p("// Regenerate with:  go run ./tools/prism isa --emit-sv")
	p("// Source of truth:  tools/prism/isa/isa.go   Spec: docs/prism16-isa.md")
	p("")
	p("`ifndef PRISM16_ISA_SVH")
	p("`define PRISM16_ISA_SVH")
	p("")
	p("// Architectural parameters")
	p("`define P16_XLEN        %d", WordBits)
	p("`define P16_INST_BYTES  %d", InstBytes)
	p("`define P16_NUM_REGS    %d", NumRegs)
	p("`define P16_RESET_PC    16'h%04X", ResetPC)
	p("`define P16_MMIO_BASE   16'h%04X", MMIOBase)
	p("`define P16_DATA_BASE   16'h%04X", DataBase)
	p("`define P16_STACK_TOP   16'h%04X", StackTop)
	p("")
	p("// Register numbers (ABI roles)")
	for i, name := range ABINames {
		p("`define P16_REG_%-5s 3'd%d", strings.ToUpper(name), i)
	}
	p("")
	p("// Primary opcodes: instr[15:12]")
	type opc struct {
		name string
		val  uint16
	}
	opcodes := []opc{
		{"ALU", OpALU}, {"ALX", OpALX}, {"ADDI", OpADDI}, {"ANDI", OpANDI},
		{"ORI", OpORI}, {"SLTI", OpSLTI}, {"SHFI", OpSHFI}, {"LI", OpLI},
		{"LW", OpLW}, {"SW", OpSW}, {"LB", OpLB}, {"SB", OpSB},
		{"BEQ", OpBEQ}, {"BNE", OpBNE}, {"JAL", OpJAL}, {"SYS", OpSYS},
	}
	for _, o := range opcodes {
		p("`define P16_OP_%-5s   4'h%X", o.name, o.val)
	}
	p("")

	p("// Secondary function codes")
	groups := map[uint16][]*Op{}
	for _, o := range Ops {
		switch o.Format {
		case FormatR, FormatF, FormatM, FormatJ, FormatY:
			groups[o.Opcode] = append(groups[o.Opcode], o)
		}
	}
	keys := make([]int, 0, len(groups))
	for k := range groups {
		keys = append(keys, int(k))
	}
	sort.Ints(keys)
	for _, k := range keys {
		ops := groups[uint16(k)]
		width, field := fnFieldFor(uint16(k))
		p("// op = 0x%X, %s", k, field)
		for _, o := range ops {
			ext := ""
			if o.Ext != "" {
				ext = fmt.Sprintf("   // %s extension", o.Ext)
			}
			p("`define P16_FN_%-8s %d'd%d%s", strings.ToUpper(o.Name), width, o.Fn, ext)
		}
	}
	p("")
	p("// ALU control encoding used by prism16_alu.sv (independent of the")
	p("// instruction encoding: immediate and register forms share these).")
	for i, name := range ALUOpNames {
		p("`define P16_ALU_%-6s  4'd%d", strings.ToUpper(name), i)
	}
	p("")
	p("// ecall numbers implemented by the reference emulator")
	p("`define P16_SYS_EXIT    16'd%d", SysExit)
	p("`define P16_SYS_PUTCHAR 16'd%d", SysPutchar)
	p("`define P16_SYS_GETCHAR 16'd%d", SysGetchar)
	p("")
	p("// MMIO registers")
	p("`define P16_MMIO_LED     16'h%04X", MMIOLED)
	p("`define P16_MMIO_SW      16'h%04X", MMIOSwitch)
	p("`define P16_MMIO_UART    16'h%04X", MMIOUart)
	p("`define P16_MMIO_CYCLE_L 16'h%04X", MMIOCycleL)
	p("`define P16_MMIO_CYCLE_H 16'h%04X", MMIOCycleH)
	p("`define P16_MMIO_HEX     16'h%04X", MMIOHex)
	p("")
	p("`endif // PRISM16_ISA_SVH")
	return b.String()
}

func fnFieldFor(opcode uint16) (width int, field string) {
	switch opcode {
	case OpALU, OpALX:
		return 3, "fn = instr[2:0]"
	case OpSHFI:
		return 2, "fn2 = instr[5:4]"
	case OpLI:
		return 1, "h = instr[8]"
	case OpJAL:
		return 1, "L = instr[11]"
	case OpSYS:
		return 6, "fn6 = instr[5:0]"
	}
	return 3, "fn"
}

// ALUOp is the datapath-level operation the ALU performs. It is deliberately
// separate from the instruction encoding: `add` and `addi` are different
// instructions but the same ALU operation.
type ALUOp int

const (
	ALUAdd ALUOp = iota
	ALUSub
	ALUAnd
	ALUOr
	ALUXor
	ALUSlt
	ALUSltu
	ALUNor
	ALUSll
	ALUSrl
	ALUSra
	ALUMul
	ALUMulh
	ALUMulhu
	ALUPassB // used by li/lhi and by loads/stores that only need the address
	ALUSetHi // lhi: (b << 8) | (a & 0xFF)
)

// ALUOpNames indexes ALUOp values; the SystemVerilog header defines matching
// `P16_ALU_*` macros.
var ALUOpNames = []string{
	"add", "sub", "and", "or", "xor", "slt", "sltu", "nor",
	"sll", "srl", "sra", "mul", "mulh", "mulhu", "passb", "sethi",
}

func (a ALUOp) String() string {
	if int(a) < len(ALUOpNames) {
		return ALUOpNames[a]
	}
	return fmt.Sprintf("alu?%d", int(a))
}

// ALUOpFor returns the datapath operation an instruction needs. It is shared by
// the emulator and mirrors the RTL decoder, which is generated from the same
// table.
func ALUOpFor(o *Op) ALUOp {
	switch o.Name {
	case "add", "addi", "lw", "sw", "lb", "sb":
		return ALUAdd
	case "sub":
		return ALUSub
	case "and", "andi":
		return ALUAnd
	case "or", "ori":
		return ALUOr
	case "xor":
		return ALUXor
	case "slt", "slti":
		return ALUSlt
	case "sltu":
		return ALUSltu
	case "nor":
		return ALUNor
	case "sll", "slli":
		return ALUSll
	case "srl", "srli":
		return ALUSrl
	case "sra", "srai":
		return ALUSra
	case "mul":
		return ALUMul
	case "mulh":
		return ALUMulh
	case "mulhu":
		return ALUMulhu
	case "li":
		return ALUPassB
	case "lhi":
		return ALUSetHi
	}
	return ALUAdd
}
