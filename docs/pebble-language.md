# Pebble

Pebble is a small statically typed language that compiles to [PRISM-16](prism16-isa.md).
It exists to answer a specific question: is the instruction set actually a
reasonable compiler target, or does it only look tidy on paper? A hand-written
assembly program can work around anything, so it proves very little. A compiler
cannot — it has to have a general answer for every construct, and if the ISA is
awkward the awkwardness shows up as code the compiler cannot generate.

The language is deliberately modest. It has integers, characters, booleans,
pointers, arrays and functions, and nothing else: no structs, no floating point,
no dynamic allocation, no modules. That is enough to write real programs —
`examples/pebble/mandelbrot.peb` renders the Mandelbrot set in fixed point — while
keeping the compiler small enough to read in an afternoon.

```
prism build examples/pebble/primes.peb -o build/primes
prism run   build/primes.hex
prism build examples/pebble/primes.peb -S -comments   # look at the assembly
```

---

## 1. A whole program

```pebble
var greeting: *char = "hello\n";

fn square(x: int) -> int {
    return x * x;
}

fn main() -> int {
    print_str(greeting);
    for (let i: int = 1; i <= 5; i = i + 1) {
        print_int(square(i));
        putchar(' ');
    }
    putchar('\n');
    return 0;
}
```

Execution starts at `main`, which must exist and must return `int`. Its return
value becomes the machine's exit status. There is no `#include`, no
forward-declaration requirement, and no ordering constraint: functions and
globals may be declared in any order and may refer to each other freely.

Comments are `//` to end of line and `/* ... */`, which does not nest.

---

## 2. Types

| Type | Size | Notes |
|---|---|---|
| `int` | 2 bytes | signed, two's complement, wraps on overflow |
| `char` | 1 byte | signed; `lb` sign-extends, so use `& 0xFF` if you want a byte value |
| `bool` | 2 bytes | `true` is 1, `false` is 0 |
| `void` | — | function results only |
| `*T` | 2 bytes | pointer to `T` |
| `[N]T` | `N * sizeof(T)` | array of `N` elements |

`int`, `char` and `bool` are the integer types and convert between each other
freely, because on a 16-bit machine with no conversion instructions any rule
stricter than that costs code without buying safety. Everything else needs an
explicit cast:

```pebble
let p: *char = buffer as *char;
let n: int = p as int;              // pointers are just addresses
```

Arrays decay to pointers when passed to a function, exactly as in C, so
`fn sort(xs: *int, n: int)` accepts a `[8]int`. An array variable is not
assignable as a whole — `a = b` on two arrays is an error rather than a silent
element-wise copy or a pointer assignment.

`sizeof(T)` and `sizeof(expr)` give a size in bytes, resolved at compile time.

---

## 3. Declarations

```pebble
let x: int = 0;         // local, initialised
let y: int;             // local, uninitialised: reading it before assigning is
                        // not diagnosed, and will see whatever was on the stack
let a: [8]int;          // local array, zeroed only if it is a global

var counter: int = 10;              // global, initialised at load time
var table: [4]int = {1, 2, 3, 4};   // global array
var zeroed: [8]int;                 // globals with no initialiser are zero
```

`let` introduces a local, `var` a global. Global initialisers must be constant
expressions; the compiler folds them and places the result in the image, so there
is no start-up code to run before `main`. Locals live in the stack frame and are
not zeroed, because zeroing every frame on entry is a cost a 16-bit machine
should not pay silently.

Shadowing a name in an inner scope is allowed; declaring the same name twice in
one scope is an error.

---

## 4. Expressions

In decreasing precedence:

| Operators | Notes |
|---|---|
| `f(...)`, `a[i]` | call, index |
| `-`, `!`, `~`, `*`, `&`, `expr as T`, `sizeof` | unary; `*` dereferences, `&` takes an address |
| `*`, `/`, `%` | `/` and `%` truncate towards zero, so `-7 / 2` is `-3` and `-7 % 2` is `-1` |
| `+`, `-` | pointer arithmetic scales by the element size |
| `<<`, `>>` | `>>` is arithmetic on signed values |
| `<`, `<=`, `>`, `>=` | |
| `==`, `!=` | |
| `&`, `^`, `|` | |
| `&&`, `\|\|` | short-circuiting |

Assignment is an expression and associates to the right, so `a = b = 0` works and
yields the assigned value; the compound forms `+= -= *= /= %= &= |= ^= <<= >>=`
behave the same way. The left side has to be an lvalue: a variable, an array
element or a dereferenced pointer.

Comparing a pointer with an integer requires a cast. Mixing the integer types
does not.

### Multiplication and division

PRISM-16's multiplier is optional and it has no divide instruction at all. The
compiler handles both without the source having to care:

- `*` becomes a single `mul` instruction, or a call to a shift-and-add runtime
  routine when compiling with `-no-mul`.
- `/` and `%` always become a call to a runtime division routine, which is
  emitted only if the program uses one of them.

The runtime routines are generated into the assembly output, so there is no
library to link and nothing to install.

---

## 5. Statements

