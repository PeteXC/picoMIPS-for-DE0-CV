# The `prism` toolchain

`prism` is a single Go program that contains everything needed to get a
[PRISM-16](prism16-isa.md) program from source to a running machine: an
assembler, a [Pebble](pebble-language.md) compiler, a disassembler and a
reference emulator. It has no dependencies beyond the Go standard library, and
nothing about it is installed system-wide.

```
make                        # builds build/prism and every example
build/prism help
```

Everything below can also be run through the Makefile, which is usually shorter:
`make run-hello`, `make dis-peb/primes`, `make test`.

---

## 1. Why one binary

The parts of a toolchain that traditionally live in separate programs — assembler,
linker, simulator — mostly exist separately for historical reasons that do not
apply at this scale. A 64 KiB address space cannot hold a program big enough to
need separate compilation, and once that is true the linker has nothing to do
that the assembler cannot do in its second pass.

Being one binary buys something real: there is exactly one implementation of the
instruction encoding, in `isa`, and every other part of the system goes through
it.

```
                    ┌──────────────────────────────────────┐
   .peb ──pebble──▶ │              isa                     │
                    │  register names, formats, encoding,   │
   .s   ────asm───▶ │  the instruction table                │
                    └───────┬───────────────┬───────────────┘
                            │               │
                     encode │               │ EmitSystemVerilog
                            ▼               ▼
                        .hex image    prism16_isa.svh ──▶ the RTL decoder
                            │
                      ┌─────┴─────┐
                      ▼           ▼
                  emu (Go)    SoC (SystemVerilog)
                      └──── must agree ────┘
```

The last arrow is the one that matters. `make cosim` runs every example on both
and diffs the results, so a mistake in the encoding table cannot hide: it either
breaks the assembler's tests or shows up as an RTL/emulator disagreement.

---

## 2. Commands

### `prism asm` — assemble

```
prism asm examples/asm/fib.s -o build/fib
```

Writes four files from the prefix given to `-o`:

| File | Contents |
|---|---|
| `PREFIX.hex` | code image, one hex word per line, for `$readmemh` |
| `PREFIX.data.hex` | initialised data image, loaded at `0x8000` |
| `PREFIX.lst` | listing: address, word, disassembly, source |
| `PREFIX.sym` | label table, `address name` per line, for `prism dis -sym` |

The data image is written even when it would be empty, so a testbench cannot
pick up a stale one from an earlier build. The symbol file holds labels only, not
`.equ` constants: a constant whose value happens to equal a code address is not a
name for that address.

| Flag | Effect |
|---|---|
| `-o PREFIX` | output prefix; defaults to the input path without its extension |
| `-no-mul` | reject `mul`, `mulh` and `mulhu`, for a core built without the M extension |
| `-q` | print nothing on success |

The listing is the most useful of the four, because it shows macro expansion —
what you wrote next to what the machine will actually execute:

```
0000  761E  li a0, 30                  la      a0, message
0002  7700  lhi a0, 0x00
0004  E803  jal 0x000A                 call    print_str
```

### `prism build` — compile Pebble

```
prism build examples/pebble/primes.peb -o build/primes
```

Compiles to assembly, then assembles it, producing the same four files plus
`PREFIX.s`. The intermediate assembly is always written, because reading it is
the quickest way to understand what the compiler did.

| Flag | Effect |
|---|---|
| `-o PREFIX` | output prefix |
| `-S` | stop after generating assembly |
| `-comments` | annotate the generated assembly with the source line each run of instructions came from, and each function's frame layout |
| `-no-mul` | multiply in software; rejects `mulh`/`mulhu` |
| `-q` | quiet |

`-comments` is what makes the assembly worth reading. It names the frame slots and
tags each run of instructions with the line that produced it, which is the fastest
way to see what a construct costs:

```asm
# fixmul(v: int, q: int) -> int
#   frame: 4 bytes of locals
#     +4(s0)  v: int
#     +6(s0)  q: int
#     -2(s0)  hi: int
f_fixmul:
	...
	# 30: let hi: int = mulh(v, q);
	lw a0, 4(s0)
	addi sp, sp, -2
	sw a0, 0(sp)
	lw a0, 6(s0)
	lw t1, 0(sp)
	addi sp, sp, 2
	mulh a0, t1, a0
	sw a0, -2(s0)
```

