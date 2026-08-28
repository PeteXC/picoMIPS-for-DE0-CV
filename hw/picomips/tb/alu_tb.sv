// Self-checking tests for the picoMIPS ALU.
//
// The interesting operation is RMUL, which multiplies two Q1.7 fixed-point
// values and renormalises by keeping bits 2n-2..n-1 of the product. That is a
// truncation towards negative infinity, not a rounding, and the tests pin that
// down because the affine program's results depend on it.
`timescale 1ns / 1ps

`include "alucodes.sv"

module alu_tb;

  localparam int n = 8;

  logic signed [n-1:0] a, b;
  logic        [2:0]   func;
  wire         [n-1:0] result;

  int errors = 0;

  alu #(.n(n)) ALU0 (.a(a), .b(b), .func(func), .result(result));

  task automatic check(input [n-1:0] want, input string what);
    begin
      #1;
      if (result !== want) begin
        $display("FAIL %s: a=%0d b=%0d func=%03b -> %02h (%0d), want %02h (%0d)",
                 what, a, b, func, result, $signed(result), want, $signed(want));
        errors++;
      end
      #1;
    end
  endtask

  task automatic apply(input signed [n-1:0] av, input signed [n-1:0] bv,
                       input [2:0] f, input [n-1:0] want, input string what);
    begin
      a = av;
      b = bv;
      func = f;
      check(want, what);
    end
  endtask

  initial begin
    // Pass-through.
    apply(4, 5, `RA, 8'd4, "RA passes a");
    apply(4, 5, `RB, 8'd5, "RB passes b");
    apply(-1, 7, `RA, 8'hFF, "RA passes a negative value");

    // Addition, including wrap-around, which the ISA does not trap.
    apply(1, 3, `RADD, 8'd4, "RADD");
    apply(-6, 24, `RADD, 8'd18, "RADD with a negative operand");
    apply(127, 1, `RADD, 8'h80, "RADD wraps on overflow");
    apply(-128, -1, `RADD, 8'h7F, "RADD wraps on underflow");

    // Q1.7 multiply: 0x60 is 0.75, 0x40 is 0.5, 0xC0 is -0.5.
    apply(8'h60, 8'h40, `RMUL, 8'h30, "0.75 * 0.5 = 0.375");
    apply(8'h40, 8'h40, `RMUL, 8'h20, "0.5 * 0.5 = 0.25");
    apply(8'hC0, 8'h40, `RMUL, 8'hE0, "-0.5 * 0.5 = -0.25");
    apply(8'hC0, 8'hC0, `RMUL, 8'h20, "-0.5 * -0.5 = 0.25");

    // A Q1.7 coefficient against an integer coordinate, which is how the affine
    // program actually uses it. These are the exact values that program relies
    // on, truncated towards negative infinity.
    apply(12, 8'h60, `RMUL, 8'd9, "0.75 * 12 = 9");
    apply(33, 8'h40, `RMUL, 8'd16, "0.5 * 33 truncates to 16");
    apply(33, 8'h60, `RMUL, 8'd24, "0.75 * 33 truncates to 24");
    apply(12, 8'hC0, `RMUL, -8'sd6, "-0.5 * 12 = -6");
    apply(33, 8'hC0, `RMUL, -8'sd17, "-0.5 * 33 truncates to -17");

    // Reserved function codes behave as RA rather than latching.
    apply(9, 3, 3'b110, 8'd9, "reserved code passes a");
    apply(9, 3, 3'b111, 8'd9, "reserved code passes a");

    if (errors == 0) $display("alu_tb: PASS");
    else begin
      $display("alu_tb: FAIL (%0d errors)", errors);
      $fatal(1);
    end
    $finish;
  end

endmodule
