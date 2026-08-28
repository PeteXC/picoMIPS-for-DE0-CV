# PRISM-16 and picoMIPS

Two processors, one repository.

**picoMIPS** is where this started: an 8-bit single-cycle CPU with four
registers and six instructions, built for an Intel DE0-CV board as part of an
MEng in Electronic Engineering with Artificial Intelligence at the University of
Southampton. It does exactly one useful thing — apply a fixed affine transform to
a coordinate pair read from the board's switches — and it does it in thirteen
instructions.

**PRISM-16** — *Pico RISC Instruction Set Machine* — is what happened when that
design was taken seriously as an architecture rather than an exercise. It is a
16-bit RISC-V-flavoured instruction set with a complete toolchain: an assembler,
a disassembler, a reference emulator, a compiler for a small C-like language, a
SystemVerilog implementation, and a co-simulation harness that proves the
hardware and the emulator agree.

```
git clone <this repo> && cd picoMIPS-for-DE0-CV
make            # build the toolchain and every example
make test       # Go tests, RTL testbenches, and the equivalence check
make run-mandelbrot
```

Requires Go 1.22+ and Icarus Verilog 11+. Quartus is needed only for an actual
bitstream and is never invoked by the build.

---

## What is here

| Path | Contents |
|---|---|
| [`docs/prism16-isa.md`](docs/prism16-isa.md) | the PRISM-16 architecture, with the reasoning for each decision |
| [`docs/pebble-language.md`](docs/pebble-language.md) | the Pebble language reference |
| [`docs/toolchain.md`](docs/toolchain.md) | the `prism` assembler, compiler, emulator and disassembler |
| [`tools/prism/`](tools/prism) | the toolchain, ~7,900 lines of Go with no dependencies |
| [`hw/prism16/`](hw/prism16) | the PRISM-16 core, SoC and FPGA top level |
| [`hw/picomips/`](hw/picomips) | the original 8-bit picoMIPS |
| [`examples/`](examples) | the same programs in assembly and in Pebble |
| [`synthesis/`](synthesis) | the Quartus project for the board |
| `docs/lab_report_1.tex` | the original report on the picoMIPS design |

---

## PRISM-16 in one page

A 16-bit load/store RISC architecture: fixed 16-bit instructions, eight
registers with `x0` hardwired to zero, 35 instructions in eight encoding formats,
a flat little-endian 64 KiB address space, and no architectural state beyond the
registers and the program counter — no flags, no condition codes, no modes.

```
   15  12 11  9 8   6 5    3 2   0
  +------+-----+-----+-----+-----+
  |  op  | rd  | rs1 | rs2 | fn  |  R  add sub and or xor slt sltu nor
  +------+-----+-----+-----+-----+     sll srl sra mul mulh mulhu
  |  op  | rd  | rs1 |   imm6    |  I  addi andi ori slti lw lb
  +------+-----+-----+-----------+
  |  op  | rs2 | rs1 |   imm6    |  S  sw sb        B  beq bne
  +------+-----+-----+-----+-----+
  |  op  | rd  | rs1 | fn2 |shamt|  F  slli srli srai
  +------+-----+-----+-----+-----+
  |  op  | rd  |h|     imm8      |  M  li lhi
  +------+-----+-+---------------+
  |  op  |L|         imm11       |  J  j jal
  +------+-+---------------------+
  |  op  | rd  | rs1 |    fn6    |  Y  jalr ecall ebreak halt
  +------+-----+-----+-----------+
```

The opcode is always `instr[15:12]`, the register fields are always in the same
places, and every immediate is sign-extended. That uniformity is the point: the
decoder is a case statement over four bits with no special cases, and the whole
instruction set is small enough to hold in your head while writing the assembler.

Three decisions are worth calling out, because each is a place where the 16-bit
budget forced something interesting.

**Only two branch conditions.** `beq` and `bne` are the only conditional branches
in hardware. `blt`, `bge`, `bgt` and `ble`, signed and unsigned, are assembler
macros over `slt` plus `bne` — which costs one extra instruction and saves four
opcodes, in an encoding that only has sixteen.

**No 16-bit immediate anywhere.** `li` loads a sign-extended byte and `lhi`
replaces the high byte, so any constant is at most two instructions, and the
assembler picks between one and two for you.

**The assembler grows code when it has to.** Branches reach ±64 bytes and jumps
±2 KiB, which is not always enough. Rather than making that the programmer's
problem, the assembler relaxes an out-of-range branch into an inverted branch
over a jump, and an out-of-range `call` into a two-instruction address load plus
`jalr` — repeating the layout pass until it converges, because growing one branch
can push another out of range. Without this the compiler could not emit a branch
without knowing how much code the enclosed statements would produce.

The [ISA document](docs/prism16-isa.md) has the full specification, and argues the
alternatives it rejected.

---

## Pebble

To find out whether an instruction set is a reasonable compiler target you have to
write the compiler. Hand-written assembly proves very little — a human works
around anything — whereas a compiler needs a general answer for every construct,
and awkwardness in the ISA shows up immediately as code the compiler cannot
generate.

Pebble is that compiler's language: statically typed, with integers, chars, bools,
pointers, arrays, functions and recursion, and nothing else.

