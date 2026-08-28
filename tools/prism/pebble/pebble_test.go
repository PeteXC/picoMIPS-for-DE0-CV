package pebble

import (
	"strings"
	"testing"

	"github.com/PeteXC/picoMIPS-for-DE0-CV/tools/prism/asm"
	"github.com/PeteXC/picoMIPS-for-DE0-CV/tools/prism/emu"
)

// runProgram compiles, assembles and executes a Pebble program, returning the
// value main returned and everything the program printed.
func runProgram(t *testing.T, src string, opts ...func(*Options)) (int, string) {
	t.Helper()
	o := Options{Filename: "test.peb"}
	for _, f := range opts {
		f(&o)
	}
	text, err := Compile(src, o)
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}
	img, err := asm.Assemble(text, asm.Options{Filename: "test.peb.s"})
	if err != nil {
		t.Fatalf("generated assembly does not assemble: %v\n%s", err, numbered(text))
	}
	m := emu.New()
	var out strings.Builder
	m.Stdout = &out
	m.MaxSteps = 5_000_000
	m.LoadImage(img)
	if err := m.Run(); err != nil {
		t.Fatalf("run failed: %v\noutput so far: %q\n%s", err, out.String(), numbered(text))
	}
	return int(int16(m.Exit)), out.String()
}

func numbered(text string) string {
	var b strings.Builder
	for i, line := range strings.Split(text, "\n") {
		b.WriteString(itoaPad(i+1) + " " + line + "\n")
	}
	return b.String()
}

func itoaPad(n int) string {
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	for len(s) < 4 {
		s = " " + s
	}
	return s
}

func expectResult(t *testing.T, src string, want int) {
	t.Helper()
	got, out := runProgram(t, src)
	if got != want {
		t.Errorf("main returned %d, want %d (output %q)", got, want, out)
	}
}

func TestReturnConstant(t *testing.T) {
	expectResult(t, `fn main() -> int { return 42; }`, 42)
}

func TestArithmeticAndPrecedence(t *testing.T) {
	expectResult(t, `fn main() -> int { return 2 + 3 * 4 - 6 / 2; }`, 11)
	expectResult(t, `fn main() -> int { return (2 + 3) * 4; }`, 20)
	expectResult(t, `fn main() -> int { return 17 % 5; }`, 2)
	expectResult(t, `fn main() -> int { return -7 / 2; }`, -3)
	expectResult(t, `fn main() -> int { return -7 % 2; }`, -1)
	expectResult(t, `fn main() -> int { return 7 / -2; }`, -3)
	expectResult(t, `fn main() -> int { return 1 << 10; }`, 1024)
	expectResult(t, `fn main() -> int { return -1024 >> 4; }`, -64)
	expectResult(t, `fn main() -> int { return (0xF0 | 0x0F) & 0xFF; }`, 255)
	expectResult(t, `fn main() -> int { return 0xFF ^ 0x0F; }`, 240)
	expectResult(t, `fn main() -> int { return ~0; }`, -1)
	expectResult(t, `fn main() -> int { return !0 + !5; }`, 1)
}

func TestDivisionByZeroIsDefined(t *testing.T) {
	// The runtime defines x/0 as -1 rather than trapping, so a buggy program
	// still terminates.
	expectResult(t, `fn main() -> int { let z: int = 0; return 5 / z; }`, -1)
}

func TestComparisonsAndLogic(t *testing.T) {
	expectResult(t, `fn main() -> int { if (3 < 5) { return 1; } return 0; }`, 1)
	expectResult(t, `fn main() -> int { if (-3 < 5) { return 1; } return 0; }`, 1)
	expectResult(t, `fn main() -> int { if (5 <= 5 && 6 >= 6) { return 1; } return 0; }`, 1)
	expectResult(t, `fn main() -> int { if (1 != 1 || 2 == 2) { return 1; } return 0; }`, 1)
	expectResult(t, `fn main() -> int { return (4 > 2) + (2 > 4); }`, 1)
}

