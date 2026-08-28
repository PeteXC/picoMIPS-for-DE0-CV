// ALU function codes, shared by the ALU, the decoder and the CPU.
//
// Include-guarded because several modules include this file and a design that
// pulls in more than one of them would otherwise redefine every macro.
`ifndef PICOMIPS_ALUCODES_SV
`define PICOMIPS_ALUCODES_SV

`define RA      3'b000  // pass operand A
`define RB      3'b001  // pass operand B
`define RADD    3'b010  // A + B
`define RMUL    3'b011  // A * B, Q1.7 fixed point

`endif
