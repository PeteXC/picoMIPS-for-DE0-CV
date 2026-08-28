package emu

import (
	"fmt"
	"strings"
	"testing"

	"github.com/PeteXC/picoMIPS-for-DE0-CV/tools/prism/asm"
	"github.com/PeteXC/picoMIPS-for-DE0-CV/tools/prism/isa"
)

// run assembles and executes a program, returning the machine and its console
// output.
func run(t *testing.T, src string) (*Machine, string) {
	t.Helper()
	img, err := asm.Assemble(src, asm.Options{Filename: "test.s"})
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	m := New()
	var out strings.Builder
	m.Stdout = &out
	m.MaxSteps = 200_000
	m.LoadImage(img)
	if err := m.Run(); err != nil {
		t.Fatalf("run: %v\n%s", err, src)
	}
	return m, out.String()
}

func TestArithmetic(t *testing.T) {
	m, _ := run(t, `
		li   a0, 20
		li   a1, 22
		add  a0, a0, a1
		li   t0, 2
		sub  a1, a0, t0
		halt
	`)
	if m.Regs[isa.RegA0] != 42 {
		t.Errorf("a0 = %d, want 42", m.Regs[isa.RegA0])
	}
	if m.Regs[isa.RegA1] != 40 {
		t.Errorf("a1 = %d, want 40", m.Regs[isa.RegA1])
	}
}

func TestZeroRegisterIsHardwired(t *testing.T) {
	m, _ := run(t, `
		li   zero, 99
		addi zero, zero, 1
		halt
	`)
	if m.Regs[isa.RegZero] != 0 {
		t.Errorf("x0 = %d, want 0", m.Regs[isa.RegZero])
	}
}

func TestSignedAndUnsignedCompare(t *testing.T) {
	m, _ := run(t, `
		li   a0, -1
		li   a1, 1
		slt  t0, a0, a1     # signed: -1 < 1
		sltu t1, a0, a1     # unsigned: 0xFFFF < 1 is false
		halt
	`)
	if m.Regs[isa.RegT0] != 1 || m.Regs[isa.RegT1] != 0 {
		t.Errorf("slt = %d, sltu = %d; want 1, 0", m.Regs[isa.RegT0], m.Regs[isa.RegT1])
	}
}

func TestShifts(t *testing.T) {
	m, _ := run(t, `
		li   a0, -16
		srai a0, a0, 2      # arithmetic: -4
		li   a1, -16
		srli a1, a1, 2      # logical: 0x3FFC
		li   t0, 1
		slli t0, t0, 15
		halt
	`)
	if int16(m.Regs[isa.RegA0]) != -4 {
		t.Errorf("srai gave %d, want -4", int16(m.Regs[isa.RegA0]))
	}
	if m.Regs[isa.RegA1] != 0x3FFC {
		t.Errorf("srli gave 0x%04X, want 0x3FFC", m.Regs[isa.RegA1])
	}
	if m.Regs[isa.RegT0] != 0x8000 {
		t.Errorf("slli gave 0x%04X, want 0x8000", m.Regs[isa.RegT0])
	}
}

func TestLiLhiReachesEveryConstant(t *testing.T) {
	for _, want := range []uint16{0x0000, 0x0001, 0x00FF, 0x0100, 0x7FFF, 0x8000, 0xABCD, 0xFFFF} {
		src := fmt.Sprintf("li a0, %d\nhalt\n", int(want))
		m, _ := run(t, src)
		if m.Regs[isa.RegA0] != want {
			t.Errorf("li a0, 0x%04X produced 0x%04X", want, m.Regs[isa.RegA0])
		}
	}
}

func TestMemory(t *testing.T) {
	m, _ := run(t, `
		la   t0, buf
		li   a0, 0x1234
		sw   a0, 0(t0)
		lw   a1, 0(t0)
		li   a0, -3
		sb   a0, 4(t0)
		lb   t1, 4(t0)      # sign-extends to -3
		lbu  s0, 4(t0)      # zero-extends to 0x00FD
		halt
		.data
	buf:
		.space 8
	`)
	if m.Regs[isa.RegA1] != 0x1234 {
		t.Errorf("lw gave 0x%04X", m.Regs[isa.RegA1])
	}
	if int16(m.Regs[isa.RegT1]) != -3 {
		t.Errorf("lb gave %d, want -3", int16(m.Regs[isa.RegT1]))
	}
	if m.Regs[isa.RegS0] != 0x00FD {
		t.Errorf("lbu gave 0x%04X, want 0x00FD", m.Regs[isa.RegS0])
	}
}

