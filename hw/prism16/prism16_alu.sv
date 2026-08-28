// PRISM-16 arithmetic and logic unit.
//
// One 16-bit adder/subtractor, one barrel shifter, one magnitude comparator and
// (optionally) one 16x16 multiplier. The operation codes come from
// prism16_isa.svh, which is generated from the same table the assembler and
// emulator use.

`timescale 1ns / 1ps

`include "prism16_isa.svh"

module prism16_alu #(
    parameter bit MUL_ENABLE = 1  // synthesise the optional M extension
) (
    input  wire [15:0] a,
    input  wire [15:0] b,
    input  wire [3:0]  op,
    output logic [15:0] result
);

  // A single adder serves add, sub and the comparisons: sub is a + ~b + 1, and
  // the borrow out of that subtraction is the unsigned less-than result.
  wire [16:0] diff = {1'b0, a} - {1'b0, b};
  wire        lt_unsigned = diff[16];
  wire        lt_signed = (a[15] ^ b[15]) ? a[15] : diff[16];

  wire [3:0]  shamt = b[3:0];
  wire signed [15:0] a_signed = a;
  wire signed [15:0] b_signed = b;

  // Bit selects are hoisted into named nets so that the case below only ever
  // reads whole vectors: some simulators widen the implicit sensitivity list of
  // an always_comb to every bit of a vector that is part-selected inside it.
  wire [15:0] sum = a + b;
  wire [15:0] difference = diff[15:0];
  wire [15:0] shift_left = a << shamt;
  wire [15:0] shift_right = a >> shamt;
  wire signed [15:0] shift_arith = a_signed >>> shamt;
  wire [15:0] set_high = {b[7:0], a[7:0]};

  // The multiplier sits inside a generate block so that a core built without
  // the M extension costs no DSP blocks or LUT multiplier at all. A conditional
  // expression would not do: gating with an unsigned literal makes the whole
  // expression unsigned and silently turns the signed products into
  // unsigned ones.
  wire [15:0] mul_lo, mul_hi, mulu_hi;

  generate
    if (MUL_ENABLE) begin : g_mul
      wire signed [31:0] prod_signed = a_signed * b_signed;
      wire        [31:0] prod_unsigned = a * b;
      assign mul_lo  = prod_signed[15:0];
      assign mul_hi  = prod_signed[31:16];
      assign mulu_hi = prod_unsigned[31:16];
    end else begin : g_no_mul
      assign mul_lo  = 16'd0;
      assign mul_hi  = 16'd0;
      assign mulu_hi = 16'd0;
    end
  endgenerate

  always_comb begin
    case (op)
      `P16_ALU_ADD:   result = sum;
      `P16_ALU_SUB:   result = difference;
      `P16_ALU_AND:   result = a & b;
      `P16_ALU_OR:    result = a | b;
      `P16_ALU_XOR:   result = a ^ b;
      `P16_ALU_SLT:   result = {15'b0, lt_signed};
      `P16_ALU_SLTU:  result = {15'b0, lt_unsigned};
      `P16_ALU_NOR:   result = ~(a | b);
      `P16_ALU_SLL:   result = shift_left;
      `P16_ALU_SRL:   result = shift_right;
      `P16_ALU_SRA:   result = shift_arith;
      `P16_ALU_MUL:   result = mul_lo;
      `P16_ALU_MULH:  result = mul_hi;
      `P16_ALU_MULHU: result = mulu_hi;
      `P16_ALU_PASSB: result = b;
      // lhi: replace the high byte, keep the low byte of the destination.
      `P16_ALU_SETHI: result = set_high;
      default:        result = a;
    endcase
  end

endmodule
