// Directed tests for behaviour that the final architectural state does not
// show: reset, the retire pulse, faults, and that a halted core really stops.
//
// The programs are short enough to hold as instruction words. Each one is the
// output of `prism asm` on the assembly quoted beside it, so the encodings can
// be regenerated rather than trusted.

`timescale 1ns / 1ps
`include "prism16_isa.svh"

module tb_prism16_core;

  localparam int MEM_WORDS = 256;

  logic clk = 0, rst = 1;
  logic [15:0] switches = 16'h0000;
  wire [15:0] leds, hex, pc, fault_pc, exit_code;
  wire halted, faulted, retire, uart_valid;
  wire [7:0] uart_data;

  int errors = 0;
  int retire_count = 0;
  int cycles = 0;

  // Program under test, filled in before each load_program(n).
  logic [15:0] words[0:31];

  prism16_soc #(
      .MUL_ENABLE(1),
      .IMEM_ADDR_BITS(8),
      .DMEM_ADDR_BITS(8)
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
  always @(posedge clk) if (retire && !rst) retire_count++;

  task automatic check_eq(input [15:0] got, input [15:0] want, input string name);
    if (got !== want) begin
      $display("FAIL %s: got %04h (%0d), want %04h (%0d)", name, got, got, want, want);
      errors++;
    end
  endtask

  task automatic check_int(input int got, input int want, input string name);
    if (got != want) begin
      $display("FAIL %s: got %0d, want %0d", name, got, want);
      errors++;
    end
  endtask

  task automatic check_true(input logic cond, input string name);
    if (cond !== 1'b1) begin
      $display("FAIL %s", name);
      errors++;
    end
  endtask

  task automatic load_program(input int n);
    begin
      rst = 1;
      @(posedge clk);
      for (int i = 0; i < MEM_WORDS; i++) begin
        dut.imem.mem[i] = 16'h0000;
        dut.dmem.mem[i] = 16'h0000;
      end
      for (int i = 0; i < n; i++) dut.imem.mem[i] = words[i];
      retire_count = 0;
      repeat (2) @(posedge clk);
      @(negedge clk);
      rst = 0;
    end
  endtask

  task automatic run_until_stop(input int budget);
    begin
      cycles = 0;
      while (!halted && !faulted && cycles < budget) begin
        @(posedge clk);
        cycles++;
      end
      #1;
    end
  endtask

  initial begin
    // ---------------------------------------------------------------
    // li a0, 7 ; halt
    words[0] = 16'h7607;
    words[1] = 16'hF003;
    load_program(2);
    run_until_stop(100);
    check_true(halted, "core halts on halt");
    check_true(!faulted, "halt does not raise a fault");
    check_eq(exit_code, 16'd7, "exit status comes from a0");
    check_eq(pc, 16'h0004, "pc advances past the halt");
    check_int(retire_count, 1, "instructions retired before halt");
    repeat (20) @(posedge clk);
    check_eq(pc, 16'h0004, "a halted core stops fetching");

    // ---------------------------------------------------------------
    // A reserved encoding (op=ALX, fn=6) must fault where it sits.
    words[0] = 16'h1006;
    words[1] = 16'hF003;
    load_program(2);
    run_until_stop(100);
    check_true(faulted, "reserved encoding faults");
    check_eq(fault_pc, 16'h0000, "fault_pc is the faulting instruction");
    check_true(!halted, "a fault is not a halt");

    // ---------------------------------------------------------------
    // li t0, 1 ; lw a0, 0(t0)  -- an odd word address is a fault
    words[0] = 16'h7A01;
    words[1] = 16'h8740;
    words[2] = 16'hF003;
    load_program(3);
    run_until_stop(100);
    check_true(faulted, "misaligned lw faults");
    check_eq(fault_pc, 16'h0002, "misaligned fault_pc");

    // ---------------------------------------------------------------
    //   li a0, 5 ; li a1, 0
    // loop:
    //   addi a1, a1, 3 ; addi a0, a0, -1 ; bne a0, zero, loop
    //   la t0, 0x8000 ; sw a1, 0(t0) ; lw t1, 0(t0) ; halt
    words[0] = 16'h7605;
    words[1] = 16'h7800;
    words[2] = 16'h2903;
    words[3] = 16'h26FF;
    words[4] = 16'hD0FE;
    words[5] = 16'h7A00;
    words[6] = 16'h7B80;
    words[7] = 16'h9940;
    words[8] = 16'h8D40;
    words[9] = 16'hF003;
    load_program(10);
    run_until_stop(400);
    check_true(halted, "loop program halts");
    check_eq(dut.core.rf.regs[4], 16'd15, "a1 accumulated 5*3");
    check_eq(dut.core.rf.regs[6], 16'd15, "t1 holds the value loaded back");
    check_eq(dut.dmem.mem[0], 16'd15, "the store reached data memory");
    // 2 setup + 5*3 loop + 2 for the la pair + sw + lw, and the halt itself
    // does not retire. The reference emulator reports 22 for the same image.
    check_int(retire_count, 21, "instructions retired");
    check_true(cycles >= 2 * 22 && cycles <= 3 * 22, "two to three cycles per instruction");

    if (errors == 0) $display("tb_prism16_core: PASS (%0d cycles for the last program)", cycles);
    else begin
      $display("tb_prism16_core: FAIL (%0d errors)", errors);
      $fatal(1);
    end
    $finish;
  end

  initial begin
    #200000;
    $display("tb_prism16_core: FAIL (timeout)");
    $fatal(1);
  end

endmodule
