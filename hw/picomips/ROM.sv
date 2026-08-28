// picoMIPS program memory.
//
// The image to load is a parameter rather than a hardcoded name, so a testbench
// can point this at whichever program it wants to run and does not have to be
// started from the directory that happens to contain the hex file.
`timescale 1ns / 1ps

module ROM #(
    parameter int Psize = 5,   // address width
    parameter int Isize = 14,  // index of the top instruction bit, so Isize+1 bits wide
    parameter     INIT_FILE = "affine2.hex"
) (
    input  wire  [Psize-1:0] address,
    output logic [Isize:0]   I
);
  localparam int WORDS = 1 << Psize;

  // The full address space is provided and zero-filled. The original declared
  // only the thirteen words the affine program needs, so fetching anything past
  // the end of the program returned X, which reached the decoder and tripped its
  // unknown-opcode error.
  logic [Isize:0] memory[0:WORDS-1];

  initial begin
    for (int i = 0; i < WORDS; i++) memory[i] = '0;
    if (INIT_FILE != "") $readmemh(INIT_FILE, memory);
  end

  always_comb I = memory[address];

endmodule
