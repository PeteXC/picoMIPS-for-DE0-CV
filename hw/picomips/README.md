# picoMIPS

The original 8-bit processor this repository was built around: single cycle, four
registers, six opcodes, a 13-bit instruction word, and just enough arithmetic to
apply one affine transform to a 2-D coordinate pair.

It is kept for two reasons. It is the design the report in `docs/` describes, and
it is the baseline that [PRISM-16](../prism16) is measured against — the affine
program here and `examples/asm/affine.s` compute the same thing, which makes the
two instruction sets directly comparable.

## Layout

| Path | Contents |
|---|---|
| `alu.sv`, `signed_mult.sv` | pass-through, add, and the Q1.7 fixed-point multiply |
| `decoder.sv`, `opcodes.sv`, `alucodes.sv` | instruction decode and the shared code definitions |
| `pc.sv`, `registers.sv`, `ROM.sv` | program counter, register file, program memory |
| `port.sv` | the switch-input handshake that `LDP` stalls on |
| `cpu.sv` | the processor, wiring the above together |
| `picoMIPS4test.sv`, `counter.sv` | board wrapper and clock divider for the DE0 |
| `programs/` | assembled programs, as `$readmemh` hex with the assembly in comments |
| `tb/` | self-checking testbenches, run by `make pico-rtl-test` |
| `template/` | the unmodified lab template this design started from, kept for reference and not built |

## Instruction format

For `n = 8`, the instruction word is `Isize + 1 = n + 5 = 13` bits:

```
    12  10 9   8 7    4 3    0
   +------+-----+------+------+
   |opcode| dst | src1 | src2 |   register-register forms
   +------+-----+------+------+
   |opcode| dst |   immediate |   immediate forms (the low n bits)
   +------+-----+-------------+
```

| Opcode | Name | Effect |
|---|---|---|
| `000` | `LDI` | `dst = imm` |
| `001` | `LDP` | `dst = switches`, stalling until the load switch has been raised and lowered |
| `010` | `ADD` | `dst = src1 + src2` |
| `011` | `ADDI` | `dst = dst + imm` |
| `100` | `MUL` | `dst = src1 * src2`, Q1.7 |
| `101` | `MULI` | `dst = dst * imm`, Q1.7 |

`110` and `111` are unused and decode as no-ops.

The immediate forms read the *destination* register as the first ALU operand,
which is why `ADDI` and `MULI` accumulate. Registers 2 and 3 hold the results and
are tapped directly for the output port.

## Fixed point

Multiply operands are Q1.7 — one sign bit, seven fractional bits — so `0x60` is
0.75 and `0xC0` is −0.5. The result keeps bits `2n-2 .. n-1` of the product,
which renormalises Q1.7 × Q1.7 back to Q1.7 in the wiring instead of costing a
shift instruction. It truncates towards negative infinity, so `0.5 * 33` is 16
and `-0.5 * 33` is −17; the affine program's expected results depend on this and
`tb/alu_tb.sv` pins it down.

## What was changed

The RTL is the original design, with the bugs fixed rather than the structure
rewritten:

- Nothing except the program counter had a reset, so in simulation the register
  file, the port state machine and every one of its outputs stayed undefined for
  the whole run. The port now resets asynchronously like the program counter,
  and the register file and clock divider start from a defined state. This is why
  the testbenches could not have been self-checking before.
- `ROM.sv` declared only the thirteen words the affine program needs while the
  program counter counts to 31, so running off the end returned undefined
  instructions, which reached the decoder and tripped its unknown-opcode
  `$error` continuously. The memory is now the full address space, zero-filled.
- The program image was hardcoded as a bare filename, resolved against whatever
  directory the simulator happened to start in. It is a parameter now.
- `cpu.sv` drove the output port to all-X whenever the port was not selecting a
  result register. Synthesis may treat that as a don't-care, but it meant a
  simulation of the whole CPU reported X for most of the run.
- `signed_mult` was hardwired to 8×8 while every module around it was
  parameterised on `n`.
- `pc.sv` used a blocking assignment inside `always_ff`; `port.sv` declared a
  `dataSwitch` input it never read; `alucodes.sv` and `opcodes.sv` had no include
  guards and were included by several modules at once.

The testbenches were replaced. The originals drove inputs and left a human to
read the waveforms; these check values and fail loudly. `tb/cpu_tb.sv` runs the
affine program and checks the coordinates the hex file documents, and
`tb/affine_tb.sv` sweeps eight coordinate pairs against a reference model built
from the same truncation the hardware performs.
