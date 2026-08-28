// Signed multiplier. Parameterised on the operand width so that it tracks the
// ALU's `n` instead of being fixed at eight bits; the original was hardwired to
// 8x8 while every module around it claimed to be parameterisable.
`timescale 1ns / 1ps

module signed_mult #(
    parameter int n = 8
) (
    output logic signed [2*n-1:0] out,
    input  wire  signed [n-1:0]   a,
    input  wire  signed [n-1:0]   b
);

  assign out = a * b;

endmodule
