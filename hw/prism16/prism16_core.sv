// PRISM-16 core: a multicycle implementation of the whole ISA.
//
// Two states per instruction (FETCH, EXEC), plus a third (LOAD) to collect data
// from a synchronous memory. Because the program counter advances during EXEC,
// the instruction after a load is already being fetched while the load data
// arrives, so LOAD returns straight to EXEC and a load costs two extra cycles
// rather than three.
//
//   FETCH : present pc to the instruction memory
//   EXEC  : decode, compute, branch, write back, start any data access
//   LOAD  : capture the load result and write it back
//   STOP  : halted or faulted; nothing is fetched until reset
//
// Everything the ISA defines is here: no delay slots, no visible pipeline, no
// interlocks. The memory interface is byte-addressed with byte enables.

`timescale 1ns / 1ps

`include "prism16_isa.svh"

module prism16_core #(
    parameter bit MUL_ENABLE = 1
) (
    input  wire        clk,
    input  wire        rst,

    // Instruction memory: combinational address, data valid the next cycle.
    output wire [15:0] imem_addr,
    input  wire [15:0] imem_rdata,

    // Data memory and I/O.
    output logic [15:0] dmem_addr,
    output logic [15:0] dmem_wdata,
    output logic [1:0]  dmem_be,
    output logic        dmem_we,
    output logic        dmem_re,
    input  wire [15:0]  dmem_rdata,

    // Status.
    output logic [15:0] pc_out,
    output logic        halted,
    output logic        faulted,
    output logic [15:0] fault_pc,
    output logic [15:0] exit_code,
    output logic        retire  // pulses for one cycle per retired instruction
);

  localparam logic [1:0] S_FETCH = 2'd0;
  localparam logic [1:0] S_EXEC  = 2'd1;
  localparam logic [1:0] S_LOAD  = 2'd2;
  localparam logic [1:0] S_STOP  = 2'd3;

  logic [1:0]  state;
  logic [15:0] pc;
  logic [2:0]  load_rd;
  logic        load_byte;
  logic        load_odd;

  assign imem_addr = pc;
  assign pc_out = pc;

  wire [15:0] instr = imem_rdata;

  // ---------------------------------------------------------------- decode
  wire [2:0]  d_rs1, d_rs2, d_rd;
  wire [15:0] d_imm;
  wire [3:0]  d_alu_op;
  wire d_use_imm, d_a_is_rd, d_reg_write, d_wb_from_pc, d_wb_from_mem;
  wire d_mem_read, d_mem_write, d_mem_byte;
  wire d_is_branch, d_branch_ne, d_is_jump, d_is_jalr, d_is_halt, d_illegal;

  prism16_decode #(.MUL_ENABLE(MUL_ENABLE)) dec (
      .instr(instr),
      .rs1(d_rs1),
      .rs2(d_rs2),
      .rd(d_rd),
      .imm(d_imm),
      .alu_op(d_alu_op),
      .use_imm(d_use_imm),
      .a_is_rd(d_a_is_rd),
      .reg_write(d_reg_write),
      .wb_from_pc(d_wb_from_pc),
      .wb_from_mem(d_wb_from_mem),
      .mem_read(d_mem_read),
      .mem_write(d_mem_write),
      .mem_byte(d_mem_byte),
      .is_branch(d_is_branch),
      .branch_ne(d_branch_ne),
      .is_jump(d_is_jump),
      .is_jalr(d_is_jalr),
      .is_halt(d_is_halt),
      .illegal(d_illegal)
  );

  // ---------------------------------------------------------------- datapath
  // lhi is the only instruction that reads its destination register, so read
  // port 1 selects between rs1 and rd.
  wire [2:0] ra1 = d_a_is_rd ? d_rd : d_rs1;

  wire [15:0] rf_rd1, rf_rd2;
  logic        rf_we;
  logic [2:0]  rf_wa;
  logic [15:0] rf_wd;

  prism16_regfile rf (
      .clk(clk),
      .rst(rst),
      .ra1(ra1),
      .ra2(d_rs2),
      .rd1(rf_rd1),
      .rd2(rf_rd2),
      .we(rf_we),
      .wa(rf_wa),
      .wd(rf_wd)
  );

  wire [15:0] alu_a = rf_rd1;
  wire [15:0] alu_b = d_use_imm ? d_imm : rf_rd2;
  wire [15:0] alu_result;

  prism16_alu #(.MUL_ENABLE(MUL_ENABLE)) alu (
      .a(alu_a),
      .b(alu_b),
      .op(d_alu_op),
      .result(alu_result)
  );

  wire        equal = (rf_rd1 == rf_rd2);
  wire        branch_taken = d_is_branch && (d_branch_ne ? !equal : equal);
  wire [15:0] pc_next_seq = pc + 16'd2;
  wire [15:0] pc_target = pc + d_imm;

  wire [15:0] pc_next = branch_taken ? pc_target
                      : d_is_jump    ? pc_target
                      : d_is_jalr    ? {rf_rd1[15:1], 1'b0}
                      :                pc_next_seq;

  // A word access to an odd address is a fault, as is a reserved encoding.
  wire misaligned = (d_mem_read || d_mem_write) && !d_mem_byte && alu_result[0];
  wire trap = d_illegal || misaligned;

  // Byte writes duplicate the data so that either half of the word can take it.
  wire [15:0] store_data = d_mem_byte ? {rf_rd2[7:0], rf_rd2[7:0]} : rf_rd2;
  wire [1:0]  store_be = !d_mem_byte ? 2'b11 : (alu_result[0] ? 2'b10 : 2'b01);

  // Load result: select and sign-extend the addressed byte for lb.
  wire [7:0]  load_byte_data = load_odd ? dmem_rdata[15:8] : dmem_rdata[7:0];
  wire [15:0] load_result = load_byte ? {{8{load_byte_data[7]}}, load_byte_data}
                                      : dmem_rdata;

  // ---------------------------------------------------------------- control
  always_comb begin
    dmem_addr  = alu_result;
    dmem_wdata = store_data;
    dmem_be    = store_be;
    dmem_we    = (state == S_EXEC) && d_mem_write && !trap;
    dmem_re    = (state == S_EXEC) && d_mem_read && !trap;

    rf_we = 1'b0;
    rf_wa = d_rd;
    rf_wd = d_wb_from_pc ? pc_next_seq : alu_result;

    if (state == S_EXEC) begin
      rf_we = d_reg_write && !d_wb_from_mem && !trap;
    end else if (state == S_LOAD) begin
      rf_we = 1'b1;
      rf_wa = load_rd;
      rf_wd = load_result;
    end

    retire = (state == S_EXEC) && !trap && !d_is_halt;
  end

  always_ff @(posedge clk) begin
    if (rst) begin
      state     <= S_FETCH;
      pc        <= `P16_RESET_PC;
      halted    <= 1'b0;
      faulted   <= 1'b0;
      fault_pc  <= 16'h0000;
      exit_code <= 16'h0000;
      load_rd   <= 3'd0;
      load_byte <= 1'b0;
      load_odd  <= 1'b0;
    end else begin
      case (state)
        S_FETCH: state <= S_EXEC;

        S_EXEC: begin
          if (trap) begin
            faulted  <= 1'b1;
            fault_pc <= pc;
            state    <= S_STOP;
          end else if (d_is_halt) begin
            halted    <= 1'b1;
            // The decoder points read port 2 at a0 for halt/ecall/ebreak.
            exit_code <= rf_rd2;
            // pc still advances past the halt, so a halted machine reports the
            // same pc as the reference emulator.
            pc        <= pc_next_seq;
            state     <= S_STOP;
          end else begin
            pc <= pc_next;
            if (d_mem_read) begin
              load_rd   <= d_rd;
              load_byte <= d_mem_byte;
              load_odd  <= alu_result[0];
              state     <= S_LOAD;
            end else begin
              state <= S_FETCH;
            end
          end
        end

        // The next instruction was fetched while the load was in flight, so
        // execution resumes directly instead of paying for another fetch.
        S_LOAD: state <= S_EXEC;

        default: state <= S_STOP;
      endcase
    end
  end

endmodule
