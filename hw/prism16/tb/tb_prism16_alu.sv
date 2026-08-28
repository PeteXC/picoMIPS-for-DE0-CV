// Directed self-checking tests for the PRISM-16 ALU.

`timescale 1ns / 1ps
`include "prism16_isa.svh"

module tb_prism16_alu;

  logic [15:0] a, b, result;
  logic [3:0]  op;
  int errors = 0;

  prism16_alu #(.MUL_ENABLE(1)) dut (.a(a), .b(b), .op(op), .result(result));

  task automatic check(input [3:0] o, input [15:0] x, input [15:0] y,
                       input [15:0] want, input string name);
    begin
      a = x;
      b = y;
      op = o;
      #1;
      if (result !== want) begin
        $display("FAIL %s: a=%04h b=%04h -> %04h, want %04h", name, x, y, result, want);
        errors++;
      end
      #1;
    end
  endtask

  initial begin
    check(`P16_ALU_ADD, 16'd20, 16'd22, 16'd42, "add");
    check(`P16_ALU_ADD, 16'hFFFF, 16'h0001, 16'h0000, "add wraps");
    check(`P16_ALU_SUB, 16'd22, 16'd20, 16'd2, "sub");
    check(`P16_ALU_SUB, 16'd0, 16'd1, 16'hFFFF, "sub borrows");
    check(`P16_ALU_AND, 16'hF0F0, 16'h00FF, 16'h00F0, "and");
    check(`P16_ALU_OR, 16'hF000, 16'h000F, 16'hF00F, "or");
    check(`P16_ALU_XOR, 16'hFFFF, 16'h0F0F, 16'hF0F0, "xor");
    check(`P16_ALU_NOR, 16'h0F0F, 16'h0000, 16'hF0F0, "nor");
    check(`P16_ALU_NOR, 16'h1234, 16'h0000, 16'hEDCB, "not via nor with zero");

    // Comparisons: signedness lives in the opcode, not the data.
    check(`P16_ALU_SLT, 16'hFFFF, 16'h0001, 16'h0001, "slt -1 < 1");
    check(`P16_ALU_SLT, 16'h0001, 16'hFFFF, 16'h0000, "slt 1 < -1 is false");
    check(`P16_ALU_SLT, 16'h8000, 16'h7FFF, 16'h0001, "slt most negative");
    check(`P16_ALU_SLTU, 16'hFFFF, 16'h0001, 16'h0000, "sltu 0xFFFF < 1 is false");
    check(`P16_ALU_SLTU, 16'h0001, 16'hFFFF, 16'h0001, "sltu 1 < 0xFFFF");
    check(`P16_ALU_SLT, 16'd5, 16'd5, 16'h0000, "slt equal");

    // Shifts use only the low four bits of the amount.
    check(`P16_ALU_SLL, 16'h0001, 16'd15, 16'h8000, "sll 15");
    check(`P16_ALU_SLL, 16'h0001, 16'h0010, 16'h0001, "sll amount is masked");
    check(`P16_ALU_SRL, 16'hFFF0, 16'd2, 16'h3FFC, "srl is logical");
    check(`P16_ALU_SRA, 16'hFFF0, 16'd2, 16'hFFFC, "sra is arithmetic");
    check(`P16_ALU_SRA, 16'h7FF0, 16'd4, 16'h07FF, "sra of a positive value");

    // Multiply (the optional M extension).
    check(`P16_ALU_MUL, 16'd3, 16'd4, 16'd12, "mul");
    check(`P16_ALU_MUL, 16'hFFFF, 16'd3, 16'hFFFD, "mul signed low half");
    check(`P16_ALU_MULH, 16'h6000, 16'h4000, 16'h1800, "mulh 0.75*0.5 in Q1.15");
    check(`P16_ALU_MULH, 16'hFFFF, 16'hFFFF, 16'h0000, "mulh -1*-1");
    check(`P16_ALU_MULHU, 16'hFFFF, 16'hFFFF, 16'hFFFE, "mulhu 65535*65535");

    // Constant construction.
    check(`P16_ALU_PASSB, 16'h1234, 16'hABCD, 16'hABCD, "li passes b");
    check(`P16_ALU_SETHI, 16'h1234, 16'h00AB, 16'hAB34, "lhi replaces the high byte");
    check(`P16_ALU_SETHI, 16'hFFFF, 16'h0000, 16'h00FF, "lhi can clear the high byte");

    if (errors == 0) $display("tb_prism16_alu: PASS");
    else begin
      $display("tb_prism16_alu: FAIL (%0d errors)", errors);
      $fatal(1);
    end
  end

endmodule
