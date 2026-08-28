// Self-checking tests for the picoMIPS program memory.
//
// Loads the affine program and checks the first few words against the hex file,
// then checks that addresses past the end of the program read as zero, which
// decodes as a harmless no-op rather than the X the original returned.
`timescale 1ns / 1ps

module ROM_tb;

  localparam int Psize = 5;
  localparam int Isize = 12;  // 13-bit instruction word

  logic [Psize-1:0] address;
  wire  [Isize:0]   I;

  int errors = 0;

  ROM #(
      .Psize(Psize),
      .Isize(Isize),
      .INIT_FILE("hw/picomips/programs/affine2.hex")
  ) ROM0 (
      .address(address),
      .I(I)
  );

  task automatic check(input [Psize-1:0] addr, input [Isize:0] want, input string what);
    begin
      address = addr;
      #1;
      if (I !== want) begin
        $display("FAIL %s: I[%0d]=%04h, want %04h", what, addr, I, want);
        errors++;
      end
    end
  endtask

  initial begin
    // The affine program, from hw/picomips/programs/affine2.hex.
    check(5'd0,  13'h0260, "LDI 0.75 into r2");
    check(5'd1,  13'h0340, "LDI 0.50 into r3");
    check(5'd2,  13'h0400, "LDP into r0");
    check(5'd3,  13'h0500, "LDP into r1");
    check(5'd4,  13'h1202, "MUL r2 = r0 * r2");
    check(5'd5,  13'h1313, "MUL r3 = r1 * r3");
    check(5'd6,  13'h0A32, "ADD r2 = r3 + r2");
    check(5'd7,  13'h0E14, "ADDI r2 += 20");
    check(5'd8,  13'h14C0, "MULI r0 *= -0.5");
    check(5'd9,  13'h1560, "MULI r1 *= 0.75");
    check(5'd10, 13'h0B01, "ADD r3 = r0 + r1");
    check(5'd11, 13'h0FEC, "ADDI r3 += -20");
    check(5'd12, 13'h0500, "LDP into r1 to display");

    // Everything past the program is zero, which is `LDI r0, 0`: defined and
    // harmless. The original declared only thirteen words, so these read X and
    // the X reached the decoder.
    for (int a = 13; a < 32; a++) begin
      check(a[Psize-1:0], '0, "past the end of the program");
    end

    if (errors == 0) $display("ROM_tb: PASS");
    else begin
      $display("ROM_tb: FAIL (%0d errors)", errors);
      $fatal(1);
    end
    $finish;
  end

endmodule
