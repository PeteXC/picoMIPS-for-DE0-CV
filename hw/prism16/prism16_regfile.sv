// PRISM-16 register file: eight 16-bit registers, two combinational read ports
// and one synchronous write port. x0 reads as zero and ignores writes, so no
// storage is inferred for it.

`timescale 1ns / 1ps

`include "prism16_isa.svh"

module prism16_regfile #(
    // Reset value of sp. The ISA's reset state (docs/prism16-isa.md §1.5) gives
    // sp the top of RAM so that hand-written assembly can push without a
    // prologue; compiled code sets sp explicitly and does not rely on it.
    parameter logic [15:0] STACK_TOP = `P16_STACK_TOP
) (
    input  wire        clk,
    input  wire        rst,
    input  wire [2:0]  ra1,
    input  wire [2:0]  ra2,
    output logic [15:0] rd1,
    output logic [15:0] rd2,
    input  wire        we,
    input  wire [2:0]  wa,
    input  wire [15:0] wd
);

  logic [15:0] regs[1:7];

  always_ff @(posedge clk) begin
    if (rst) begin
      for (int i = 1; i < 8; i++) regs[i] <= 16'h0000;
      regs[`P16_REG_SP] <= STACK_TOP;
    end else if (we && wa != 3'd0) begin
      regs[wa] <= wd;
    end
  end

  always_comb begin
    rd1 = (ra1 == 3'd0) ? 16'h0000 : regs[ra1];
    rd2 = (ra2 == 3'd0) ? 16'h0000 : regs[ra2];
  end

endmodule