Seven instructions for one multiply is the whole argument of the last section of
[the Pebble reference](pebble-language.md#9-what-it-does-not-have) in miniature:
there is no register allocator, so every operand round-trips through the stack.

If the compiler ever emits assembly that does not assemble, that is reported as a
compiler bug rather than a source error:

```
prism: compiler produced assembly that does not assemble: ...
```

### `prism run` — the reference emulator

```
prism run build/fib.hex
prism run examples/asm/fib.s        # assembles first
prism run examples/pebble/fib.peb   # compiles and assembles first
```

Accepts a `.hex` image, a `.s` source or a `.peb` source, so there is no build
step between editing and running. UART output goes to stdout; a one-line summary
goes to stderr:

```
[152 instructions, pc=0x000A, exit=0]
```

The program's own return value becomes the process exit status (masked to 7 bits,
since that is all a shell can carry), which makes an emulator run usable directly
as a test.

| Flag | Effect |
|---|---|
| `-data FILE` | data image; defaults to `PREFIX.data.hex` beside the code image |
| `-trace` | one line per instruction on stderr: pc, word, disassembly, all registers |
| `-dump-state FILE` | write the final architectural state (see §4) |
| `-dump-words N` | words of data memory to include in the dump, default 64 |
| `-switches N` | initial value of the switch input register |
| `-max-steps N` | instruction budget, default 10,000,000, before declaring a runaway program |
| `-no-mul` | simulate a core built without the M extension |
| `-q` | suppress the summary |

`-trace` is the debugger. There is no interactive one, and for programs this size
a full trace grepped for the interesting pc is usually faster:

```
0004  E803  jal 0x000A           | ra=0006 sp=C000 a0=001E a1=0000 t0=0000 t1=0000 s0=0000
```

The emulator diagnoses what the hardware also diagnoses — a misaligned word
access, a jump to an odd address, an unknown opcode — and stops with the pc and
the reason instead of continuing into nonsense. `-max-steps` catches the
remaining failure mode, an infinite loop, which is otherwise indistinguishable
from a slow program.

### `prism dis` — disassemble

```
prism dis build/fib.hex -sym build/fib.sym
```

With `-sym` it labels addresses and renders branch and jump targets as symbol
names, which is what makes the output readable:

```
_start:
0000:  761E  li a0, 30
0004:  E803  jal print_str
```

| Flag | Effect |
|---|---|
| `-base ADDR` | address of the first word, default `0x0000` |
| `-sym FILE` | symbol file used to label addresses |
| `-words` | show the raw instruction word, default on |

### `prism isa` — the instruction table

With no flags, prints the table the whole toolchain is built from:

```
MNEMONIC FORMAT OPCODE FN     OPERATION
add      R      0x0    0x00   rd = rs1 + rs2
...
mul      R      0x1    0x03   rd = low16(rs1 * rs2)   [M extension]
```

`-emit-sv` prints the SystemVerilog header the RTL includes, and `-check-sv FILE`
verifies that the committed copy is current. `make test` runs the check, so the
header cannot go stale unnoticed.

---

## 3. The assembler

Two passes, with relaxation between them. The first pass assigns addresses and
collects symbols; the second encodes. Because a macro's size can depend on how
far away its target is, the passes iterate until the layout stops changing.

### Syntax

```asm
        .equ    UART, 0xFF04        ; constants
        .text                       ; sections: .text .rodata .data .bss
_start:
        la      a0, message         ; macros expand to real instructions
        call    print_str
        li      a0, 0
        halt

        .rodata
message:
        .asciz  "hello\n"
```

Comments are `;`, `#` or `//`. Labels end in `:`. Directives:

| Directive | Effect |
|---|---|
| `.text`, `.rodata` | code and read-only data, placed from `0x0000` |
| `.data`, `.bss` | read/write data, placed from `0x8000` |
| `.equ name, expr` | assembler constant (`.set` and `.define` are accepted too) |
| `.word`, `.half`, `.byte` | emit data |
| `.ascii`, `.asciz`, `.string` | emit a string, with a NUL for the latter two |
| `.space N`, `.skip`, `.zero` | emit N zero bytes |
| `.align N`, `.balign` | align to a power of two |
| `.org ADDR` | set the current address |
| `.globl`, `.type`, `.size`, ... | accepted and ignored, so compiler output assembles |

Expressions support `+ - * / % << >> & | ^ ~`, parentheses, `lo()` and `hi()` for
splitting a 16-bit constant, character literals such as `'\n'`, and `$` for the
address of the current statement.

### Macros

