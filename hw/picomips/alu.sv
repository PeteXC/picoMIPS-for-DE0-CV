// picoMIPS ALU: pass-through, addition and a signed fixed-point multiply.
//
// The multiply is the reason this CPU exists. Its operands are Q1.7 fixed point
// -- one sign bit and seven fractional bits, so 0x60 is 0.75 -- and the result
// keeps bits 2n-2 down to n-1 of the product, which renormalises Q1.7 * Q1.7
// back to Q1.7 in the wiring rather than with a shift instruction.
`timescale 1ns / 1ps

`include "alucodes.sv"

module alu #(
    parameter int n = 8
) (
    input  wire signed [n-1:0] a,
    input  wire signed [n-1:0] b,
    input  wire  [2:0]  func,
    output logic [n-1:0] result
);

  wire [n-1:0] sum = a + b;

  wire signed [2*n-1:0] product;
  signed_mult #(.n(n)) MUL0 (.a(a), .b(b), .out(product));

  // Q1.7 * Q1.7 -> Q1.7.
  wire [n-1:0] product_fixed = product[2*n-2 : n-1];

  always_comb begin
    case (func)
      `RA:     result = a;
      `RB:     result = b;
      `RADD:   result = sum;
      `RMUL:   result = product_fixed;
      default: result = a;
    endcase
  end

endmodule