func TestShortCircuitEvaluation(t *testing.T) {
	// The right operand must not run when the left decides the answer.
	got, out := runProgram(t, `
		fn bump() -> int { print_str("bumped"); return 1; }
		fn main() -> int {
			if (0 && bump()) { return 1; }
			if (1 || bump()) { return 2; }
			return 3;
		}
	`)
	if got != 2 {
		t.Errorf("main returned %d, want 2", got)
	}
	if out != "" {
		t.Errorf("short-circuit failed, bump() ran: %q", out)
	}
}

func TestLoops(t *testing.T) {
	expectResult(t, `
		fn main() -> int {
			let sum: int = 0;
			let i: int = 1;
			while (i <= 10) { sum = sum + i; i = i + 1; }
			return sum;
		}`, 55)

	expectResult(t, `
		fn main() -> int {
			let sum: int = 0;
			for (let i: int = 0; i < 5; i = i + 1) { sum += i * i; }
			return sum;
		}`, 30)

	expectResult(t, `
		fn main() -> int {
			let n: int = 0;
			for (let i: int = 0; i < 100; i = i + 1) {
				if (i == 7) { break; }
				if (i % 2 == 0) { continue; }
				n = n + 1;
			}
			return n;
		}`, 3)
}

func TestNestedLoopBreak(t *testing.T) {
	expectResult(t, `
		fn main() -> int {
			let count: int = 0;
			for (let i: int = 0; i < 4; i = i + 1) {
				for (let j: int = 0; j < 4; j = j + 1) {
					if (j == 2) { break; }
					count = count + 1;
				}
			}
			return count;
		}`, 8)
}

func TestFunctionsAndRecursion(t *testing.T) {
	expectResult(t, `
		fn fib(n: int) -> int {
			if (n < 2) { return n; }
			return fib(n - 1) + fib(n - 2);
		}
		fn main() -> int { return fib(12); }`, 144)

	expectResult(t, `
		fn gcd(a: int, b: int) -> int {
			while (b != 0) {
				let t: int = b;
				b = a % b;
				a = t;
			}
			return a;
		}
		fn main() -> int { return gcd(1071, 462); }`, 21)

	expectResult(t, `
		fn ack(m: int, n: int) -> int {
			if (m == 0) { return n + 1; }
			if (n == 0) { return ack(m - 1, 1); }
			return ack(m - 1, ack(m, n - 1));
		}
		fn main() -> int { return ack(2, 3); }`, 9)
}

func TestManyArguments(t *testing.T) {
	expectResult(t, `
		fn sum6(a: int, b: int, c: int, d: int, e: int, f: int) -> int {
			return a + b + c + d + e + f;
		}
		fn main() -> int { return sum6(1, 2, 3, 4, 5, 6); }`, 21)
}

func TestGlobals(t *testing.T) {
	expectResult(t, `
		var counter: int = 10;
		var table: [4]int = {1, 2, 3, 4};
		fn bump() -> void { counter = counter + 1; }
		fn main() -> int {
			bump(); bump();
			return counter + table[3];
		}`, 16)
}

func TestUninitialisedGlobalsAreZero(t *testing.T) {
	expectResult(t, `
		var zeroed: [8]int;
		fn main() -> int {
			let sum: int = 0;
			for (let i: int = 0; i < 8; i = i + 1) { sum += zeroed[i]; }
			return sum;
		}`, 0)
}

func TestLocalArrays(t *testing.T) {
	expectResult(t, `
		fn main() -> int {
			let a: [8]int;
			for (let i: int = 0; i < 8; i = i + 1) { a[i] = i * i; }
			let sum: int = 0;
			for (let i: int = 0; i < 8; i = i + 1) { sum = sum + a[i]; }
			return sum;
		}`, 140)
}