func TestMisalignedAccessFaults(t *testing.T) {
	img, err := asm.Assemble("li t0, 1\nlw a0, 0(t0)\nhalt\n", asm.Options{})
	if err != nil {
		t.Fatal(err)
	}
	m := New()
	m.LoadImage(img)
	err = m.Run()
	if err == nil || !strings.Contains(err.Error(), "misaligned") {
		t.Fatalf("expected a misaligned fault, got %v", err)
	}
	if !m.Halted {
		t.Error("machine should halt on a fault")
	}
}

func TestIllegalInstructionFaults(t *testing.T) {
	m := New()
	m.LoadWords(0, []uint16{0x1006}) // reserved ALX fn
	if err := m.Run(); err == nil || !strings.Contains(err.Error(), "illegal") {
		t.Fatalf("expected an illegal-instruction fault, got %v", err)
	}
}

func TestMulExtensionCanBeAbsent(t *testing.T) {
	img, err := asm.Assemble("li a0, 3\nli a1, 4\nmul a0, a0, a1\nhalt\n", asm.Options{})
	if err != nil {
		t.Fatal(err)
	}
	m := New()
	m.LoadImage(img)
	if err := m.Run(); err != nil {
		t.Fatalf("with M extension: %v", err)
	}
	if m.Regs[isa.RegA0] != 12 {
		t.Errorf("mul gave %d, want 12", m.Regs[isa.RegA0])
	}

	m2 := New()
	m2.MulEnabled = false
	m2.LoadImage(img)
	if err := m2.Run(); err == nil || !strings.Contains(err.Error(), "M extension") {
		t.Fatalf("without M extension, expected a fault, got %v", err)
	}
}

func TestFixedPointMulh(t *testing.T) {
	// The legacy picoMIPS multiplied Q1.7 fixed-point values and kept the high
	// half. mulh does that in one instruction: 0.75 * 0.5 = 0.375.
	m, _ := run(t, `
		li   a0, 0x6000     # 0.75 in Q1.15
		li   a1, 0x4000     # 0.50 in Q1.15
		mulh t0, a0, a1
		slli t0, t0, 1      # Q1.15 * Q1.15 = Q2.14, renormalise
		halt
	`)
	if got := m.Regs[isa.RegT0]; got != 0x3000 {
		t.Errorf("0.75 * 0.5 gave 0x%04X, want 0x3000 (0.375)", got)
	}
}

func TestCallReturnAndRecursion(t *testing.T) {
	// Recursive factorial, exercising the stack ABI end to end.
	m, _ := run(t, `
		li   sp, 0x0100
		lhi  sp, 0xC0
		li   a0, 6
		push a0
		jal  fact
		addi sp, sp, 2
		halt

	# int fact(int n): n on the stack, result in a0
	fact:
		addi sp, sp, -4
		sw   ra, 2(sp)
		sw   s0, 0(sp)
		mv   s0, sp
		lw   t0, 4(s0)          # n
		li   a0, 1
		beqz t0, .ret
		addi t1, t0, -1
		push t0
		push t1
		jal  fact
		addi sp, sp, 2
		pop  t0
		mul  a0, a0, t0
	.ret:
		mv   sp, s0
		lw   ra, 2(sp)
		lw   s0, 0(sp)
		addi sp, sp, 4
		ret
	`)
	if m.Regs[isa.RegA0] != 720 {
		t.Errorf("fact(6) = %d, want 720", m.Regs[isa.RegA0])
	}
}

func TestUartOutput(t *testing.T) {
	_, out := run(t, `
		la   t0, 0xFF04
		li   a0, 'h'
		sw   a0, 0(t0)
		li   a0, 'i'
		sw   a0, 0(t0)
		li   a0, 10
		sw   a0, 0(t0)
		halt
	`)
	if out != "hi\n" {
		t.Errorf("UART produced %q, want %q", out, "hi\n")
	}
}

