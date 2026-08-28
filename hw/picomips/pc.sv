// picoMIPS program counter: a counter with an asynchronous reset and a hold.
`timescale 1ns / 1ps

module pc #(
    parameter int Psize = 5  // up to 32 instructions in total
) (
    input  logic clk,
    input  logic reset,
    input  logic PCincr,
    output logic [Psize-1:0] PCout
);

  always_ff @(posedge clk or posedge reset) begin
    if (reset) PCout <= '0;
    else if (PCincr) PCout <= PCout + 1'b1;
    // No else: holding the value is what a flip-flop does when it is not
    // clocked in. The original had `PCout = PCout` here, a blocking assignment
    // in a sequential block, which is a lint error and means nothing.
  end

endmodule