The macros are listed in [§5 of the ISA document](prism16-isa.md); briefly,
they cover the things a 16-bit encoding cannot fit into one word (`la`, `call`,
16-bit `li`), the branch conditions the hardware does not have (`blt`, `bge`,
`bgt`, `ble`, and unsigned forms), and common idioms (`nop`, `mv`, `neg`, `not`,
`push`, `pop`, `ret`, `lbu`, `xori`, `sltiu`).

**`t1` is the assembler's scratch register.** Some macros need a temporary and
use `t1`, exactly as MIPS uses `$at`. The assembler cannot warn you about this,
because it does not know which of your registers are live — this is the one sharp
edge in the assembly language, and it has caused a real bug in
`examples/asm/fib.s` during development.

### Relaxation

`beq`/`bne` reach ±64 bytes and `j`/`jal` reach ±2 KiB, which is not always
enough. Rather than making that the programmer's problem, the assembler grows the
sequence when it has to:

```asm
        beq  a0, a1, far        →   bne  a0, a1, skip
                                    j    far
                                skip:
```

and for a target beyond even `j`'s range, `call` becomes `la t1, target` plus
`jalr ra, t1`. Growing one branch can push another out of range, so the layout is
recomputed until it converges. The compiler depends on this: it emits branches
without knowing how much code the enclosed statements will produce.

---

## 4. The emulator and co-simulation

`emu` is the reference implementation of the ISA. It is deliberately written as
the most obvious possible interpreter — decode, switch, execute — because its job
is to be *right*, and to be readable enough that a disagreement with the RTL can
be settled by reading it.

The interesting part is `DumpState`, which writes the full architectural state in
a text format the SystemVerilog testbench also produces:

```
pc 000a
halted 1
fault 0
exit 0000
x0 0000
...
led 0000
hex 0000
m8000 0000
```

That makes the equivalence check a plain `diff`, which is the whole design: when
it fails, the diff *is* the bug report, naming the register or memory word that
differs. `scripts/cosim.sh` does this for every example:

```
ok   asm/affine     585 instructions in 1173 cycles (2.01 CPI)
ok   asm/fib        42524 instructions in 85051 cycles (2.00 CPI)
ok   peb/mandelbrot 1804806 instructions in 3609615 cycles (2.00 CPI)

cosim: 6 examples matched the reference emulator exactly
```

Both sides also have their UART output captured and compared, so a program that
reaches the right final state by printing the wrong thing along the way is still
caught.

Two details were needed to make the comparison exact rather than approximately
right, and both are the kind of thing that is worth writing down because they
look like bugs later:

- Icarus Verilog prints `%x` in lower case and will not be argued with, so the Go
  side prints lower case too.
- The emulator's process exit status is the *program's* return value, so it says
  nothing about whether the run succeeded. `cosim.sh` checks `halted 1` and
  `fault 0` in the dumped state instead. `primes` returns the number of primes it
  found, which is 97, and any script reading exit statuses will call that a
  crash.

---

## 5. The compiler

`pebble` is a conventional four-stage compiler — lexer, parser, type checker,
code generator — described from the language side in
[the Pebble reference](pebble-language.md). Two things about it are worth knowing
from the toolchain side.

It emits assembly text, not machine code, and that assembly goes through the same
assembler a human uses. Nothing in the compiler knows how an instruction is
encoded, and `-S` output is a complete, readable, re-assemblable program.

The runtime routines — `__print_int`, `__divmod`, software multiply — are emitted
into the output only when the program uses them. There is no library and no
linker, which is why one binary and one input file is the whole build.

---

## 6. Tests

```
make go-test    # 73 Go tests: unit tests plus end-to-end runs through the emulator
make rtl-test   # 11 Icarus Verilog testbenches across both CPUs
make cosim      # every example, RTL against emulator
make test       # all of the above, plus the ISA header freshness check
```

The layers are deliberate, because each catches something the others cannot:

- **`isa` tests** pin known encodings as literal hex words, checked against
  hand-computed values. If this table is wrong everything downstream is
  consistently wrong, which no amount of round-tripping would reveal.
- **`asm` tests** cover expressions, directives, macro expansion, relaxation
  convergence and error messages, including that an undefined symbol is reported
  rather than silently assembled as zero.
- **`emu` tests** execute programs and check results, which is also how the
  assembler gets tested end to end.
- **`pebble` tests** compile a program, run it in the emulator and compare its
  output, so they test the language's semantics rather than the shape of the
  generated code. That is what allows code generation to be rewritten without
  rewriting the tests.
- **RTL testbenches** are self-checking and directed: they exercise the ALU,
  register file and core against expected values.
- **Co-simulation** is the one that catches the class of bug none of the others
  can: hardware and software both self-consistent, and different from each other.