func TestEcallPutcharAndExit(t *testing.T) {
	m, out := run(t, `
		li a0, 1
		li a1, 'A'
		ecall
		li a0, 0
		li a1, 7
		ecall
		halt
	`)
	if out != "A" {
		t.Errorf("ecall putchar produced %q", out)
	}
	if m.Exit != 7 {
		t.Errorf("exit status = %d, want 7", m.Exit)
	}
}

func TestLedAndSwitchMmio(t *testing.T) {
	img, err := asm.Assemble(`
		la   t0, 0xFF00
		la   t1, 0xFF02
		lw   a0, 0(t1)      # read switches
		sw   a0, 0(t0)      # mirror to the LEDs
		halt
	`, asm.Options{})
	if err != nil {
		t.Fatal(err)
	}
	m := New()
	m.Switches = 0x2A
	m.LoadImage(img)
	if err := m.Run(); err != nil {
		t.Fatal(err)
	}
	if m.LED != 0x2A {
		t.Errorf("LED = 0x%04X, want 0x002A", m.LED)
	}
}

// The cycle counter is the one device register whose value is a property of the
// implementation's timing, so the emulator has to model the reference core rather
// than report its instruction count. The numbers here are what
// hw/prism16/prism16_soc.sv produces for the same programs, checked by
// examples/pebble/bench.peb under `make cosim`.
func TestCycleCounterModelsTheReferenceCore(t *testing.T) {
	// la is two instructions, so the lw is instruction 2 and executes with the
	// counter reading 2*2+1.
	m, _ := run(t, `
		la   t1, 0xFF06
		lw   a0, 0(t1)
		halt
	`)
	if got := m.Regs[isa.RegA0]; got != 5 {
		t.Errorf("CYCLE_LO read as %d, want 5", got)
	}

	// Two reads five instructions apart differ by exactly ten cycles, which is
	// the invariant a program timing itself depends on. The load in between does
	// not cost extra: its third cycle is the next instruction's fetch.
	m, _ = run(t, `
		la   t1, 0xFF06
		lw   a0, 0(t1)
		nop
		nop
		nop
		nop
		lw   a1, 0(t1)
		sub  a0, a1, a0
		halt
	`)
	if got := m.Regs[isa.RegA0]; got != 10 {
		t.Errorf("five instructions took %d cycles, want 10", got)
	}

	// The high half comes from the same counter, so it only becomes non-zero
	// after 65536 cycles.
	if c := (&Machine{Steps: 40_000}).Cycles(); c>>16 != 1 {
		t.Errorf("cycles at 40000 instructions = %d, want the high half set", c)
	}
}

func TestStepLimitStopsRunaway(t *testing.T) {
	img, err := asm.Assemble("loop:\n\tj loop\n", asm.Options{})
	if err != nil {
		t.Fatal(err)
	}
	m := New()
	m.MaxSteps = 1000
	m.LoadImage(img)
	if err := m.Run(); err == nil || !strings.Contains(err.Error(), "step limit") {
		t.Fatalf("expected the step limit to trip, got %v", err)
	}
}

func TestDumpStateFormat(t *testing.T) {
	m, _ := run(t, "li a0, 1\nhalt\n")
	var b strings.Builder
	if err := m.DumpState(&b, 2); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(b.String()), "\n")
	want := []string{"pc 0004", "halted 1", "fault 0", "exit 0001", "x0 0000"}
	for i, w := range want {
		if lines[i] != w {
			t.Errorf("dump line %d = %q, want %q", i, lines[i], w)
		}
	}
	if !strings.Contains(b.String(), "m8000 ") {
		t.Errorf("dump should include data memory:\n%s", b.String())
	}
}

func TestTraceOutput(t *testing.T) {
	img, err := asm.Assemble("li a0, 1\nhalt\n", asm.Options{})
	if err != nil {
		t.Fatal(err)
	}
	m := New()
	var tr strings.Builder
	m.Trace = &tr
	m.LoadImage(img)
	if err := m.Run(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tr.String(), "li a0, 1") || !strings.Contains(tr.String(), "a0=0001") {
		t.Errorf("trace missing detail:\n%s", tr.String())
	}
}
