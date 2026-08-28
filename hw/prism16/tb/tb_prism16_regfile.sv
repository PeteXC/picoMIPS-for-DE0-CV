// Self-checking tests for the PRISM-16 register file, including the property
// the rest of the design depends on: x0 is a hole, not a register.

`timescale 1ns / 1ps
`include "prism16_isa.svh"

module tb_prism16_regfile;

  logic clk = 0, rst = 1, we = 0;
  logic [2:0]  ra1 = 0, ra2 = 0, wa = 0;
  logic [15:0] wd = 0, rd1, rd2;
  int errors = 0;

  prism16_regfile dut (
      .clk(clk), .rst(rst), .ra1(ra1), .ra2(ra2),
      .rd1(rd1), .rd2(rd2), .we(we), .wa(wa), .wd(wd)
  );

  always #5 clk = ~clk;

  task automatic write(input [2:0] addr, input [15:0] data);
    begin
      @(negedge clk);
      we = 1;
      wa = addr;
      wd = data;
      @(posedge clk);
      #1 we = 0;
    end
  endtask

  task automatic expect_read(input [2:0] addr, input [15:0] want, input string name);
    begin
      ra1 = addr;
      #1;
      if (rd1 !== want) begin
        $display("FAIL %s: x%0d reads %04h, want %04h", name, addr, rd1, want);
        errors++;
      end
    end
  endtask

  initial begin
    @(negedge clk);
    rst = 0;

    // Reset clears the file apart from sp, which the ISA's reset state
    // (docs/prism16-isa.md §1.5) puts at the top of RAM.
    for (int i = 0; i < 8; i++) begin
      if (i == `P16_REG_SP) expect_read(i[2:0], `P16_STACK_TOP, "reset sets sp to the stack top");
      else expect_read(i[2:0], 16'h0000, "reset clears the file");
    end

    write(3'd3, 16'hBEEF);
    expect_read(3'd3, 16'hBEEF, "write then read");

    write(3'd0, 16'hDEAD);
    expect_read(3'd0, 16'h0000, "x0 ignores writes");

    // Both ports must see the same register, and reads are independent.
    write(3'd5, 16'h1234);
    ra1 = 3'd3;
    ra2 = 3'd5;
    #1;
    if (rd1 !== 16'hBEEF || rd2 !== 16'h1234) begin
      $display("FAIL dual port: rd1=%04h rd2=%04h", rd1, rd2);
      errors++;
    end

    // A write is visible on the following read, not before the clock edge.
    @(negedge clk);
    we = 1;
    wa = 3'd7;
    wd = 16'hAAAA;
    ra1 = 3'd7;
    #1;
    if (rd1 === 16'hAAAA) begin
      $display("FAIL: write appeared before the clock edge");
      errors++;
    end
    @(posedge clk);
    #1 we = 0;
    expect_read(3'd7, 16'hAAAA, "write lands on the clock edge");

    if (errors == 0) $display("tb_prism16_regfile: PASS");
    else begin
      $display("tb_prism16_regfile: FAIL (%0d errors)", errors);
      $fatal(1);
    end
    $finish;
  end

endmodule
