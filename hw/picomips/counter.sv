// Clock divider for the FPGA build: turns the board's 50 MHz clock into
// something slow enough to watch.
`timescale 1ns / 1ps

module counter #(
    parameter int n = 24  // divides by 2**n
) (
    input  logic fastclk,
    output logic clk
);

  // Reset the counter rather than relying on the power-up state of the flops.
  // An FPGA does start these at zero, but a simulation does not: an undefined
  // count stays undefined forever, because X + 1 is X, and the divided clock
  // never toggles.
  logic [n-1:0] count = '0;

  always_ff @(posedge fastclk) count <= count + 1'b1;

  assign clk = count[n-1];

endmodule