func TestPointers(t *testing.T) {
	expectResult(t, `
		fn main() -> int {
			let x: int = 5;
			let p: *int = &x;
			*p = *p + 37;
			return x;
		}`, 42)

	expectResult(t, `
		fn addto(p: *int, v: int) -> void { *p = *p + v; }
		fn main() -> int {
			let x: int = 1;
			addto(&x, 41);
			return x;
		}`, 42)

	expectResult(t, `
		fn main() -> int {
			let a: [4]int;
			a[0] = 10; a[1] = 20; a[2] = 30; a[3] = 40;
			let p: *int = &a[1];
			return *p + *(p + 1);
		}`, 50)
}

func TestPointerDifference(t *testing.T) {
	expectResult(t, `
		fn main() -> int {
			let a: [8]int;
			let p: *int = &a[0];
			let q: *int = &a[5];
			return q - p;
		}`, 5)
}

func TestArrayPassedAsPointer(t *testing.T) {
	expectResult(t, `
		fn total(xs: *int, n: int) -> int {
			let sum: int = 0;
			for (let i: int = 0; i < n; i = i + 1) { sum = sum + xs[i]; }
			return sum;
		}
		fn main() -> int {
			let a: [5]int;
			for (let i: int = 0; i < 5; i = i + 1) { a[i] = i + 1; }
			return total(a, 5);
		}`, 15)
}

func TestCharArraysAndStrings(t *testing.T) {
	got, out := runProgram(t, `
		fn main() -> int {
			let buf: [8]char;
			buf[0] = 'h'; buf[1] = 'i'; buf[2] = 0;
			print_str(buf);
			print_str("!\n");
			return 0;
		}`)
	if got != 0 || out != "hi!\n" {
		t.Errorf("got %d, %q; want 0, %q", got, out, "hi!\n")
	}
}

func TestCharIsSignedByte(t *testing.T) {
	expectResult(t, `
		fn main() -> int {
			let c: char = 200 as char;   // 0xC8 sign-extends to -56
			return c as int;
		}`, -56)
}

func TestPrintInt(t *testing.T) {
	_, out := runProgram(t, `
		fn main() -> int {
			print_int(0); putchar(' ');
			print_int(7); putchar(' ');
			print_int(-1); putchar(' ');
			print_int(12345); putchar(' ');
			print_int(-32768); putchar('\n');
			return 0;
		}`)
	want := "0 7 -1 12345 -32768\n"
	if out != want {
		t.Errorf("print_int output %q, want %q", out, want)
	}
}

func TestSizeof(t *testing.T) {
	expectResult(t, `
		fn main() -> int {
			return sizeof(int) + sizeof(char) * 10 + sizeof([4]int);
		}`, 20)
}

func TestMmioBuiltins(t *testing.T) {
	src := `
		fn main() -> int {
			let sw: int = read_switches();
			set_leds(sw);
			set_hex(sw + 1);
			return sw;
		}`
	text, err := Compile(src, Options{Filename: "t.peb"})
	if err != nil {
		t.Fatal(err)
	}
	img, err := asm.Assemble(text, asm.Options{})
	if err != nil {
		t.Fatal(err)
	}
	m := emu.New()
	m.Switches = 0x0055
	m.LoadImage(img)
	if err := m.Run(); err != nil {
		t.Fatal(err)
	}
	if m.LED != 0x55 || m.Hex != 0x56 {
		t.Errorf("LED = 0x%04X, HEX = 0x%04X; want 0x0055, 0x0056", m.LED, m.Hex)
	}
}

func TestSoftwareMultiplyMatchesHardware(t *testing.T) {
	src := `
		fn main() -> int {
			let acc: int = 0;
			for (let i: int = -20; i < 20; i = i + 1) {
				acc = acc + i * (i + 3);
			}
			return acc;
		}`
	withMul, _ := runProgram(t, src)
	noMul, _ := runProgram(t, src, func(o *Options) { o.NoMul = true })
	if withMul != noMul {
		t.Errorf("mul instruction gave %d but the software routine gave %d", withMul, noMul)
	}
}

