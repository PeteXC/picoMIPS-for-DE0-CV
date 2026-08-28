// FPGA wrapper for the PRISM-16 SoC, aimed at the Intel/Altera boards this
// project has always targeted (DE0-CV, DE1-SoC).
//
// The core runs from a divided clock so that a program's LED activity is
// visible, KEY[0] is an active-low reset, SW drives the switch register, LEDR
// shows the LED register, and the seven-segment displays show the HEX register.
// Synthesise this module (see synthesis/ for the Quartus project); the program
// image is baked in through the IMEM_INIT/DMEM_INIT parameters. Build one with
//
//   make build/peb/primes.hex
//
// and point IMEM_INIT/DMEM_INIT at the resulting .hex and .data.hex. The paths
// are resolved by $readmemh against the tool's working directory, which for
// Quartus is the project directory (synthesis/), hence the leading `../`.

`timescale 1ns / 1ps

module prism16_fpga_top #(
    parameter int CLOCK_DIVIDE_BITS = 20,  // ~50 Hz core clock from a 50 MHz input
    parameter int IMEM_ADDR_BITS = 11,
    parameter int DMEM_ADDR_BITS = 11,
    parameter     IMEM_INIT = "../build/peb/primes.hex",
    parameter     DMEM_INIT = "../build/peb/primes.data.hex"
) (
    input  wire        CLOCK_50,
    input  wire [3:0]  KEY,     // active low
    input  wire [9:0]  SW,
    output wire [9:0]  LEDR,
    output wire [6:0]  HEX0,
    output wire [6:0]  HEX1,
    output wire [6:0]  HEX2,
    output wire [6:0]  HEX3
);

  wire rst = ~KEY[0];

  // Slow clock, so that a human can watch the program run.
  logic [CLOCK_DIVIDE_BITS-1:0] divider = '0;
  always_ff @(posedge CLOCK_50) divider <= divider + 1'b1;
  wire core_clk = divider[CLOCK_DIVIDE_BITS-1];

  wire [15:0] leds, hex;
  wire [15:0] pc, fault_pc, exit_code;
  wire halted, faulted, retire, uart_valid;
  wire [7:0] uart_data;

  prism16_soc #(
      .MUL_ENABLE(1),
      .IMEM_ADDR_BITS(IMEM_ADDR_BITS),
      .DMEM_ADDR_BITS(DMEM_ADDR_BITS),
      .IMEM_INIT(IMEM_INIT),
      .DMEM_INIT(DMEM_INIT)
  ) soc (
      .clk(core_clk),
      .rst(rst),
      .switches({6'b0, SW}),
      .leds(leds),
      .hex(hex),
      .uart_valid(uart_valid),
      .uart_data(uart_data),
      .pc(pc),
      .halted(halted),
      .faulted(faulted),
      .fault_pc(fault_pc),
      .exit_code(exit_code),
      .retire(retire)
  );

  // LEDR[7:0] mirror the LED register; the top two LEDs report the core state,
  // which is the difference between "finished" and "crashed" on a board with no
  // console.
  assign LEDR[7:0] = leds[7:0];
  assign LEDR[8]   = halted;
  assign LEDR[9]   = faulted;

  prism16_seven_seg d0 (.value(hex[3:0]), .segments(HEX0));
  prism16_seven_seg d1 (.value(hex[7:4]), .segments(HEX1));
  prism16_seven_seg d2 (.value(hex[11:8]), .segments(HEX2));
  prism16_seven_seg d3 (.value(hex[15:12]), .segments(HEX3));

endmodule

// Hexadecimal to seven-segment decoder, active low as on the DE-series boards.
module prism16_seven_seg (
    input  wire [3:0] value,
    output logic [6:0] segments
);
  always_comb begin
    case (value)
      4'h0: segments = 7'b1000000;
      4'h1: segments = 7'b1111001;
      4'h2: segments = 7'b0100100;
      4'h3: segments = 7'b0110000;
      4'h4: segments = 7'b0011001;
      4'h5: segments = 7'b0010010;
      4'h6: segments = 7'b0000010;
      4'h7: segments = 7'b1111000;
      4'h8: segments = 7'b0000000;
      4'h9: segments = 7'b0010000;
      4'hA: segments = 7'b0001000;
      4'hB: segments = 7'b0000011;
      4'hC: segments = 7'b1000110;
      4'hD: segments = 7'b0100001;
      4'hE: segments = 7'b0000110;
      4'hF: segments = 7'b0001110;
      default: segments = 7'b1111111;
    endcase
  end
endmodule
