// End-to-end test of the picoMIPS: runs the affine program from
// hw/picomips/programs/affine2.hex and checks the transformed coordinates.
//
// The program computes
//
//   x' = 0.75*x + 0.50*y + 20
//   y' = -0.50*x + 0.75*y - 20
//
// with the coefficients as Q1.7 fixed point and the coordinates as integers.
// Each multiply keeps the top half of the product, which truncates towards
// negative infinity, so the expected values below are floors and not rounded.
//
// x and y arrive through the switch port: the program stalls on LDP until the
// load switch has been raised (latching the switches) and lowered again.
`timescale 1ns / 1ps

module cpu_tb;

  localparam int n = 8;

  logic clk = 0, reset = 0, loadSwitch = 0;
  logic [n-1:0] dataSwitch = 0;
  wire  [n-1:0] outport;

  int errors = 0;

  cpu #(.n(n)) CPU01 (
      .clk(clk),
      .reset(reset),
      .loadSwitch(loadSwitch),
      .dataSwitch(dataSwitch),
      .outport(outport)
  );

  always #5 clk = ~clk;

  task automatic check(input [n-1:0] got, input [n-1:0] want, input string what);
    begin
      if (got !== want) begin
        $display("FAIL %s: got %02h (%0d), want %02h (%0d)",
                 what, got, $signed(got), want, $signed(want));
        errors++;
      end
    end
  endtask

  // Feeds one value through the switch port: set the switches, raise the load
  // switch until the port takes the value, then lower it to release the stall.
  task automatic feed(input [n-1:0] value);
    begin
      @(negedge clk);
      dataSwitch = value;
      repeat (2) @(posedge clk);
      @(negedge clk);
      loadSwitch = 1;
      repeat (4) @(posedge clk);
      @(negedge clk);
      loadSwitch = 0;
      repeat (4) @(posedge clk);
    end
  endtask

  initial begin
    #1 reset = 1;
    repeat (2) @(posedge clk);
    @(negedge clk);
    reset = 0;

    // The two LDP instructions, in program order: x into r0, then y into r1.
    feed(8'd12);
    feed(8'd33);

    // Let the arithmetic finish. The program is thirteen instructions and only
    // the LDPs stall, so this is far more time than it needs.
    repeat (20) @(posedge clk);
    #1;

    // 0.75*12 = 9, 0.50*33 = 16 (16.5 truncated), 9 + 16 + 20 = 45.
    check(CPU01.GPR0.gpr[2], 8'd45, "x' in register 2");

    // -0.50*12 = -6, 0.75*33 = 24 (24.75 truncated), -6 + 24 - 20 = -2.
    check(CPU01.GPR0.gpr[3], -8'sd2, "y' in register 3");

    // The output port must be showing one of the two results, not X.
    if (outport !== CPU01.GPR0.gpr[2] && outport !== CPU01.GPR0.gpr[3]) begin
      $display("FAIL: outport is %02h, which is neither result", outport);
      errors++;
    end

    // Reset must take the machine back to the start of the program.
    reset = 1;
    #1;
    check({3'b0, CPU01.ProgAddress}, 8'd0, "reset returns to the first instruction");

    if (errors == 0) $display("cpu_tb: PASS");
    else begin
      $display("cpu_tb: FAIL (%0d errors)", errors);
      $fatal(1);
    end
    $finish;
  end

  initial begin
    #100000;
    $display("cpu_tb: FAIL (timeout)");
    $fatal(1);
  end

endmodule