```pebble
fn fixmul(v: int, q: int) -> int {
    let hi: int = mulh(v, q);       // high half of the 32-bit product
    let lo: int = v * q;
    return (hi << 1) | ((lo >> 15) & 1);
}

fn main() -> int {
    print_int(fixmul(1000, 24576));  // 1000 * 0.75 in Q1.15
    return 0;
}
```

The answer turned out to be yes, with one honest caveat. Everything works —
recursion fourteen deep, arrays, pointer arithmetic, fixed-point arithmetic
through `mulh` — but there is no register allocator, and on the same affine
transform the compiler emits 2,392 instructions where hand-written assembly needs
373. Six times is what a completely unoptimised code generator costs on a machine
with eight registers, three of which are already spoken for. See the
[language reference](docs/pebble-language.md) for the details and the arithmetic.

---

## How the pieces are kept honest

The failure mode this project is actually built to avoid is not a bug in any one
component. It is an assembler and a decoder that each have their own copy of the
instruction encoding, one of which is quietly wrong, so that programs work in
simulation and not on hardware.

Two mechanisms prevent it:

**One encoding table.** `tools/prism/isa` defines every instruction once. The
assembler, disassembler, emulator and compiler all encode through it, and the
SystemVerilog header the RTL decoder includes is *generated* from it.
`make test` fails if the committed header is stale.

**Every example runs on both.** `make cosim` runs each example program in the Go
emulator and in an Icarus Verilog simulation of the SoC, then compares the final
architectural state — program counter, halt and fault status, exit status, all
eight registers, LED and hex outputs, and the low words of data memory — along
with everything written to the UART. Both sides emit that state in the same
textual format, so the comparison is a plain `diff` and a failure names the exact
register or memory word that differs.

```
ok   asm/affine     585 instructions in 1173 cycles (2.01 CPI)
ok   asm/fib        42524 instructions in 85051 cycles (2.00 CPI)
ok   asm/hello      151 instructions in 305 cycles (2.02 CPI)
ok   peb/affine     20813 instructions in 41629 cycles (2.00 CPI)
ok   peb/bench      27420 instructions in 54843 cycles (2.00 CPI)
ok   peb/mandelbrot 1804806 instructions in 3609615 cycles (2.00 CPI)
ok   peb/primes     146699 instructions in 293401 cycles (2.00 CPI)

cosim: 7 examples matched the reference emulator exactly
```

This has earned its keep. It is how the cycle-counter register was found to be
returning an instruction count in the emulator and a cycle count in the hardware —
a divergence no unit test on either side could have seen, because each was
perfectly self-consistent.

---

## Examples

`examples/asm` and `examples/pebble` deliberately overlap: `affine.s` and
`affine.peb` compute the same thing, so the two languages can be read side by
side and the compiler's output compared against what a human would write.

| Example | What it demonstrates |
|---|---|
| `asm/hello.s` | the smallest useful program: UART output through MMIO |
| `asm/affine.s` | Q1.15 fixed point with `mul`/`mulh`, the picoMIPS workload done properly |
| `asm/fib.s` | recursion and the stack ABI, fourteen calls deep |
| `peb/affine.peb` | the same transform in Pebble, for comparison |
| `peb/primes.peb` | a sieve over a byte array |
| `peb/bench.peb` | self-timing with the cycle counter |
| `peb/mandelbrot.peb` | an ASCII Mandelbrot set in Q4.12 fixed point |

```
make run-hello
make run-asm/affine     # when a name exists in both languages
make run-peb/affine
make dis-fib            # disassemble, with symbols
```

The Mandelbrot renderer is the one that says the most about the architecture: 1.8
million instructions of Q4.12 fixed-point arithmetic, compiled from a
sixty-line program by an optimiser-free compiler, producing byte-identical output
on the emulator and the RTL.

---

## picoMIPS

The original design is still here, still synthesisable, and still the baseline
PRISM-16 is measured against — `hw/picomips/programs/affine2.hex` and
`examples/asm/affine.s` compute the same transform.

It needed work before it could be trusted. Nothing except the program counter had
a reset, so in simulation the register file, the port state machine and all of its
outputs were undefined for the entire run, which is why none of the original
testbenches could have been self-checking. The program memory declared only the
thirteen words the affine program needs while the program counter counts to 31, so
running off the end fetched undefined instructions into the decoder. All of the
testbenches drove inputs and left a human to read waveforms.

The fixes and the rewritten, self-checking testbenches are described in
[`hw/picomips/README.md`](hw/picomips/README.md). The RTL is still the original
structure — the bugs were fixed, not the design replaced.

---

## Testing

```
make go-test    # 73 Go tests: unit tests plus programs run end to end in the emulator
make rtl-test   # 11 Icarus Verilog testbenches across both CPUs, all self-checking
make cosim      # every example, RTL against the emulator
make test       # all of the above, plus the ISA header freshness check
```

The layering is deliberate. Encoding tests pin known instruction words as literal
hex, checked against hand-computed values, because if that table is wrong then
everything downstream is *consistently* wrong and no amount of round-tripping
would reveal it. Compiler tests run the compiled program and check its output
rather than matching generated code, so code generation can be rewritten without
rewriting the tests. And co-simulation catches the one class of bug the others
cannot: hardware and software both self-consistent, and different from each other.

---

## Licence

See [LICENSE](LICENSE).
