// hello.s -- the smallest interesting PRISM-16 program.
//
//   prism asm examples/asm/hello.s -o build/hello
//   prism run build/hello.hex
//
// Strings live in .rodata, which the reference SoC places in the instruction
// memory. Loads can read that region, so nothing has to be copied to RAM.

        .equ    UART, 0xFF04

        .text
        .globl  _start
_start:
        la      a0, message
        call    print_str

        li      a0, 0
        halt

// print_str(a0: *char) -- write a NUL-terminated string to the UART.
// Clobbers t0 and t1; a0 is left pointing at the terminator.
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
message:
        .asciz  "hello from PRISM-16\n"
