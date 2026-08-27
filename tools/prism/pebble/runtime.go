package pebble

// The runtime is written in PRISM-16 assembly and emitted only when a program
// references it. Two calling conventions appear here:
//
//   - __putchar, __print_int and __print_str are ordinary Pebble functions and
//     take their argument on the stack, at 0(sp) for a leaf routine.
//   - __divmod and __mul are compiler-internal helpers with a register ABI
//     (operands in a0/a1, result in a0), because the code generator calls them
//     from the middle of an expression.
//
// All of them may clobber a0, a1, t0 and t1, and must preserve sp, s0 and ra.

// runtime emits the helper routines the generated code needs.
func (g *gen) runtime() {
	if g.needPrintInt {
		g.needPutchar = true
		g.needDivmodU = true
	}
	if g.needDivmod {
		g.needDivmodU = true
	}

	if g.needPutchar {
		g.raw("%s", rtPutchar)
	}
	if g.needPrintStr {
		g.raw("%s", rtPrintStr)
	}
	if g.needPrintInt {
		g.raw("%s", rtPrintInt)
	}
	if g.needDivmod {
		g.raw("%s", rtDivmod)
	}
	if g.needDivmodU {
		g.raw("%s", rtDivmodU)
	}
	if g.needMul {
		g.raw("%s", rtMul)
	}
}

const rtPutchar = `# void __putchar(int c) - write one character to the UART
__putchar:
	lw   t0, 0(sp)
	la   t1, 0xFF04
	sw   t0, 0(t1)
	ret
`

const rtPrintStr = `# void __print_str(*char s) - write a NUL-terminated string
__print_str:
	lw   t0, 0(sp)
	la   t1, 0xFF04
.Lps_loop:
	lb   a0, 0(t0)
	beq  a0, zero, .Lps_end
	sw   a0, 0(t1)
	addi t0, t0, 1
	j    .Lps_loop
.Lps_end:
	ret
`

// __print_int keeps its state in the frame because __divmod clobbers every
// caller-saved register.
const rtPrintInt = `# void __print_int(int n) - write a signed decimal number
#   frame: n at -2(s0), digit pointer at -4(s0), cursor at -6(s0),
#          digit buffer from -8(s0) downwards
__print_int:
	addi sp, sp, -4
	sw   ra, 2(sp)
	sw   s0, 0(sp)
	mv   s0, sp
	addi sp, sp, -20
	lw   t0, 4(s0)
	sw   t0, -2(s0)
	bne  t0, zero, .Lpi_sign
	li   a0, '0'
	push a0
	call __putchar
	addi sp, sp, 2
	j    .Lpi_done
.Lpi_sign:
	slt  t1, t0, zero
	beq  t1, zero, .Lpi_abs
	li   a0, '-'
	push a0
	call __putchar
	addi sp, sp, 2
	lw   t0, -2(s0)
	sub  t0, zero, t0
	sw   t0, -2(s0)
.Lpi_abs:
	addi t1, s0, -8
	sw   t1, -4(s0)
.Lpi_loop:
	lw   a0, -2(s0)
	li   a1, 10
	call __divmodu
	sw   a0, -2(s0)
	lw   t1, -4(s0)
	li   t0, 48
	add  a1, a1, t0
	sb   a1, 0(t1)
	addi t1, t1, -1
	sw   t1, -4(s0)
	lw   t0, -2(s0)
	bne  t0, zero, .Lpi_loop
	lw   t0, -4(s0)
	addi t0, t0, 1
.Lpi_out:
	addi t1, s0, -8
	slt  t1, t1, t0
	bne  t1, zero, .Lpi_done
	lb   a0, 0(t0)
	sw   t0, -6(s0)
	push a0
	call __putchar
	addi sp, sp, 2
	lw   t0, -6(s0)
	addi t0, t0, 1
	j    .Lpi_out
.Lpi_done:
	mv   sp, s0
	lw   ra, 2(sp)
	lw   s0, 0(sp)
	addi sp, sp, 4
	ret
`

