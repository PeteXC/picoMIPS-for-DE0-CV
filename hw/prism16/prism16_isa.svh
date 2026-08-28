// PRISM-16 encoding constants.
//
// GENERATED FILE - do not edit by hand.
// Regenerate with:  go run ./tools/prism isa --emit-sv
// Source of truth:  tools/prism/isa/isa.go   Spec: docs/prism16-isa.md

`ifndef PRISM16_ISA_SVH
`define PRISM16_ISA_SVH

// Architectural parameters
`define P16_XLEN        16
`define P16_INST_BYTES  2
`define P16_NUM_REGS    8
`define P16_RESET_PC    16'h0000
`define P16_MMIO_BASE   16'hFF00
`define P16_DATA_BASE   16'h8000
`define P16_STACK_TOP   16'hC000

// Register numbers (ABI roles)
`define P16_REG_ZERO  3'd0
`define P16_REG_RA    3'd1
`define P16_REG_SP    3'd2
`define P16_REG_A0    3'd3
`define P16_REG_A1    3'd4
`define P16_REG_T0    3'd5
`define P16_REG_T1    3'd6
`define P16_REG_S0    3'd7

// Primary opcodes: instr[15:12]
`define P16_OP_ALU     4'h0
`define P16_OP_ALX     4'h1
`define P16_OP_ADDI    4'h2
`define P16_OP_ANDI    4'h3
`define P16_OP_ORI     4'h4
`define P16_OP_SLTI    4'h5
`define P16_OP_SHFI    4'h6
`define P16_OP_LI      4'h7
`define P16_OP_LW      4'h8
`define P16_OP_SW      4'h9
`define P16_OP_LB      4'hA
`define P16_OP_SB      4'hB
`define P16_OP_BEQ     4'hC
`define P16_OP_BNE     4'hD
`define P16_OP_JAL     4'hE
`define P16_OP_SYS     4'hF

// Secondary function codes
// op = 0x0, fn = instr[2:0]
`define P16_FN_ADD      3'd0
`define P16_FN_SUB      3'd1
`define P16_FN_AND      3'd2
`define P16_FN_OR       3'd3
`define P16_FN_XOR      3'd4
`define P16_FN_SLT      3'd5
`define P16_FN_SLTU     3'd6
`define P16_FN_NOR      3'd7
// op = 0x1, fn = instr[2:0]
`define P16_FN_SLL      3'd0
`define P16_FN_SRL      3'd1
`define P16_FN_SRA      3'd2
`define P16_FN_MUL      3'd3   // M extension
`define P16_FN_MULH     3'd4   // M extension
`define P16_FN_MULHU    3'd5   // M extension
// op = 0x6, fn2 = instr[5:4]
`define P16_FN_SLLI     2'd0
`define P16_FN_SRLI     2'd1
`define P16_FN_SRAI     2'd2
// op = 0x7, h = instr[8]
`define P16_FN_LI       1'd0
`define P16_FN_LHI      1'd1
// op = 0xE, L = instr[11]
`define P16_FN_J        1'd0
`define P16_FN_JAL      1'd1
// op = 0xF, fn6 = instr[5:0]
`define P16_FN_JALR     6'd0
`define P16_FN_ECALL    6'd1
`define P16_FN_EBREAK   6'd2
`define P16_FN_HALT     6'd3

// ALU control encoding used by prism16_alu.sv (independent of the
// instruction encoding: immediate and register forms share these).
`define P16_ALU_ADD     4'd0
`define P16_ALU_SUB     4'd1
`define P16_ALU_AND     4'd2
`define P16_ALU_OR      4'd3
`define P16_ALU_XOR     4'd4
`define P16_ALU_SLT     4'd5
`define P16_ALU_SLTU    4'd6
`define P16_ALU_NOR     4'd7
`define P16_ALU_SLL     4'd8
`define P16_ALU_SRL     4'd9
`define P16_ALU_SRA     4'd10
`define P16_ALU_MUL     4'd11
`define P16_ALU_MULH    4'd12
`define P16_ALU_MULHU   4'd13
`define P16_ALU_PASSB   4'd14
`define P16_ALU_SETHI   4'd15

// ecall numbers implemented by the reference emulator
`define P16_SYS_EXIT    16'd0
`define P16_SYS_PUTCHAR 16'd1
`define P16_SYS_GETCHAR 16'd2

// MMIO registers
`define P16_MMIO_LED     16'hFF00
`define P16_MMIO_SW      16'hFF02
`define P16_MMIO_UART    16'hFF04
`define P16_MMIO_CYCLE_L 16'hFF06
`define P16_MMIO_CYCLE_H 16'hFF08
`define P16_MMIO_HEX     16'hFF0A

`endif // PRISM16_ISA_SVH