```pebble
if (cond) { ... } else if (cond) { ... } else { ... }

while (cond) { ... }

for (let i: int = 0; i < n; i = i + 1) { ... }

break;      // innermost loop
continue;
return expr;    // or `return;` in a void function
```

Braces are required; a bare statement as a loop or `if` body does not parse, which
removes the dangling-else question entirely. The `for` initialiser, condition and
step are all optional, so `for (;;)` is an infinite loop.

A function returning non-`void` must return on every path, and the compiler
checks it rather than falling through to whatever follows.

---

## 6. Builtins

These are compiled inline or into a generated runtime routine, not linked from a
library.

| Builtin | Signature | Effect |
|---|---|---|
| `putchar` | `(int) -> void` | write the low byte to the UART |
| `print_str` | `(*char) -> void` | write a NUL-terminated string |
| `print_int` | `(int) -> void` | write a signed decimal number |
| `halt` | `() -> void` | stop the machine |
| `mulh` | `(int, int) -> int` | high half of the signed 32-bit product |
| `mulhu` | `(int, int) -> int` | high half of the unsigned product |
| `mmio_read` | `(int) -> int` | read a device register |
| `mmio_write` | `(int, int) -> void` | write a device register |
| `set_leds` | `(int) -> void` | write the LED register |
| `set_hex` | `(int) -> void` | write the seven-segment register |
| `read_switches` | `() -> int` | read the switch register |
| `cycles` | `() -> int` | low 16 bits of the cycle counter |

None of these names can be redefined.

`mulh` and `mulhu` need the M extension and are rejected when compiling with
`-no-mul`. They are the only way to reach the top half of a product, which is
what fixed-point code needs:

```pebble
// (v * q) >> 15, for a Q1.15 coefficient q and an integer v.
fn fixmul(v: int, q: int) -> int {
    let hi: int = mulh(v, q);
    let lo: int = v * q;
    return (hi << 1) | ((lo >> 15) & 1);
}
```

The result straddles the halves of the 32-bit product — bit 15 of the answer is
bit 30 of the product — so both `mulh` and `*` are needed to reconstruct it. Using
`mulh` alone would silently round every result to an even number. See
`examples/pebble/affine.peb`, and `examples/asm/affine.s` for the same routine
written by hand.

---

## 7. Calling convention

Arguments go on the stack, right to left, so the first argument sits at the lowest
address. The result comes back in `a0`. `s0` is the frame pointer, and the callee
saves `ra` and `s0`.

```
                         higher addresses
        |   ...              |
        |   arg1             |  6(s0)
        |   arg0             |  4(s0)
        |   saved ra         |  2(s0)
 s0 --> |   saved s0         |  0(s0)
        |   locals           | -2(s0), -4(s0), ...
 sp --> |   expression stack |
                         lower addresses
```

Registers, rather than a stack, would be the obvious choice on a larger machine.
With eight registers — one of them hardwired to zero, one the stack pointer, one
the return address, one the assembler's scratch — there are not enough left to
build a register-based convention that survives nesting. §9 of the
[ISA document](prism16-isa.md) has the full argument.

Expressions are evaluated into `a0`, using `t0` for the right-hand operand and
spilling to the stack when they nest, so nesting depth is limited by memory rather
than by registers.

Recursion works and is tested; `examples/asm/fib.s` nests fourteen calls deep in
assembly and `pebble_test.go` does the same from Pebble.

---

## 8. Diagnostics

Errors carry a file and line and stop at the first one:

```
primes.peb:14: cannot initialise int with *char
primes.peb:22: undefined name 'coutner'
primes.peb:30: f takes 2 arguments, not 3
```

One class of error can only be found once a target is chosen — using `mulh` on a
core without the M extension — and is reported by the code generator rather than
the type checker.

---

## 9. What it does not have

Worth stating plainly, because the omissions are choices rather than a to-do list:

- **No structs or unions.** The largest single gap. Arrays and pointers cover the
  example programs, and adding aggregates would mean field offsets, copying
  semantics and a return-value convention for values larger than a register.
- **No floating point.** There is no hardware for it and software floating point
  in 16 bits is not worth the code. Fixed point with `mulh` is the intended
  answer, which is why `mulh` is a builtin.
- **No `unsigned`.** The comparison instructions are there (`sltu`, `bltu`) and
  `mulhu` is exposed, but the type system has no unsigned integer type. Values
  above 32767 have to be handled deliberately.
- **No separate compilation.** One file per program, no linker. The runtime
  routines are generated into the output on demand instead of being linked.
- **No optimiser.** Code generation is a single pass over the checked syntax tree.
  Everything goes through `a0`, common subexpressions are recomputed, and nothing
  stays in a register across a statement.

The cost of that last one is worth quantifying, since the affine transform exists
in both languages. Stripped of its banner so the two do the same work, the
assembly version retires 373 instructions and the Pebble version 2,392 — about six
times as many. The difference is almost entirely spilling: every operand goes
through `a0` and the stack, where the assembly keeps the coordinate pointer, the
result pointer and the partial sum in registers across the whole loop.

That is the honest summary of the exercise. The compiler is not trying to beat
hand-written assembly; it is there to show that the instruction set can be
targeted mechanically, and a factor of six is what a completely unoptimised code
generator costs on a machine with eight registers.
