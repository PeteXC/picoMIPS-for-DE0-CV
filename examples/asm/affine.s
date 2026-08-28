// affine.s -- the workload the original picoMIPS in this repository was built
// for, written for PRISM-16.
//
//   x' = a11*x + a12*y + bx
//   y' = a21*x + a22*y + by
//
// The matrix coefficients are Q1.15 fixed point: 0x8000 is -1.0 and 0x7FFF is
// just under +1.0, so 0x6000 is 0.75 and 0xC000 is -0.5. The coordinates are
// plain integers.
//
// The picoMIPS needed a hand-built multiplier and a dedicated MUL opcode to do
// this. Here it is `mul` and `mulh`, which between them give the full 32-bit
// product; see `fixmul` below for why both are needed.
//
//   prism asm examples/asm/affine.s -o build/affine
//   prism run build/affine.hex
//
// The transformed points are left in `results`, so the emulator and the RTL can
// be compared on data memory alone, without relying on any output.

        .equ    A11,  0x6000    //  0.75
        .equ    A12,  0x4000    //  0.50
        .equ    A21,  0xC000    // -0.50
        .equ    A22,  0x6000    //  0.75
        .equ    BX,   10
        .equ    BY,   -20

        .equ    UART, 0xFF04
        .equ    HEX,  0xFF0A

        .text
        .globl  _start
_start:
        la      a0, banner
        call    print_str

        // s0 is callee-saved, so it survives the calls to fixmul. t1 is not,
        // but fixmul is a leaf of our own that documents what it clobbers, so
        // the destination pointer can live there too. With eight registers this
        // sort of bookkeeping is the whole game.
        la      s0, points
        la      t1, results

affine_loop:
        la      t0, points_end
        beq     s0, t0, affine_done

        // x' = A11*x + A12*y + BX
        lw      a0, 0(s0)
        li      a1, A11
        call    fixmul
        push    a0
        lw      a0, 2(s0)
        li      a1, A12
        call    fixmul
        pop     t0
        add     a0, a0, t0
        addi    a0, a0, BX
        sw      a0, 0(t1)

        // y' = A21*x + A22*y + BY
        lw      a0, 0(s0)
        li      a1, A21
        call    fixmul
        push    a0
        lw      a0, 2(s0)
        li      a1, A22
        call    fixmul
        pop     t0
        add     a0, a0, t0
        addi    a0, a0, BY
        sw      a0, 2(t1)

        addi    s0, s0, 4
        addi    t1, t1, 4
        j       affine_loop

affine_done:
        // Leave the last y' on the seven-segment display so the FPGA build has
        // something visible to report.
        la      t0, HEX
        sw      a0, 0(t0)

        li      a0, 0
        halt

// fixmul(a0: int, a1: Q1.15) -> a0
//
// Returns (a0 * a1) >> 15, the integer scaled by the fixed-point coefficient.
//
// The product is 32 bits wide and the useful window straddles the halves: bit 15
// of the result is bit 30 of the product. `mulh` supplies bits 31..16 and `mul`
// bits 15..0, so shifting the high half up by one and dropping in bit 15 of the
// low half reconstructs it exactly. Using `mulh` alone would throw away the
// bottom bit and quietly round every result to an even number.
//
// Clobbers a0, a1 and t0. Leaves t1 and s0 alone.
fixmul:
        mul     t0, a0, a1      // low half of the product
        mulh    a0, a0, a1      // high half
        slli    a0, a0, 1
        srli    t0, t0, 15
        or      a0, a0, t0
        ret

// print_str(a0: *char) -- write a NUL-terminated string to the UART.
// Clobbers a0, t0 and t1.
print_str:
        la      t1, UART
print_str_loop:
        lbu     t0, 0(a0)
        beqz    t0, print_str_done
        sw      t0, 0(t1)
        addi    a0, a0, 1
        j       print_str_loop
print_str_done:
        ret

        .rodata
banner:
        .asciz  "affine transform of 6 points\n"

        // Six (x, y) pairs.
points:
        .word   100,   0
        .word     0, 100
        .word   100, 100
        .word  -100,  50
        .word    64, -32
        .word     1,   1
points_end:

        .data
        .globl  results
results:
        .space  6 * 4
