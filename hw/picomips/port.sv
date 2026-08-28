// picoMIPS switch input port.
//
// The LDP instruction stalls the program counter until this port says it is
// done, so that the CPU can wait for a human to set the switches and flick the
// load switch. What the port really does is detect edges on loadSwitch:
//
//   rising edge  (thisState 1, lastState 0) -> w, latching the switches
//   falling edge (thisState 0, lastState 1) -> portDone, releasing the stall
//
// dispX2 and dispY2 say which of the two result registers the CPU should show
// while the port is being used.
`timescale 1ns / 1ps

// dataSwitch is deliberately absent: the port only handles the handshake, and
// the switch value itself goes straight into the ALU operand mux in cpu.sv. The
// original declared a dataSwitch input here and never read it.
module port (
    input  wire  clk,
    input  wire  reset,
    input  wire  portStart,
    input  wire  loadSwitch,
    output logic w,
    output logic portDone,
    output logic dispX2,
    output logic dispY2
);

  logic thisState, lastState;

  // The original had no reset at all. On an FPGA the flops come up at zero and
  // it happens to work; in simulation the state and every output stayed X for
  // the whole run, which was enough to make the CPU testbench meaningless.
  //
  // Asynchronous, to match the program counter: a design with two different
  // reset styles is a trap for whoever wires up the board.
  always_ff @(posedge clk or posedge reset) begin
    if (reset) begin
      w         <= 1'b0;
      portDone  <= 1'b0;
      dispX2    <= 1'b0;
      dispY2    <= 1'b0;
      thisState <= 1'b0;
      lastState <= 1'b0;
    end else if (!portStart) begin
      w         <= 1'b0;
      portDone  <= 1'b0;
      lastState <= thisState;
    end else begin
      thisState <= loadSwitch;
      dispX2    <= 1'b0;
      dispY2    <= 1'b0;
      lastState <= thisState;

      case (thisState)
        1'b0: begin
          dispX2 <= 1'b1;
          if (thisState != lastState) begin
            portDone <= 1'b1;
            w        <= 1'b0;
          end
        end

        1'b1: begin
          dispY2 <= 1'b1;
          if (thisState != lastState) begin
            portDone <= 1'b0;
            w        <= 1'b1;
          end
        end

        default: ;
      endcase
    end
  end

endmodule
