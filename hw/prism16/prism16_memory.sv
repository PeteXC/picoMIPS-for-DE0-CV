// Memories for the PRISM-16 reference SoC.
//
// Both are synchronous-read, which is what an FPGA block RAM actually is; the
// core's state machine is built around that one-cycle latency.
//
// The instruction memory has two read ports: one for the fetch unit and one for
// the data path, because PRISM-16 has a single address space and a program may
// load constants and strings out of the code region. On a Cyclone-class FPGA
// this maps onto a true dual-port block RAM.

`timescale 1ns / 1ps

// Instruction / read-only memory.
module prism16_imem #(
    parameter int  ADDR_BITS = 11,   // 2**ADDR_BITS words
    parameter      INIT_FILE = ""    // $readmemh image, loaded when non-empty
) (
    input  wire        clk,
    input  wire [15:0] iaddr,
    output logic [15:0] irdata,
    input  wire [15:0] daddr,
    output logic [15:0] drdata
);
  localparam int WORDS = 1 << ADDR_BITS;

  logic [15:0] mem[0:WORDS-1];

  initial begin
    for (int i = 0; i < WORDS; i++) mem[i] = 16'h0000;
    if (INIT_FILE != "") $readmemh(INIT_FILE, mem);
  end

  always_ff @(posedge clk) begin
    irdata <= mem[iaddr[ADDR_BITS:1]];
    drdata <= mem[daddr[ADDR_BITS:1]];
  end
endmodule

// Data memory with byte enables.
module prism16_dmem #(
    parameter int  ADDR_BITS = 11,
    parameter      INIT_FILE = ""
) (
    input  wire        clk,
    input  wire [15:0] addr,
    input  wire [15:0] wdata,
    input  wire [1:0]  be,
    input  wire        we,
    output logic [15:0] rdata
);
  localparam int WORDS = 1 << ADDR_BITS;

  logic [15:0] mem[0:WORDS-1];
  wire [ADDR_BITS-1:0] widx = addr[ADDR_BITS:1];

  initial begin
    for (int i = 0; i < WORDS; i++) mem[i] = 16'h0000;
    if (INIT_FILE != "") $readmemh(INIT_FILE, mem);
  end

  always_ff @(posedge clk) begin
    if (we) begin
      if (be[0]) mem[widx][7:0]  <= wdata[7:0];
      if (be[1]) mem[widx][15:8] <= wdata[15:8];
    end
    rdata <= mem[widx];
  end
endmodule