func TestBubbleSort(t *testing.T) {
	_, out := runProgram(t, `
		fn sort(xs: *int, n: int) -> void {
			for (let i: int = 0; i < n - 1; i = i + 1) {
				for (let j: int = 0; j < n - 1 - i; j = j + 1) {
					if (xs[j] > xs[j + 1]) {
						let t: int = xs[j];
						xs[j] = xs[j + 1];
						xs[j + 1] = t;
					}
				}
			}
		}
		fn main() -> int {
			let a: [8]int;
			a[0] = 5; a[1] = -3; a[2] = 42; a[3] = 0;
			a[4] = 17; a[5] = 8; a[6] = -99; a[7] = 1;
			sort(a, 8);
			for (let i: int = 0; i < 8; i = i + 1) {
				print_int(a[i]);
				putchar(' ');
			}
			return 0;
		}`)
	want := "-99 -3 0 1 5 8 17 42 "
	if out != want {
		t.Errorf("sorted output %q, want %q", out, want)
	}
}

func TestDeeplyNestedExpression(t *testing.T) {
	// Expression temporaries spill to the stack; make sure deep nesting works.
	expectResult(t, `
		fn main() -> int {
			return ((((1 + 2) * (3 + 4)) - ((5 - 6) * (7 + 8))) * 2) % 1000;
		}`, 72)
}

func TestLargeFrame(t *testing.T) {
	// A frame bigger than an addi immediate forces the compiler to build the
	// offset with li/add.
	expectResult(t, `
		fn main() -> int {
			let pad: [40]int;
			let x: int = 7;
			pad[0] = 1;
			pad[39] = 2;
			return x + pad[0] + pad[39];
		}`, 10)
}

