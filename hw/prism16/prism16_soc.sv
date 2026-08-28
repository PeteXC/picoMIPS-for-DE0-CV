// PRISM-16 reference system: core, instruction memory, data memory and the
// memory-mapped devices of docs/prism16-isa.md §6.1.
//
// Address decoding follows the ISA's memory map:
//
//   0x0000 .. DATA_BASE-1   instruction memory (readable by loads)
//   DATA_BASE .. 0xFEFF     data memory
//   0xFF00 .. 0xFFFF        devices
//
// Every read source is registered, so the read-data mux selects on the region
// captured when the address was issued.

`timescale 1ns / 1ps

`include "prism16_isa.svh"

module prism16_soc #(
    parameter bit MUL_ENABLE  = 1,
    parameter int IMEM_ADDR_BITS = 11,  // 2 KiWord = 4 KiB of code
    parameter int DMEM_ADDR_BITS = 11,  // 2 KiWord = 4 KiB of data
    parameter     IMEM_INIT = "",
    parameter     DMEM_INIT = ""
) (
    input  wire        clk,
    input  wire        rst,

    input  wire [15:0] switches,
    output logic [15:0] leds,
    output logic [15:0] hex,

    // Character output: uart_valid pulses with a byte written to the UART.
    output logic       uart_valid,
    output logic [7:0] uart_data,

    output wire [15:0] pc,
    output wire        halted,
    output wire        faulted,
    output wire [15:0] fault_pc,
    output wire [15:0] exit_code,
    output wire        retire
);

  localparam logic [15:0] DATA_BASE = `P16_DATA_BASE;
  localparam logic [15:0] MMIO_BASE = `P16_MMIO_BASE;

  wire [15:0] imem_addr;
  wire [15:0] imem_rdata;

  wire [15:0] dmem_addr;
  wire [15:0] dmem_wdata;
  wire [1:0]  dmem_be;
  wire        dmem_we;
  wire        dmem_re;
  logic [15:0] dmem_rdata;

  prism16_core #(.MUL_ENABLE(MUL_ENABLE)) core (
      .clk(clk),
      .rst(rst),
      .imem_addr(imem_addr),
      .imem_rdata(imem_rdata),
      .dmem_addr(dmem_addr),
      .dmem_wdata(dmem_wdata),
      .dmem_be(dmem_be),
      .dmem_we(dmem_we),
      .dmem_re(dmem_re),
      .dmem_rdata(dmem_rdata),
      .pc_out(pc),
      .halted(halted),
      .faulted(faulted),
      .fault_pc(fault_pc),
      .exit_code(exit_code),
      .retire(retire)
  );

  // ---------------------------------------------------------------- decode
  wire in_rom  = (dmem_addr < DATA_BASE);
  wire in_mmio = (dmem_addr >= MMIO_BASE);
  wire in_ram  = !in_rom && !in_mmio;

  wire [15:0] rom_drdata;
  wire [15:0] ram_rdata;
  logic [15:0] mmio_rdata;

  prism16_imem #(
      .ADDR_BITS(IMEM_ADDR_BITS),
      .INIT_FILE(IMEM_INIT)
  ) imem (
      .clk(clk),
      .iaddr(imem_addr),
      .irdata(imem_rdata),
      .daddr(dmem_addr),
      .drdata(rom_drdata)
  );

  prism16_dmem #(
      .ADDR_BITS(DMEM_ADDR_BITS),
      .INIT_FILE(DMEM_INIT)
  ) dmem (
      .clk(clk),
      .addr(dmem_addr - DATA_BASE),
      .wdata(dmem_wdata),
      .be(dmem_be),
      .we(dmem_we && in_ram),
      .rdata(ram_rdata)
  );

  // The region of the access in flight, so the read mux lines up with the
  // one-cycle memory latency.
  logic [1:0] read_region;
  localparam logic [1:0] R_ROM = 2'd0, R_RAM = 2'd1, R_MMIO = 2'd2;

  always_ff @(posedge clk) begin
    if (rst) read_region <= R_ROM;
    else if (in_mmio) read_region <= R_MMIO;
    else if (in_rom) read_region <= R_ROM;
    else read_region <= R_RAM;
  end

  always_comb begin
    case (read_region)
      R_RAM:   dmem_rdata = ram_rdata;
      R_MMIO:  dmem_rdata = mmio_rdata;
      default: dmem_rdata = rom_drdata;
    endcase
  end

  // ---------------------------------------------------------------- devices
  logic [31:0] cycle_count;

  always_ff @(posedge clk) begin
    if (rst) begin
      leds        <= 16'h0000;
      hex         <= 16'h0000;
      uart_valid  <= 1'b0;
      uart_data   <= 8'h00;
      mmio_rdata  <= 16'h0000;
      cycle_count <= 32'd0;
    end else begin
      cycle_count <= cycle_count + 32'd1;
      uart_valid  <= 1'b0;

      if (dmem_we && in_mmio) begin
        case (dmem_addr)
          `P16_MMIO_LED: leds <= dmem_wdata;
          `P16_MMIO_HEX: hex <= dmem_wdata;
          `P16_MMIO_UART: begin
            uart_valid <= 1'b1;
            uart_data  <= dmem_wdata[7:0];
          end
          default: ;  // writes to read-only or unmapped registers are dropped
        endcase
      end

      // Reads are registered so that devices behave like the memories.
      case (dmem_addr)
        `P16_MMIO_LED:     mmio_rdata <= leds;
        `P16_MMIO_SW:      mmio_rdata <= switches;
        `P16_MMIO_UART:    mmio_rdata <= 16'h0001;  // transmitter always ready
        `P16_MMIO_CYCLE_L: mmio_rdata <= cycle_count[15:0];
        `P16_MMIO_CYCLE_H: mmio_rdata <= cycle_count[31:16];
        `P16_MMIO_HEX:     mmio_rdata <= hex;
        default:           mmio_rdata <= 16'h0000;
      endcase
    end
  end

endmodule
