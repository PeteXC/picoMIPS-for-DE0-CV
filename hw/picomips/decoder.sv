// picoMIPS instruction decoder: combinational, three opcode bits in, control
// signals out.
`timescale 1ns / 1ps

`include "alucodes.sv"
`include "opcodes.sv"

module decoder (
    input  wire loadSwitch,
    input  wire portDone,
    input  wire [2:0] opcode,

    output logic PCincr,          // program counter advances
    output logic [2:0] ALUfunc,
    output logic imm,             // operand B is the instruction's immediate
    output logic switchControl,   // operand B is the switch input
    output logic portStart,       // begin a switch handshake
    output logic w                // write the ALU result to the destination
);

  always_comb begin
    // Defaults: advance, compute nothing, write nothing.
    PCincr        = 1'b1;
    ALUfunc       = `RA;
    imm           = 1'b0;
    w             = 1'b0;
    switchControl = 1'b0;
    portStart     = 1'b0;

    case (opcode)
      `LDI: begin
        ALUfunc = `RB;
        imm     = 1'b1;
        w       = 1'b1;
      end

      // LDP holds the program counter until the port reports a completed
      // handshake, so the program waits for the switches without a spin loop.
      `LDP: begin
        ALUfunc = `RB;
        if (!portDone) begin
          portStart     = 1'b1;
          PCincr        = 1'b0;
          switchControl = 1'b1;
          imm           = 1'b1;
        end
      end

      `ADD: begin
        ALUfunc = `RADD;
        w       = 1'b1;
      end

      `ADDI: begin
        ALUfunc = `RADD;
        imm     = 1'b1;
        w       = 1'b1;
      end

      `MUL: begin
        ALUfunc = `RMUL;
        w       = 1'b1;
      end

      `MULI: begin
        ALUfunc = `RMUL;
        imm     = 1'b1;
        w       = 1'b1;
      end

      // The two unused encodings decode as a no-op, which is what the defaults
      // above already are. The original raised $error here instead, which sounds
      // stricter but fired continuously: always_comb re-evaluates on every input
      // change, and an undefined opcode -- which is what the program memory
      // returned before it was zero-filled -- matches no case at all.
      default: ;
    endcase
  end

  // A simulation-only diagnostic for the unused encodings. It fires when the
  // opcode changes rather than on every evaluation of the decode block, and it
  // stays quiet while the opcode is undefined.
`ifndef SYNTHESIS
  always @(opcode) begin
    if (!$isunknown(opcode) && opcode > `MULI) begin
      $display("decoder: unimplemented opcode %03b at time %0t", opcode, $time);
    end
  end
`endif

  // loadSwitch is not decoded: the port state machine watches it directly. It is
  // kept on the interface because the original two WAIT opcodes branched on it,
  // and a later revision that reinstates them will need it again.
  wire unused_loadSwitch = loadSwitch;

endmodule
