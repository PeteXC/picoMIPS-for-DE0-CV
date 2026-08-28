// picoMIPS opcodes: the top three bits of every instruction.
//
// Only six of the eight encodings are used. The original design also had WAIT0
// and WAIT1 instructions for handshaking with the switches; those were replaced
// by the LDP instruction and the port state machine (port.sv), which does the
// handshake in hardware instead of spinning in the program.
`ifndef PICOMIPS_OPCODES_SV
`define PICOMIPS_OPCODES_SV

`define LDI     3'b000  // load immediate
`define LDP     3'b001  // load from the switch port, stalling until it is ready
`define ADD     3'b010  // register + register
`define ADDI    3'b011  // register + immediate
`define MUL     3'b100  // register * register
`define MULI    3'b101  // register * immediate

`endif
