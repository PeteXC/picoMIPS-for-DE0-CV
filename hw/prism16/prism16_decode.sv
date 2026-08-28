// PRISM-16 instruction decoder: purely combinational, one 16-bit word in,
// control signals out.
//
// The uniform field placement of the ISA shows up here as the complete absence
// of shifting: rs1 is always instr[8:6] and rd/rs2 is always instr[11:9]. Only
// the second source register and the immediate need a mux, and the immediate mux
// is just a choice of sign-extension width and a shift by one.

`timescale 1ns / 1ps

`include "prism16_isa.svh"

module prism16_decode #(
    parameter bit MUL_ENABLE = 1
) (
    input  wire [15:0] instr,

    output logic [2:0]  rs1,
    output logic [2:0]  rs2,
    output logic [2:0]  rd,
    output logic [15:0] imm,
    output logic [3:0]  alu_op,

    output logic use_imm,     // ALU operand B comes from the immediate
    output logic a_is_rd,     // ALU operand A is the destination register (lhi)
    output logic reg_write,
    output logic wb_from_pc,  // write back pc+2 instead of the ALU result
    output logic wb_from_mem, // write back the load result

    output logic mem_read,
    output logic mem_write,
    output logic mem_byte,    // byte rather than word access

    output logic is_branch,
    output logic branch_ne,   // branch condition is inequality
    output logic is_jump,     // pc-relative jump
    output logic is_jalr,     // register-indirect jump

    output logic is_halt,     // halt, ecall or ebreak: stop fetching
    output logic illegal
);

  wire [3:0] op = instr[15:12];
  wire [2:0] fn = instr[2:0];
  wire [1:0] fn2 = instr[5:4];
  wire [5:0] fn6 = instr[5:0];
  wire       li_high = instr[8];
  wire       jal_link = instr[11];

  // Immediates. Every one is sign-extended; branches, jumps and word memory
  // accesses scale by two.
  wire [15:0] imm6 = {{10{instr[5]}}, instr[5:0]};
  wire [15:0] imm6_scaled = {{9{instr[5]}}, instr[5:0], 1'b0};
  wire [15:0] imm8 = {{8{instr[7]}}, instr[7:0]};
  wire [15:0] imm11_scaled = {{4{instr[10]}}, instr[10:0], 1'b0};
  wire [15:0] shamt = {12'b0, instr[3:0]};

  // Stores and branches put their second source register where rd would be.
  wire rs2_in_high = (op == `P16_OP_SW) || (op == `P16_OP_SB) ||
                     (op == `P16_OP_BEQ) || (op == `P16_OP_BNE);

  // Named nets for the register fields, so the decode block below only ever
  // reads whole vectors (see the note in prism16_alu.sv).
  wire [2:0] field_rs1 = instr[8:6];
  wire [2:0] field_high = instr[11:9];
  wire [2:0] field_low = instr[5:3];

  always_comb begin
    rs1         = field_rs1;
    rs2         = rs2_in_high ? field_high : field_low;
    rd          = field_high;
    imm         = imm6;
    alu_op      = `P16_ALU_ADD;
    use_imm     = 1'b0;
    a_is_rd     = 1'b0;
    reg_write   = 1'b0;
    wb_from_pc  = 1'b0;
    wb_from_mem = 1'b0;
    mem_read    = 1'b0;
    mem_write   = 1'b0;
    mem_byte    = 1'b0;
    is_branch   = 1'b0;
    branch_ne   = 1'b0;
    is_jump     = 1'b0;
    is_jalr     = 1'b0;
    is_halt     = 1'b0;
    illegal     = 1'b0;

    case (op)
      `P16_OP_ALU: begin
        // fn is deliberately numbered so that it *is* the ALU operation.
        alu_op    = {1'b0, fn};
        reg_write = 1'b1;
      end

      `P16_OP_ALX: begin
        alu_op    = {1'b1, fn};
        reg_write = 1'b1;
        if (fn > 3'd5) illegal = 1'b1;
        if (fn >= 3'd3 && fn <= 3'd5 && !MUL_ENABLE) illegal = 1'b1;
      end

      `P16_OP_ADDI: begin
        alu_op    = `P16_ALU_ADD;
        use_imm   = 1'b1;
        reg_write = 1'b1;
      end
      `P16_OP_ANDI: begin
        alu_op    = `P16_ALU_AND;
        use_imm   = 1'b1;
        reg_write = 1'b1;
      end
      `P16_OP_ORI: begin
        alu_op    = `P16_ALU_OR;
        use_imm   = 1'b1;
        reg_write = 1'b1;
      end
      `P16_OP_SLTI: begin
        alu_op    = `P16_ALU_SLT;
        use_imm   = 1'b1;
        reg_write = 1'b1;
      end

      `P16_OP_SHFI: begin
        imm       = shamt;
        use_imm   = 1'b1;
        reg_write = 1'b1;
        case (fn2)
          2'd0: alu_op = `P16_ALU_SLL;
          2'd1: alu_op = `P16_ALU_SRL;
          2'd2: alu_op = `P16_ALU_SRA;
          default: illegal = 1'b1;
        endcase
      end

      `P16_OP_LI: begin
        imm       = imm8;
        use_imm   = 1'b1;
        reg_write = 1'b1;
        if (li_high) begin
          alu_op  = `P16_ALU_SETHI;
          a_is_rd = 1'b1;  // lhi keeps the low byte of the destination
        end else begin
          alu_op  = `P16_ALU_PASSB;
        end
      end

      `P16_OP_LW: begin
        imm         = imm6_scaled;
        use_imm     = 1'b1;
        mem_read    = 1'b1;
        reg_write   = 1'b1;
        wb_from_mem = 1'b1;
      end
      `P16_OP_SW: begin
        imm       = imm6_scaled;
        use_imm   = 1'b1;
        mem_write = 1'b1;
      end
      `P16_OP_LB: begin
        use_imm     = 1'b1;
        mem_read    = 1'b1;
        mem_byte    = 1'b1;
        reg_write   = 1'b1;
        wb_from_mem = 1'b1;
      end
      `P16_OP_SB: begin
        use_imm   = 1'b1;
        mem_write = 1'b1;
        mem_byte  = 1'b1;
      end

      `P16_OP_BEQ: begin
        imm       = imm6_scaled;
        is_branch = 1'b1;
      end
      `P16_OP_BNE: begin
        imm       = imm6_scaled;
        is_branch = 1'b1;
        branch_ne = 1'b1;
      end

      `P16_OP_JAL: begin
        imm        = imm11_scaled;
        is_jump    = 1'b1;
        reg_write  = jal_link;
        rd         = `P16_REG_RA;
        wb_from_pc = jal_link;
      end

      `P16_OP_SYS: begin
        case (fn6)
          `P16_FN_JALR: begin
            is_jalr    = 1'b1;
            reg_write  = 1'b1;
            wb_from_pc = 1'b1;
          end
          `P16_FN_ECALL, `P16_FN_EBREAK, `P16_FN_HALT: begin
            is_halt = 1'b1;
            // The exit status is a0, so point the second read port at it and
            // let the core sample that port when it stops.
            rs2 = `P16_REG_A0;
          end
          default: illegal = 1'b1;
        endcase
      end

      default: illegal = 1'b1;
    endcase
  end

endmodule
