// Self-checking tests for the picoMIPS switch input port.
//
// The port turns a human flicking a switch into two single-cycle pulses: `w` on
// the rising edge of loadSwitch, to latch the switch value into a register, and
// `portDone` on the falling edge, to let the stalled program continue.
`timescale 1ns / 1ps

module port_tb;

  logic clk = 0, reset = 0, portStart = 0, loadSwitch = 0;
  wire  w, portDone, dispX2, dispY2;

  int errors = 0;

  port PRT0 (
      .clk(clk), .reset(reset), .portStart(portStart), .loadSwitch(loadSwitch),
      .w(w), .portDone(portDone), .dispX2(dispX2), .dispY2(dispY2)
  );

  always #5 clk = ~clk;

  task automatic check(input logic got, input logic want, input string what);
    begin
      if (got !== want) begin
        $display("FAIL %s: got %b, want %b at time %0t", what, got, want, $time);
        errors++;
      end
    end
  endtask

  // Waits up to `budget` clock edges for one of the pulse outputs to go high.
  // Icarus has no support for `ref` task arguments, hence the selector.
  localparam int SIG_W = 0, SIG_DONE = 1;

  task automatic wait_for(input int which, input int budget, output bit seen);
    begin
      seen = 0;
      for (int i = 0; i < budget && !seen; i++) begin
        @(posedge clk);
        #1;
        if (which == SIG_W && w === 1'b1) seen = 1;
        if (which == SIG_DONE && portDone === 1'b1) seen = 1;
      end
    end
  endtask

  bit seen;

  initial begin
    #1 reset = 1;
    #1;
    // Everything defined straight out of reset, which is the whole point of
    // adding one.
    check(w, 1'b0, "w low after reset");
    check(portDone, 1'b0, "portDone low after reset");
    check(dispX2, 1'b0, "dispX2 low after reset");
    check(dispY2, 1'b0, "dispY2 low after reset");

    @(negedge clk);
    reset = 0;

    // Idle: with portStart low the port stays quiet however the switch moves.
    loadSwitch = 1;
    repeat (3) @(posedge clk);
    #1 check(w, 1'b0, "no write while portStart is low");
    loadSwitch = 0;
    repeat (3) @(posedge clk);
    #1 check(portDone, 1'b0, "no completion while portStart is low");

    // A handshake. The CPU asserts portStart because it is stalled on an LDP.
    @(negedge clk);
    portStart = 1;

    // Rising edge of loadSwitch: the port asks for a register write.
    @(negedge clk);
    loadSwitch = 1;
    wait_for(SIG_W, 4, seen);
    if (!seen) begin
      $display("FAIL: no write pulse on the rising edge of loadSwitch");
      errors++;
    end
    check(dispY2, 1'b1, "dispY2 while the switch is held");

    // Falling edge: the port reports the handshake complete.
    @(negedge clk);
    loadSwitch = 0;
    wait_for(SIG_DONE, 4, seen);
    if (!seen) begin
      $display("FAIL: no completion pulse on the falling edge of loadSwitch");
      errors++;
    end
    check(dispX2, 1'b1, "dispX2 once the switch is released");

    // Dropping portStart clears the handshake so the next LDP starts clean.
    @(negedge clk);
    portStart = 0;
    repeat (2) @(posedge clk);
    #1;
    check(w, 1'b0, "w cleared when portStart drops");
    check(portDone, 1'b0, "portDone cleared when portStart drops");

    if (errors == 0) $display("port_tb: PASS");
    else begin
      $display("port_tb: FAIL (%0d errors)", errors);
      $fatal(1);
    end
    $finish;
  end

endmodule
