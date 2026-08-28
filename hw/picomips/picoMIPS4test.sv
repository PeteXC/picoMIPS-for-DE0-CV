// FPGA wrapper for the picoMIPS, for the Altera DE0 board.
//
// To get the synthesis cost figure quoted in the report, synthesise `cpu` alone
// for a Cyclone IV E: the counter and this wrapper are board glue and are not
// part of the processor.
`timescale 1ns / 1ps

module picoMIPS4test #(
    // $readmemh resolves relative paths against the tool's working directory,
    // which for Quartus is the project directory (synthesis/). The default on
    // `cpu` is relative to the repository root instead, because that is where
    // the simulations run from.
    parameter PROGRAM = "../hw/picomips/programs/affine2.hex"
) (
    input  wire  fastclk,      // 50 MHz board clock
    input  wire  reset,
    input  wire  [8:0] SW,     // SW[7:0] data, SW[8] load
    output logic [8:0] LEDR
);

  logic clk;  // divided clock, a few hertz

  counter c (.fastclk(fastclk), .clk(clk));

  cpu #(.n(8), .PROGRAM(PROGRAM)) CPU01 (
      .clk(clk),
      .reset(reset),
      .loadSwitch(SW[8]),
      .dataSwitch(SW[7:0]),
      .outport(LEDR[7:0])
  );

  assign LEDR[8] = clk;

endmodule
