// Co-simulation harness: run an assembled image on the RTL and write out the
// final architectural state and console output in exactly the format
// `prism run -dump-state` produces, so the two can be compared with diff.
//
//   iverilog -g2012 ... -o cosim
//   ./cosim +imem=prog.hex +dmem=prog.data.hex +state=rtl.state +uart=rtl.txt
//
// This is what makes the RTL and the reference emulator one design rather than
// two: every example program in the repository is run through both and the
// results are compared byte for byte.

`timescale 1ns / 1ps
`include "prism16_isa.svh"

module tb_prism16_cosim;

  localparam int IMEM_ADDR_BITS = 12;  // 4 KiWord of code
  localparam int DMEM_ADDR_BITS = 12;  // 4 KiWord of data

  logic clk = 0, rst = 1;
  logic [15:0] switches = 16'h0000;

  wire [15:0] leds, hex, pc, fault_pc, exit_code;
  wire halted, faulted, retire, uart_valid;
  wire [7:0] uart_data;

  string imem_file, dmem_file, state_file, uart_file;
  int dump_words = 64;
  int max_cycles = 20_000_000;
  int switch_value = 0;

  int cycles = 0;
  int retired = 0;
  int uart_fd = 0;

  prism16_soc #(
      .MUL_ENABLE(1),
      .IMEM_ADDR_BITS(IMEM_ADDR_BITS),
      .DMEM_ADDR_BITS(DMEM_ADDR_BITS)
  ) dut (
      .clk(clk),
      .rst(rst),
      .switches(switches),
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

  always #5 clk = ~clk;

  always @(posedge clk) begin
    if (!rst) begin
      cycles++;
      if (retire) retired++;
    end
  end

  // Console output.
  always @(posedge clk) begin
    if (uart_valid) begin
      $write("%c", uart_data);
      if (uart_fd != 0) $fwrite(uart_fd, "%c", uart_data);
    end
  end

  // Writes the same lines, in the same order, as the emulator's -dump-state, so
  // that the two files can be compared with a plain diff. Icarus prints %X in
  // lower case, so the emulator emits lower case too.
  task automatic write_state();
    int fd;
    logic [15:0] addr;
    begin
      if (state_file != "") begin
        fd = $fopen(state_file, "w");
        if (fd == 0) begin
          $display("tb_prism16_cosim: cannot write %s", state_file);
          $fatal(1);
        end
        $fwrite(fd, "pc %04x\n", pc);
        $fwrite(fd, "halted %0d\n", (halted || faulted) ? 1 : 0);
        $fwrite(fd, "fault %0d\n", faulted ? 1 : 0);
        $fwrite(fd, "exit %04x\n", exit_code);
        $fwrite(fd, "x0 %04x\n", 16'h0000);
        for (int i = 1; i < 8; i++) $fwrite(fd, "x%0d %04x\n", i, dut.core.rf.regs[i]);
        $fwrite(fd, "led %04x\n", leds);
        $fwrite(fd, "hex %04x\n", hex);
        for (int i = 0; i < dump_words; i++) begin
          // Truncated to 16 bits explicitly: the sum would otherwise widen to an
          // integer and print eight digits.
          addr = `P16_DATA_BASE + 16'(2 * i);
          $fwrite(fd, "m%04x %04x\n", addr, dut.dmem.mem[i]);
        end
        $fclose(fd);
      end
    end
  endtask

  initial begin
    if (!$value$plusargs("imem=%s", imem_file)) begin
      $display("tb_prism16_cosim: need +imem=<file.hex>");
      $fatal(1);
    end
    void'($value$plusargs("dmem=%s", dmem_file));
    void'($value$plusargs("state=%s", state_file));
    void'($value$plusargs("uart=%s", uart_file));
    void'($value$plusargs("dump_words=%d", dump_words));
    void'($value$plusargs("max_cycles=%d", max_cycles));
    void'($value$plusargs("switches=%d", switch_value));
    switches = switch_value[15:0];

    // Load after time zero so the memories' own initialisation has run.
    #1;
    $readmemh(imem_file, dut.imem.mem);
    if (dmem_file != "") $readmemh(dmem_file, dut.dmem.mem);
    if (uart_file != "") uart_fd = $fopen(uart_file, "w");

    repeat (4) @(posedge clk);
    @(negedge clk);
    rst = 0;

    while (!halted && !faulted && cycles < max_cycles) @(posedge clk);
    #1;

    if (!halted && !faulted) begin
      $display("\ntb_prism16_cosim: FAIL - still running after %0d cycles", cycles);
      write_state();
      if (uart_fd != 0) $fclose(uart_fd);
      $fatal(1);
    end

    write_state();
    if (uart_fd != 0) $fclose(uart_fd);

    if (faulted)
      $display("\ntb_prism16_cosim: fault at pc 0x%04X after %0d cycles", fault_pc, cycles);
    else
      $display("\ntb_prism16_cosim: halted, exit=%0d, %0d instructions in %0d cycles (%.2f CPI)",
               exit_code, retired, cycles, real'(cycles) / real'(retired == 0 ? 1 : retired));
    $finish;
  end

endmodule
