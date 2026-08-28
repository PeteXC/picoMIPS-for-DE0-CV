// Self-checking tests for the picoMIPS program counter: reset, increment, hold
// and wrap.
`timescale 1ns / 1ps

module pc_tb;

  localparam int Psize = 5;

  // reset starts low and is raised below, because the counter's reset is
  // asynchronous and modelled the conventional way, on `posedge reset`. A
  // testbench that holds reset high from time zero never produces that edge.
  logic clk = 0, reset = 0, PCincr = 0;
  wire [Psize-1:0] PCout;

  int errors = 0;

  pc #(.Psize(Psize)) PRC0 (.clk(clk), .reset(reset), .PCincr(PCincr), .PCout(PCout));

  always #5 clk = ~clk;

  task automatic check(input [Psize-1:0] want, input string what);
    begin
      if (PCout !== want) begin
        $display("FAIL %s: PCout=%0d, want %0d", what, PCout, want);
        errors++;
      end
    end
  endtask

  initial begin
    // Reset is asynchronous, so it must take effect without a clock edge.
    #1 reset = 1;
    #1 check(5'd0, "asynchronous reset");

    @(negedge clk);
    reset  = 0;
    PCincr = 1;
    repeat (3) @(posedge clk);
    #1 check(5'd3, "three increments");

    // Holding must not lose the value.
    @(negedge clk);
    PCincr = 0;
    repeat (4) @(posedge clk);
    #1 check(5'd3, "holds while PCincr is low");

    @(negedge clk);
    PCincr = 1;
    @(posedge clk);
    #1 check(5'd4, "resumes counting");

    // Reset mid-count, again with no clock edge.
    reset = 1;
    #1 check(5'd0, "reset while counting");
    @(negedge clk);
    reset = 0;

    // Wrap around the top of the address space rather than saturating.
    repeat (32) @(posedge clk);
    #1 check(5'd0, "wraps after 2**Psize");

    if (errors == 0) $display("pc_tb: PASS");
    else begin
      $display("pc_tb: FAIL (%0d errors)", errors);
      $fatal(1);
    end
    $finish;
  end

endmodule
