// fib.s -- recursion, the stack ABI, and a hex printer.
//
// Computes fib(0..13) the naive recursive way, which is a poor algorithm and an
// excellent test: it nests calls fourteen deep and makes about a thousand of
// them, so a mistake anywhere in the prologue, epilogue or argument area shows
// up immediately.
//
//   prism asm examples/asm/fib.s -o build/fib
//   prism run build/fib.hex
//
// PRISM-16 passes arguments on the stack (§9 of the ISA document): the caller
// pushes them, the callee reads them at positive offsets from its frame pointer,
// and the caller pops them afterwards.

        .equ    UART,  0xFF04
        .equ    HEX,   0xFF0A
        .equ    COUNT, 14
        .equ    LAST,  (COUNT - 1) * 2  // byte offset of the last result

        .text
        .globl  _start
_start:
        la      a0, banner
        call    print_str

        // s0 counts the terms. Every function here saves and restores s0, so it
        // survives the calls. The destination pointer is recomputed from s0
        // rather than kept in a register: `blt` below uses t1 as its scratch
        // register (§5 of the ISA document), so nothing live can sit there.
        li      s0, 0

main_loop:
        li      t0, COUNT
        beq     s0, t0, main_done

        push    s0
        call    fib
        addi    sp, sp, 2       // discard the argument

        la      t0, results
        slli    a1, s0, 1       // results[s0], two bytes per entry
        add     t0, t0, a1
        sw      a0, 0(t0)       // record it for the equivalence check

        call    print_hex
        li      a0, ' '
        call    putchar

        addi    s0, s0, 1
        j       main_loop

main_done:
        li      a0, '\n'
        call    putchar

        // Leave fib(13) = 233 on the seven-segment display.
        la      t0, results
        lw      a0, LAST(t0)
        la      t0, HEX
        sw      a0, 0(t0)

        li      a0, 0
        halt

// fib(n) -> a0, with n pushed by the caller.
//
// Frame layout, once s0 has been established:
//
//   4(s0)  n              (the caller's argument)
//   2(s0)  saved ra
//   0(s0)  saved s0
fib:
        addi    sp, sp, -4
        sw      ra, 2(sp)
        sw      s0, 0(sp)
        mv      s0, sp

        lw      a0, 4(s0)       // n
        li      t0, 2
        blt     a0, t0, fib_base

        addi    a0, a0, -1
        push    a0
        call    fib
        addi    sp, sp, 2
        push    a0              // keep fib(n-1) across the second call

        lw      a0, 4(s0)
        addi    a0, a0, -2
        push    a0
        call    fib
        addi    sp, sp, 2

        pop     t0
        add     a0, a0, t0

fib_base:                       // fib(0) = 0 and fib(1) = 1 are both just n
        mv      sp, s0
        lw      ra, 2(sp)
        lw      s0, 0(sp)
        addi    sp, sp, 4
        ret

// print_hex(a0) -- write a0 as four hex digits, most significant first.
// Clobbers a0, a1, t0.
print_hex:
        addi    sp, sp, -4
        sw      ra, 2(sp)
        sw      s0, 0(sp)
        mv      s0, a0

        li      a1, 12          // shift for the top nibble
print_hex_loop:
        srl     a0, s0, a1
        andi    a0, a0, 15
        la      t0, hexdigits
        add     t0, t0, a0
        lbu     a0, 0(t0)
        call    putchar
        addi    a1, a1, -4
        bge     a1, zero, print_hex_loop

        lw      ra, 2(sp)
        lw      s0, 0(sp)
        addi    sp, sp, 4
        ret

// putchar(a0) -- write the low byte of a0 to the UART. Clobbers t0.
putchar:
        la      t0, UART
        sw      a0, 0(t0)
        ret

// print_str(a0: *char) -- write a NUL-terminated string. Clobbers a0, t0, t1.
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
        .asciz  "fib(0..13), recursively:\n"
hexdigits:
        .ascii  "0123456789abcdef"

        .data
        .globl  results
results:
        .space  COUNT * 2