// __divmod applies the signs and defers the arithmetic to __divmodu. Splitting
// it this way is what makes -32768 printable: print_int negates the value
// itself and then divides in unsigned space, where the magnitude 32768 is
// representable.
const rtDivmod = `# int __divmod(int a0, int a1) -> quotient in a0, remainder in a1
#   Signed division. The remainder takes the sign of the numerator (C
#   semantics). Dividing by zero yields quotient -1 and remainder = numerator.
#   frame: rneg at 0(sp), qneg at 2(sp), saved ra at 4(sp)
__divmod:
	bne  a1, zero, .Ldm_go
	mv   a1, a0
	li   a0, -1
	ret
.Ldm_go:
	addi sp, sp, -6
	sw   ra, 4(sp)
	slt  t0, a0, zero
	sw   t0, 0(sp)
	beq  t0, zero, .Ldm_npos
	sub  a0, zero, a0
.Ldm_npos:
	slt  t1, a1, zero
	beq  t1, zero, .Ldm_dpos
	sub  a1, zero, a1
.Ldm_dpos:
	lw   t0, 0(sp)
	xor  t0, t0, t1
	sw   t0, 2(sp)
	call __divmodu
	lw   t0, 2(sp)
	beq  t0, zero, .Ldm_qpos
	sub  a0, zero, a0
.Ldm_qpos:
	lw   t0, 0(sp)
	beq  t0, zero, .Ldm_rpos
	sub  a1, zero, a1
.Ldm_rpos:
	lw   ra, 4(sp)
	addi sp, sp, 6
	ret
`

// __divmodu is restoring binary long division, 16 iterations. PRISM-16 has no
// divide instruction, and with eight registers the loop state lives in memory.
const rtDivmodU = `# int __divmodu(int a0, int a1) -> quotient in a0, remainder in a1
#   Unsigned division.
#   frame: q at 0(sp), rem at 2, i at 4, divisor at 6, dividend at 8
__divmodu:
	bne  a1, zero, .Ldu_go
	mv   a1, a0
	li   a0, -1
	ret
.Ldu_go:
	addi sp, sp, -10
	sw   zero, 0(sp)
	sw   zero, 2(sp)
	sw   zero, 4(sp)
	sw   a1, 6(sp)
	sw   a0, 8(sp)
.Ldu_loop:
	lw   t0, 4(sp)
	li   t1, 16
	beq  t0, t1, .Ldu_end
	addi t0, t0, 1
	sw   t0, 4(sp)
	lw   t0, 2(sp)
	slli t0, t0, 1
	lw   t1, 8(sp)
	srli a0, t1, 15
	or   t0, t0, a0
	slli t1, t1, 1
	sw   t1, 8(sp)
	lw   a1, 6(sp)
	sltu a0, t0, a1
	lw   t1, 0(sp)
	slli t1, t1, 1
	bne  a0, zero, .Ldu_skip
	sub  t0, t0, a1
	ori  t1, t1, 1
.Ldu_skip:
	sw   t0, 2(sp)
	sw   t1, 0(sp)
	j    .Ldu_loop
.Ldu_end:
	lw   a0, 0(sp)
	lw   a1, 2(sp)
	addi sp, sp, 10
	ret
`

// __mul replaces the M extension on cores synthesised without a multiplier.
const rtMul = `# int __mul(int a0, int a1) -> a0 * a1, shift and add
__mul:
	li   t0, 0
.Lmul_loop:
	beq  a1, zero, .Lmul_end
	andi t1, a1, 1
	beq  t1, zero, .Lmul_skip
	add  t0, t0, a0
.Lmul_skip:
	slli a0, a0, 1
	srli a1, a1, 1
	j    .Lmul_loop
.Lmul_end:
	mv   a0, t0
	ret
`
