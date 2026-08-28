// picoMIPS register file: four registers, two read ports, one write port.
//
// The affine demo keeps the transformed coordinates in registers 2 and 3, which
// the CPU taps directly for the output port; hence outX2 and outY2.
`timescale 1ns / 1ps

module registers #(
    parameter int n = 8  // data bus width
) (
    input  logic clk,
    input  logic w,      // write enable
    input  logic [n-1:0] Wdata,
    // Only two bits of each source address are decoded: the instruction word has
    // room for four, and the extra bits are ignored rather than silently
    // aliasing onto a register that does not exist.
    input  logic [3:0] srcAddr1,
    input  logic [3:0] srcAddr2,
    input  logic [1:0] dstAddr,
    output logic [n-1:0] srcData1,
    output logic [n-1:0] srcData2,
    output logic [n-1:0] dstData,
    output logic [n-1:0] outX2,
    output logic [n-1:0] outY2
);

  // Initialised so that a simulation starts from a defined state; the original
  // left the file undefined, which propagated X through the whole data path
  // until every register happened to have been written.
  logic [n-1:0] gpr[0:3];

  initial begin
    for (int i = 0; i < 4; i++) gpr[i] = '0;
  end

  always_ff @(posedge clk) begin
    if (w) gpr[dstAddr] <= Wdata;
  end

  assign srcData1 = gpr[srcAddr1[1:0]];
  assign srcData2 = gpr[srcAddr2[1:0]];
  assign dstData  = gpr[dstAddr];
  assign outX2    = gpr[2];
  assign outY2    = gpr[3];

endmodule
