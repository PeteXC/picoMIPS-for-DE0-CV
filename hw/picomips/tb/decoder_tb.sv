// Self-checking tests for the picoMIPS instruction decoder.
//
// Every opcode is checked against the control signals it is supposed to produce,
// including the LDP stall: it must hold the program counter while the switch
// handshake is in progress and release it once the port reports completion.
`timescale 1ns / 1ps

`include "alucodes.sv"
`include "opcodes.sv"

module decoder_tb;

  logic [2:0] opcode;
  logic loadSwitch, portDone;
  wire PCincr, imm, switchControl, portStart, w;
  wire [2:0] ALUfunc;

  int errors = 0;

  decoder DCR0 (
      .loadSwitch(loadSwitch),
      .portDone(portDone),
      .opcode(opcode),
      .PCincr(PCincr),
      .ALUfunc(ALUfunc),
      .imm(imm),
      .switchControl(switchControl),
      .portStart(portStart),
      .w(w)
  );

  // One expectation per control signal, in the order they appear on the
  // interface, so a failure names the signal rather than a bit position.
  task automatic check_decode(input [2:0] op,
                        input want_PCincr, input [2:0] want_ALUfunc,
                        input want_imm, input want_switchControl,
                        input want_portStart, input want_w,
                        input string what);
    begin
      opcode = op;
      #1;
      if (PCincr !== want_PCincr) begin
        $display("FAIL %s: PCincr=%b, want %b", what, PCincr, want_PCincr);
        errors++;
      end
      if (ALUfunc !== want_ALUfunc) begin
        $display("FAIL %s: ALUfunc=%03b, want %03b", what, ALUfunc, want_ALUfunc);
        errors++;
      end
      if (imm !== want_imm) begin
        $display("FAIL %s: imm=%b, want %b", what, imm, want_imm);
        errors++;
      end
      if (switchControl !== want_switchControl) begin
        $display("FAIL %s: switchControl=%b, want %b", what, switchControl, want_switchControl);
        errors++;
      end
      if (portStart !== want_portStart) begin
        $display("FAIL %s: portStart=%b, want %b", what, portStart, want_portStart);
        errors++;
      end
      if (w !== want_w) begin
        $display("FAIL %s: w=%b, want %b", what, w, want_w);
        errors++;
      end
      #1;
    end
  endtask

  initial begin
    loadSwitch = 1'b0;
    portDone   = 1'b0;

    //                     PCincr  ALUfunc  imm  switch  portStart  w
    check_decode(`LDI,           1'b1,   `RB,     1'b1, 1'b0,  1'b0,      1'b1, "LDI");
    check_decode(`ADD,           1'b1,   `RADD,   1'b0, 1'b0,  1'b0,      1'b1, "ADD");
    check_decode(`ADDI,          1'b1,   `RADD,   1'b1, 1'b0,  1'b0,      1'b1, "ADDI");
    check_decode(`MUL,           1'b1,   `RMUL,   1'b0, 1'b0,  1'b0,      1'b1, "MUL");
    check_decode(`MULI,          1'b1,   `RMUL,   1'b1, 1'b0,  1'b0,      1'b1, "MULI");

    // LDP while the handshake is outstanding: stall and drive the port.
    portDone = 1'b0;
    check_decode(`LDP,           1'b0,   `RB,     1'b1, 1'b1,  1'b1,      1'b0, "LDP stalls");

    // LDP once the port is done: advance and stop driving it. The register write
    // during LDP comes from the port, not from the decoder, so w stays low.
    portDone = 1'b1;
    check_decode(`LDP,           1'b1,   `RB,     1'b0, 1'b0,  1'b0,      1'b0, "LDP releases");

    // The two unused encodings must behave as no-ops: no register write and no
    // port activity, so a program that runs off the end cannot corrupt state.
    portDone = 1'b0;
    check_decode(3'b110,         1'b1,   `RA,     1'b0, 1'b0,  1'b0,      1'b0, "unused encoding 110");
    check_decode(3'b111,         1'b1,   `RA,     1'b0, 1'b0,  1'b0,      1'b0, "unused encoding 111");

    // loadSwitch is not decoded, so nothing may depend on it.
    opcode = `ADD;
    loadSwitch = 1'b0;
    #1;
    begin
      logic saved_PCincr, saved_w;
      saved_PCincr = PCincr;
      saved_w = w;
      loadSwitch = 1'b1;
      #1;
      if (PCincr !== saved_PCincr || w !== saved_w) begin
        $display("FAIL: the decoder reacted to loadSwitch");
        errors++;
      end
    end

    if (errors == 0) $display("decoder_tb: PASS");
    else begin
      $display("decoder_tb: FAIL (%0d errors)", errors);
      $fatal(1);
    end
    $finish;
  end

endmodule