func TestManyFunctionsForceLongCalls(t *testing.T) {
	// Enough code between caller and callee that `call` must relax into an
	// indirect jump.
	var b strings.Builder
	b.WriteString("fn leaf() -> int { return 5; }\n")
	for i := 0; i < 60; i++ {
		b.WriteString("fn pad")
		b.WriteString(itoa(i))
		b.WriteString("(x: int) -> int { let a: [8]int; a[0] = x; a[7] = x; return a[0] + a[7] + x * 3 + x / 2 + x % 3; }\n")
	}
	b.WriteString("fn main() -> int { return leaf() + pad0(1); }\n")
	got, _ := runProgram(t, b.String())
	if got != 5+1+1+3+0+1 {
		t.Errorf("main returned %d, want 11", got)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

func TestCompileErrors(t *testing.T) {
	cases := []struct {
		src  string
		want string
	}{
		{`fn main() -> int { return x; }`, "undefined name"},
		{`fn main() -> int { return 1 }`, `expected ";"`},
		{`fn main() -> int { let x: int = "s"; return x; }`, "cannot initialise int with *char"},
		{`fn main() -> int { }`, "must return a value"},
		{`fn main() -> void { }`, "main must return int"},
		{`fn f() -> int { return 1; }`, "needs a `fn main"},
		{`fn main() -> int { break; return 0; }`, "break outside a loop"},
		{`fn main() -> int { let p: *int = &3; return 0; }`, "cannot take the address"},
		{`fn main() -> int { let x: int = 1; return x[0]; }`, "cannot index int"},
		{`fn main() -> int { let x: int = 1; return *x; }`, "cannot dereference"},
		{`fn f(a: int) -> int { return a; } fn main() -> int { return f(); }`, "takes 1 argument"},
		{`fn main() -> int { return putchar(1); }`, "cannot return void"},
		{`fn main() -> int { let a: [4]int; let b: [4]int; a = b; return 0; }`, "cannot assign to an array"},
		{`fn main() -> int { 1 = 2; return 0; }`, "cannot assign"},
		{`fn main() -> int { let x: int = 0; let x: int = 1; return x; }`, "declared twice"},
		{`fn main() -> int { let s: *char = "a"; let i: int = 0; return s == i; }`, "without a cast"},
		{`fn putchar(c: int) -> void { } fn main() -> int { return 0; }`, "builtin"},
	}
	for _, c := range cases {
		_, err := Compile(c.src, Options{Filename: "t.peb"})
		if err == nil {
			t.Errorf("%s\n  compiled without error, expected %q", c.src, c.want)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s\n  error was %q, want it to mention %q", c.src, err, c.want)
		}
	}
}

func TestMulhBuiltins(t *testing.T) {
	// 0.75 * 0.5 = 0.375 in Q1.15, the same check the emulator makes on the
	// mulh instruction directly.
	expectResult(t, `fn main() -> int { return mulh(0x6000, 0x4000) << 1; }`, 0x3000)

	// mulh is signed and mulhu is not, so they disagree on the same bits.
	expectResult(t, `fn main() -> int { return mulh(-1, -1); }`, 0)
	expectResult(t, `fn main() -> int { return mulhu(0xFFFF, 0xFFFF); }`, -2) // 0xFFFE

	// The full 32-bit product, reassembled from both halves. 1000 * 1000 is
	// 1_000_000 = 0x000F4240, so the high half is 0x000F and the low 0x4240.
	expectResult(t, `fn main() -> int { return mulh(1000, 1000); }`, 0x000F)
	expectResult(t, `fn main() -> int { return 1000 * 1000; }`, 0x4240)

	// Arguments must not clobber each other: the nested call forces the left
	// operand to be spilled while the right one is evaluated. The inner mulh is
	// (-1.0 * -1.0) >> 16 = 0x4000, doubled to 0x8000, so the outer call is
	// mulh(0x6000, 0x8000) = (24576 * -32768) >> 16.
	expectResult(t, `
		fn main() -> int {
			return mulh(0x4000 + 0x2000, mulh(0x8000, 0x8000) << 1);
		}`, -12288)
}

func TestMulhNeedsTheMExtension(t *testing.T) {
	src := `fn main() -> int { return mulh(2, 3); }`
	if _, err := Compile(src, Options{Filename: "t.peb", NoMul: true}); err == nil {
		t.Error("mulh compiled for a core without the M extension")
	} else if !strings.Contains(err.Error(), "M extension") {
		t.Errorf("error was %q, want it to mention the M extension", err)
	}
	// Plain multiplication still works there, through the runtime helper.
	if _, err := Compile(`fn main() -> int { return 6 * 7; }`, Options{Filename: "t.peb", NoMul: true}); err != nil {
		t.Errorf("multiplication without the M extension: %v", err)
	}
}

func TestGeneratedAssemblyIsReadable(t *testing.T) {
	text, err := Compile(`fn main() -> int { return 1; }`, Options{Filename: "t.peb", Comments: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"_start:", "f_main:", "call f_main", "halt", "ret"} {
		if !strings.Contains(text, want) {
			t.Errorf("generated assembly is missing %q:\n%s", want, text)
		}
	}
}

// -comments should tie the output back to the source: the line each run of
// instructions came from, and where the frame holds each name.
func TestCommentsAnnotateTheSource(t *testing.T) {
	src := "fn f(a: int) -> int {\n" +
		"\tlet b: int = a + 1;\n" +
		"\treturn b;\n" +
		"}\n" +
		"fn main() -> int { return f(1); }\n"
	text, err := Compile(src, Options{Filename: "t.peb", Comments: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"# 2: let b: int = a + 1;",
		"# 3: return b;",
		"+4(s0)  a: int",
		"-2(s0)  b: int",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("annotated assembly is missing %q:\n%s", want, text)
		}
	}

	// A line is annotated once, not once per statement that shares it.
	if n := strings.Count(text, "# 5:"); n != 1 {
		t.Errorf("line 5 annotated %d times, want 1:\n%s", n, text)
	}

	// Without -comments the output must stay clean, so the two modes cannot
	// silently converge.
	plain, err := Compile(src, Options{Filename: "t.peb"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(plain, "# 2:") {
		t.Errorf("source annotations leaked into the default output:\n%s", plain)
	}
}
