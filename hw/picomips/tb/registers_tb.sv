// Self-checking tests for the picoMIPS register file.
`timescale 1ns / 1ps

module registers_tb;

  localparam int n = 8;

  logic clk = 0, w = 0;
  logic [n-1:0] Wdata = 0;
  logic [3:0] srcAddr1 = 0, srcAddr2 = 0;
  logic [1:0] dstAddr = 0;
  wire [n-1:0] srcData1, srcData2, dstData, outX2, outY2;

  int errors = 0;

  registers #(.n(n)) GPR0 (
      .clk(clk), .w(w), .Wdata(Wdata),
      .srcAddr1(srcAddr1), .srcAddr2(srcAddr2), .dstAddr(dstAddr),
      .srcData1(srcData1), .srcData2(srcData2), .dstData(dstData),
      .outX2(outX2), .outY2(outY2)
  );

  always #5 clk = ~clk;

  task automatic check(input [n-1:0] got, input [n-1:0] want, input string what);
    begin
      if (got !== want) begin
        $display("FAIL %s: got %02h, want %02h", what, got, want);
        errors++;
      end
    end
  endtask

  task automatic write(input [1:0] addr, input [n-1:0] data);
    begin
      @(negedge clk);
      w = 1;
      dstAddr = addr;
      Wdata = data;
      @(posedge clk);
      #1 w = 0;
    end
  endtask

  task automatic read1(input [3:0] addr, input [n-1:0] want, input string what);
    begin
      srcAddr1 = addr;
      #1;
      check(srcData1, want, what);
    end
  endtask

  initial begin
    // The file starts defined, so a program that reads before writing gets zero
    // rather than X.
    #1;
    for (int i = 0; i < 4; i++) read1(i[3:0], 8'h00, "starts at zero");

    write(2'd0, 8'h11);
    write(2'd1, 8'h22);
    write(2'd2, 8'h33);
    write(2'd3, 8'h44);

    read1(4'd0, 8'h11, "read back register 0");
    read1(4'd1, 8'h22, "read back register 1");
    read1(4'd2, 8'h33, "read back register 2");
    read1(4'd3, 8'h44, "read back register 3");

    // Only the low two bits of a source address are decoded, so the upper bits
    // must be ignored rather than selecting something else.
    read1(4'b1100, 8'h11, "high source address bits are ignored");
    read1(4'b0110, 8'h33, "high source address bits are ignored");

    // Both read ports and the destination port are independent.
    srcAddr1 = 4'd1;
    srcAddr2 = 4'd3;
    dstAddr  = 2'd2;
    #1;
    check(srcData1, 8'h22, "port 1 reads register 1");
    check(srcData2, 8'h44, "port 2 reads register 3");
    check(dstData,  8'h33, "destination port reads register 2");

    // The affine program's result taps.
    check(outX2, 8'h33, "outX2 taps register 2");
    check(outY2, 8'h44, "outY2 taps register 3");

    // A write is visible after the clock edge, not before it.
    @(negedge clk);
    w = 1;
    dstAddr = 2'd0;
    Wdata = 8'h99;
    srcAddr1 = 4'd0;
    #1;
    check(srcData1, 8'h11, "write is not visible before the edge");
    @(posedge clk);
    #1 w = 0;
    check(srcData1, 8'h99, "write lands on the edge");

    // With w low nothing changes, whatever the address and data inputs do.
    @(negedge clk);
    dstAddr = 2'd1;
    Wdata = 8'hEE;
    @(posedge clk);
    #1;
    read1(4'd1, 8'h22, "no write while w is low");

    if (errors == 0) $display("registers_tb: PASS");
    else begin
      $display("registers_tb: FAIL (%0d errors)", errors);
      $fatal(1);
    end
    $finish;
  end

endmodule
