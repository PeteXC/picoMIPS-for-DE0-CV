// picoMIPS CPU: the original 8-bit processor this repository was built around,
// sized to compute one affine transform of a 2-D coordinate pair.
//
// Single cycle, four registers, six opcodes, and an instruction word of n+5
// bits. Everything is combinational between the program counter and the register
// write, so one instruction retires per clock.
//
// The instruction layout, for n = 8 and Isize = n+4 = 12 (a 13-bit word):
//
//    12  10 9   8 7    4 3    0
//   +------+-----+------+------+
//   |opcode| dst | src1 | src2 |      register-register forms
//   +------+-----+------+------+
//   |opcode| dst |   immediate |      immediate forms (the low n bits)
//   +------+-----+-------------+
//
// See docs/prism16-isa.md for the successor ISA, which is what the rest of this
// repository is about; this module is kept because it is the design the report
// in docs/ describes and the baseline the new one is measured against.
`timescale 1ns / 1ps

`include "alucodes.sv"

module cpu #(
    parameter int n = 8,  // data bus width
    // The program image, as a path for $readmemh. Relative paths resolve against
    // the simulator's working directory, which for `make` is the repository root.
    parameter PROGRAM = "hw/picomips/programs/affine2.hex"
) (
    input  wire clk,
    input  wire reset,
    input  wire loadSwitch,
    input  wire [n-1:0] dataSwitch,
    output logic [n-1:0] outport
);

  localparam int Psize = 5;    // up to 32 instructions
  localparam int Isize = n + 4;  // top instruction bit, so Isize+1 bits wide

  // ALU
  wire [2:0]   ALUfunc;
  wire         imm;
  wire [n-1:0] AluA, AluB;

  // Register file
  wire [n-1:0] Rdata1, Rdata2, Rdata3, Wdata, outX2, outY2;
  wire         w;

  // Program counter and program memory
  wire             PCincr;
  wire [Psize-1:0] ProgAddress;
  wire [Isize:0]   I;

  // Decoder and port
  wire dispX2, dispY2, switchControl, wDCR;
  wire portStart, portDone, wPRT;

  pc #(.Psize(Psize)) PRC0 (
      .clk(clk),
      .reset(reset),
      .PCincr(PCincr),
      .PCout(ProgAddress)
  );

  ROM #(.Psize(Psize), .Isize(Isize), .INIT_FILE(PROGRAM)) ROM0 (
      .address(ProgAddress),
      .I(I)
  );

  decoder DCR0 (
      .loadSwitch(loadSwitch),
      .portDone(portDone),
      .opcode(I[Isize:Isize-2]),
      .PCincr(PCincr),
      .ALUfunc(ALUfunc),
      .imm(imm),
      .w(wDCR),
      .switchControl(switchControl),
      .portStart(portStart)
  );

  port PRT0 (
      .clk(clk),
      .reset(reset),
      .portStart(portStart),
      .loadSwitch(loadSwitch),
      .w(wPRT),
      .portDone(portDone),
      .dispX2(dispX2),
      .dispY2(dispY2)
  );

  registers #(.n(n)) GPR0 (
      .clk(clk),
      .w(w),
      .Wdata(Wdata),
      .srcAddr1(I[Isize-5:Isize-8]),
      .srcAddr2(I[Isize-9:0]),
      .dstAddr(I[Isize-3:Isize-4]),
      .srcData1(Rdata1),
      .srcData2(Rdata2),
      .dstData(Rdata3),
      .outX2(outX2),
      .outY2(outY2)
  );

  alu #(.n(n)) ALU0 (
      .a(AluA),
      .b(AluB),
      .func(ALUfunc),
      .result(Wdata)
  );

  // Operand B is the switch input during LDP, the instruction's immediate field
  // for the immediate forms, and the second source register otherwise.
  assign AluB = switchControl ? dataSwitch : (imm ? I[n-1:0] : Rdata2);

  // The immediate forms accumulate into the destination register, so operand A
  // is the destination rather than the first source.
  assign AluA = imm ? Rdata3 : Rdata1;

  assign w = switchControl ? wPRT : wDCR;

  // The port picks which of the two result registers to display. The original
  // drove the output to all-X when neither was selected, which synthesis is free
  // to treat as a don't-care but which makes a simulation of the whole CPU report
  // X for most of the run and hides real problems. Defaulting to the x' register
  // keeps it combinational, as it was, and defined.
  always_comb begin
    if (dispY2) outport = outY2;
    else outport = outX2;
  end

endmodule
