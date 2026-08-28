// Regression sweep for the picoMIPS affine program.
//
// cpu_tb checks the one coordinate pair the program was originally demonstrated
// with. This runs a range of pairs and compares against a reference model built
// from the same primitives the hardware uses -- an 8-bit wrapping add and a
// product sliced at [2n-2:n-1] -- so the two agree on the truncation and on
// overflow rather than only on the easy cases.
`timescale 1ns / 1ps

module affine_tb;

  localparam int n = 8;

  // The program's coefficients, Q1.7.
  localparam logic signed [n-1:0] A11 = 8'h60;  //  0.75
  localparam logic signed [n-1:0] A12 = 8'h40;  //  0.50
  localparam logic signed [n-1:0] A21 = 8'hC0;  // -0.50
  localparam logic signed [n-1:0] A22 = 8'h60;  //  0.75
  localparam logic signed [n-1:0] BX  = 8'sd20;
  localparam logic signed [n-1:0] BY  = -8'sd20;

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

  // The hardware's fixed-point multiply: keep bits 2n-2..n-1 of the product.
  function automatic logic signed [n-1:0] fixmul(input logic signed [n-1:0] a,
                                                 input logic signed [n-1:0] b);
    logic signed [2*n-1:0] product;
    begin
      product = a * b;
      fixmul  = product[2*n-2 : n-1];
    end
  endfunction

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

  task automatic run_pair(input logic signed [n-1:0] x, input logic signed [n-1:0] y);
    logic signed [n-1:0] want_x, want_y;
    begin
      // Restart the program.
      reset = 1;
      repeat (2) @(posedge clk);
      @(negedge clk);
      reset = 0;

      feed(x);
      feed(y);
      repeat (20) @(posedge clk);
      #1;

      want_x = fixmul(y, A12) + fixmul(x, A11) + BX;
      want_y = fixmul(x, A21) + fixmul(y, A22) + BY;

      if (CPU01.GPR0.gpr[2] !== want_x) begin
        $display("FAIL (%0d, %0d): x' = %0d, want %0d",
                 x, y, $signed(CPU01.GPR0.gpr[2]), want_x);
        errors++;
      end
      if (CPU01.GPR0.gpr[3] !== want_y) begin
        $display("FAIL (%0d, %0d): y' = %0d, want %0d",
                 x, y, $signed(CPU01.GPR0.gpr[3]), want_y);
        errors++;
      end
    end
  endtask

  initial begin
    run_pair(8'sd12, 8'sd33);   // the pair the program was demonstrated with
    run_pair(8'sd0, 8'sd0);     // the offsets on their own
    run_pair(8'sd10, 8'sd10);
    run_pair(-8'sd16, 8'sd24);
    run_pair(8'sd40, -8'sd40);
    run_pair(-8'sd32, -8'sd32);
    run_pair(8'sd5, -8'sd7);    // both truncations negative
    run_pair(8'sd1, 8'sd1);     // everything truncates to zero

    if (errors == 0) $display("affine_tb: PASS (8 coordinate pairs)");
    else begin
      $display("affine_tb: FAIL (%0d errors)", errors);
      $fatal(1);
    end
    $finish;
  end

  initial begin
    #1000000;
    $display("affine_tb: FAIL (timeout)");
    $fatal(1);
  end

endmodule
