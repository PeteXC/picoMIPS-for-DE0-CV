# PRISM-16 Instruction Set Architecture

**PRISM** — *Pico RISC Instruction Set Machine* — version 1.0

PRISM-16 is a 16-bit load/store RISC architecture in the spirit of RISC-V, shrunk
until it fits comfortably in a small FPGA and in a student's head. Every
instruction is exactly 16 bits wide, there are eight registers, and the whole
instruction set is 35 instructions — 32 of them mandatory — in eight encoding
formats.

The design brief was deliberately narrow:

1. **One instruction width.** No prefixes, no escapes into 32-bit encodings.
2. **Uniform decode.** The opcode is always `instr[15:12]`, register fields are
   always in the same places, and immediates are always sign-extended.
3. **No architectural state beyond the registers and the PC.** No flags, no
   condition codes, no shadow registers, no modes.
4. **Cheap in gates.** One adder, one shifter, one comparator, two register read
   ports, one write port. Multiply is an optional extension.
5. **Enough to be a real compiler target.** Recursion, pointers, arrays and
   16-bit arithmetic all work without heroics; see [the Pebble compiler](pebble-language.md).

---

## 1. Programmer's model

### 1.1 Registers

Eight 16-bit general-purpose registers. `x0` is hardwired to zero: reads return
0 and writes are discarded.

| Register | ABI name | Role | Preserved across calls |
|---|---|---|---|
| `x0` | `zero` | constant 0 | — |
| `x1` | `ra` | return address | no (caller saves) |
| `x2` | `sp` | stack pointer | yes |
| `x3` | `a0` | argument 0 / return value | no |
| `x4` | `a1` | argument 1 | no |
| `x5` | `t0` | temporary | no |
| `x6` | `t1` | temporary, and the assembler's scratch register (§5) | no |
| `x7` | `s0` | saved register / frame pointer | yes |

The assembler accepts both `x3` and `a0`; the disassembler prints ABI names.

### 1.2 Program counter

`pc` is a 16-bit byte address and is always even. Instructions are fetched from
`pc` and `pc` advances by 2 unless a branch or jump changes it.

There is no delay slot. Nothing is architecturally visible about the pipeline.

### 1.3 Integers

All arithmetic is on 16-bit values. Two's complement, wrapping on overflow;
overflow is never trapped and never recorded. Signedness lives in the
*instruction*, not in the data: `slt`/`slti` compare as signed, `sltu` as
unsigned, `srl` shifts in zeros, `sra` replicates the sign bit.

### 1.4 Memory

A flat 64 KiB byte-addressed, **little-endian** address space.

| Range | Purpose in the reference SoC |
|---|---|
| `0x0000`–`0x7FFF` | code and read-only data (instruction memory, also readable by loads) |
| `0x8000`–`0xFEFF` | read/write data, heap and stack |
| `0xFF00`–`0xFFFF` | memory-mapped I/O (§6) |

The split is an implementation convention, not an architectural rule: the ISA
sees one uniform address space and a conforming implementation may make all of
it writable. `lw`/`sw` require an even effective address; an odd address raises
a misaligned-access fault (§7).

### 1.5 Reset state

After reset:

* `pc` is `0x0000`, so execution begins at the first word of the image.
* `sp` is `0xC000`, the top of the read/write region.
* every other register is `0x0000`.

Only the first of these is really architectural. `sp` is given a usable value so
that hand-written assembly can call and push without a prologue; compiled code
sets `sp` itself and does not depend on it. The reference emulator and the
reference RTL both implement this state, which is what lets the two be compared
directly (§8).

---

## 2. Instruction formats

Bit 15 is the most significant bit. The opcode is always `instr[15:12]`.

```
        15  12 11   9 8    6 5    3 2    0
       +------+------+------+------+------+
 R     |  op  |  rd  | rs1  | rs2  |  fn  |   register-register
       +------+------+------+------+------+
 I     |  op  |  rd  | rs1  |    imm6     |   register-immediate, loads
       +------+------+------+------+------+
 S     |  op  | rs2  | rs1  |    imm6     |   stores
       +------+------+------+------+------+
 B     |  op  | rs2  | rs1  |    imm6     |   branches (imm6 in halfwords)
       +------+------+------+------+------+
 F     |  op  |  rd  | rs1  | fn2 | shamt |   shift-immediate (4-bit shamt)
       +------+------+------+------+------+
 M     |  op  |  rd  |h|       imm8       |   16-bit constant construction
       +------+------+------+------+------+
 J     |  op  |L|          imm11          |   jump / jump-and-link
       +------+------+------+------+------+
 Y     |  op  |  rd  | rs1  |     fn6     |   system escape
       +------+------+------+------+------+
```

Notes that make the decoder cheap:

* `rs1` is always `instr[8:6]` and `rs2`/`rd` are always `instr[11:9]`, so the
  register file address muxes are trivial.
* Every immediate is **sign-extended**, in every format, with no exceptions. The
  only per-format difference is the *scale*: branch and jump immediates count
  halfwords (instructions), `lw`/`sw` immediates count 16-bit words, everything
  else counts ones.
* `0x0000` decodes as `add x0, x0, x0`, i.e. a canonical `nop`.

---

## 3. Opcode map

| `op` | Mnemonic group | Format | Instructions |
|---|---|---|---|
| `0x0` | `ALU` | R | `add` `sub` `and` `or` `xor` `slt` `sltu` `nor` |
| `0x1` | `ALX` | R | `sll` `srl` `sra` `mul`\* `mulh`\* `mulhu`\* |
| `0x2` | `ADDI` | I | `addi` |
| `0x3` | `ANDI` | I | `andi` |
| `0x4` | `ORI` | I | `ori` |
| `0x5` | `SLTI` | I | `slti` |
| `0x6` | `SHFI` | F | `slli` `srli` `srai` |
| `0x7` | `LI` | M | `li` `lhi` |
| `0x8` | `LW` | I | `lw` |
| `0x9` | `SW` | S | `sw` |
| `0xA` | `LB` | I | `lb` |
| `0xB` | `SB` | S | `sb` |
| `0xC` | `BEQ` | B | `beq` |
| `0xD` | `BNE` | B | `bne` |
| `0xE` | `JAL` | J | `j` `jal` |
| `0xF` | `SYS` | Y | `jalr` `ecall` `ebreak` `halt` |

\* `mul`, `mulh` and `mulhu` form the optional **M extension**. An
implementation without it raises an illegal-instruction fault, which lets the
same core be synthesised with or without a hardware multiplier (`MUL_ENABLE` in
the reference RTL).

### 3.1 `op = 0x0` — ALU, register-register

`fn` selects the operation; `rd = f(rs1, rs2)`.

| `fn` | Mnemonic | Operation |
|---|---|---|
| `0` | `add rd, rs1, rs2` | `rd = rs1 + rs2` |
| `1` | `sub rd, rs1, rs2` | `rd = rs1 - rs2` |
| `2` | `and rd, rs1, rs2` | `rd = rs1 & rs2` |
| `3` | `or rd, rs1, rs2` | `rd = rs1 \| rs2` |
| `4` | `xor rd, rs1, rs2` | `rd = rs1 ^ rs2` |
| `5` | `slt rd, rs1, rs2` | `rd = (rs1 <ₛ rs2) ? 1 : 0` |
| `6` | `sltu rd, rs1, rs2` | `rd = (rs1 <ᵤ rs2) ? 1 : 0` |
| `7` | `nor rd, rs1, rs2` | `rd = ~(rs1 \| rs2)` |

`nor` earns its slot by giving a one-instruction `not rd, rs` (`nor rd, rs, x0`),
which the immediate opcodes cannot: `andi`/`ori` sign-extend, so a 16-bit
`0xFFFF` mask is reachable but a `0x00FF` mask is not.

### 3.2 `op = 0x1` — shifts and multiply, register-register

| `fn` | Mnemonic | Operation |
|---|---|---|
| `0` | `sll rd, rs1, rs2` | `rd = rs1 << (rs2 & 15)` |
| `1` | `srl rd, rs1, rs2` | `rd = rs1 >>ᵤ (rs2 & 15)` (logical) |
| `2` | `sra rd, rs1, rs2` | `rd = rs1 >>ₛ (rs2 & 15)` (arithmetic) |
| `3` | `mul rd, rs1, rs2` | `rd = low16(rs1 × rs2)` — M extension |
| `4` | `mulh rd, rs1, rs2` | `rd = high16(sext(rs1) × sext(rs2))` — M extension |
| `5` | `mulhu rd, rs1, rs2` | `rd = high16(zext(rs1) × zext(rs2))` — M extension |
| `6`, `7` | — | reserved, illegal |

Only the low four bits of the shift amount are used, so shift counts never need
masking in software.

`mulh` is what makes the fixed-point work this project started from a
one-instruction affair: the legacy picoMIPS multiplied Q-format operands and
kept the high half of the product, which here is exactly `mulh`.

### 3.3 `op = 0x2`–`0x5` — ALU, register-immediate

`imm6` is sign-extended to 16 bits: range −32…+31.

| `op` | Mnemonic | Operation |
|---|---|---|
| `0x2` | `addi rd, rs1, imm` | `rd = rs1 + sext(imm6)` |
| `0x3` | `andi rd, rs1, imm` | `rd = rs1 & sext(imm6)` |
| `0x4` | `ori rd, rs1, imm` | `rd = rs1 \| sext(imm6)` |
| `0x5` | `slti rd, rs1, imm` | `rd = (rs1 <ₛ sext(imm6)) ? 1 : 0` |

`xori` and `sltiu` are not encoded; the assembler provides them as macros
(§5). `mv rd, rs` is `addi rd, rs, 0`.

### 3.4 `op = 0x6` — shift-immediate (F-type)

`fn2 = instr[5:4]`, `shamt = instr[3:0]`. A 4-bit shift amount covers every
useful shift of a 16-bit word exactly, which is why this format exists.

| `fn2` | Mnemonic | Operation |
|---|---|---|
| `0` | `slli rd, rs1, shamt` | `rd = rs1 << shamt` |
| `1` | `srli rd, rs1, shamt` | `rd = rs1 >>ᵤ shamt` |
| `2` | `srai rd, rs1, shamt` | `rd = rs1 >>ₛ shamt` |
| `3` | — | reserved, illegal |

### 3.5 `op = 0x7` — constant construction (M-type)

`h = instr[8]`, `imm8 = instr[7:0]`.

| `h` | Mnemonic | Operation |
|---|---|---|
| `0` | `li rd, imm8` | `rd = sext(imm8)` |
| `1` | `lhi rd, imm8` | `rd = (imm8 << 8) \| (rd & 0x00FF)` |

This pair is the one place where PRISM-16 deviates sharply from RISC-V's
`lui`/`addi` idiom, and it is a strict improvement at this word size: `lhi`
*replaces* the high byte instead of adding to it, so

```asm
li  a0, 0x34        # a0 = 0xFF34 (sign-extended, high byte is garbage)
lhi a0, 0x12        # a0 = 0x1234 (high byte overwritten, exact)
```

reaches **any** 16-bit constant in two instructions with no carry correction and
no range analysis in the assembler. `li rd, imm` with a constant in −128…127 is
a single instruction. `lhi` reads `rd`, which is the only instruction in the ISA
where the destination register is also a source.

### 3.6 `op = 0x8`–`0xB` — loads and stores

| `op` | Mnemonic | Effective address | Operation |
|---|---|---|---|
| `0x8` | `lw rd, off(rs1)` | `rs1 + sext(imm6)×2` | `rd = mem16[ea]` |
| `0x9` | `sw rs2, off(rs1)` | `rs1 + sext(imm6)×2` | `mem16[ea] = rs2` |
| `0xA` | `lb rd, off(rs1)` | `rs1 + sext(imm6)` | `rd = sext(mem8[ea])` |
| `0xB` | `sb rs2, off(rs1)` | `rs1 + sext(imm6)` | `mem8[ea] = rs2[7:0]` |

Word offsets are **scaled by two**, so `lw`/`sw` reach −64…+62 bytes from the
base register — twice the reach of an unscaled 6-bit offset, and exactly the
representable set of aligned offsets. Assembly is written in bytes (`lw a0,
8(sp)`); the assembler rejects odd offsets and out-of-range ones.

Byte offsets are unscaled, reaching −32…+31 bytes.

`lbu` is a macro (`lb`, `slli 8`, `srli 8`).

### 3.7 `op = 0xC`, `0xD` — conditional branches

| `op` | Mnemonic | Operation |
|---|---|---|
| `0xC` | `beq rs1, rs2, label` | if `rs1 == rs2` then `pc = pc + sext(imm6)×2` |
| `0xD` | `bne rs1, rs2, label` | if `rs1 != rs2` then `pc = pc + sext(imm6)×2` |

The offset is relative to the address **of the branch itself** (as in RISC-V) and
is counted in instructions: −32…+31 instructions.

PRISM-16 encodes only equality branches. Ordered comparisons are built from
`slt`/`sltu` plus `bne`, which the assembler does for you:

```asm
blt a0, a1, label   ->   slt t1, a0, a1
                         bne t1, x0, label
```

Two instructions instead of one, in exchange for four freed opcodes and a branch
unit that is a single 16-bit equality comparator instead of a signed/unsigned
magnitude comparator. In compiled code, ordered branches usually follow a
comparison the compiler needed to materialise anyway.

### 3.8 `op = 0xE` — jumps (J-type)

`L = instr[11]`, `imm11 = instr[10:0]`, sign-extended and scaled by 2:
−1024…+1023 instructions from the jump.

| `L` | Mnemonic | Operation |
|---|---|---|
| `0` | `j label` | `pc = pc + sext(imm11)×2` |
| `1` | `jal label` | `ra = pc + 2; pc = pc + sext(imm11)×2` |

`jal` always links to `ra` (`x1`); there is no `rd` field to spend bits on. That
is the whole reason a 16-bit instruction can still hold a ±2 KiB displacement.

### 3.9 `op = 0xF` — system escape (Y-type)

`fn6 = instr[5:0]` selects an operation with up to two register operands and no
immediate. This is the ISA's extension hatch: everything rare goes here so the
15 opcodes above stay dense.

| `fn6` | Mnemonic | Operation |
|---|---|---|
| `0x00` | `jalr rd, rs1` | `t = rs1; rd = pc + 2; pc = t & ~1` |
| `0x01` | `ecall` | environment call (§6.2) |
| `0x02` | `ebreak` | breakpoint: trap to the debugger, or halt |
| `0x03` | `halt` | stop fetching; `a0` is the exit status |
| other | — | reserved, illegal |

`ret` is `jalr x0, ra`; an indirect call is `jalr ra, rs1`. Reading `pc + 2` into
`rd` before writing `pc` means `jalr ra, ra` is a well-defined
"call through the return address".

---

## 4. Instruction reference by encoding

Complete table, for implementers. `-` means the field is ignored (and must be
written as zero for forward compatibility).

| Instruction | `15:12` | `11:9` | `8:6` | `5:3` | `2:0` |
|---|---|---|---|---|---|
| `add rd, rs1, rs2` | `0000` | rd | rs1 | rs2 | `000` |
| `sub rd, rs1, rs2` | `0000` | rd | rs1 | rs2 | `001` |
| `and rd, rs1, rs2` | `0000` | rd | rs1 | rs2 | `010` |
| `or rd, rs1, rs2` | `0000` | rd | rs1 | rs2 | `011` |
| `xor rd, rs1, rs2` | `0000` | rd | rs1 | rs2 | `100` |
| `slt rd, rs1, rs2` | `0000` | rd | rs1 | rs2 | `101` |
| `sltu rd, rs1, rs2` | `0000` | rd | rs1 | rs2 | `110` |
| `nor rd, rs1, rs2` | `0000` | rd | rs1 | rs2 | `111` |
| `sll rd, rs1, rs2` | `0001` | rd | rs1 | rs2 | `000` |
| `srl rd, rs1, rs2` | `0001` | rd | rs1 | rs2 | `001` |
| `sra rd, rs1, rs2` | `0001` | rd | rs1 | rs2 | `010` |
| `mul rd, rs1, rs2` | `0001` | rd | rs1 | rs2 | `011` |
| `mulh rd, rs1, rs2` | `0001` | rd | rs1 | rs2 | `100` |
| `mulhu rd, rs1, rs2` | `0001` | rd | rs1 | rs2 | `101` |
| `addi rd, rs1, imm6` | `0010` | rd | rs1 | imm6 ||
| `andi rd, rs1, imm6` | `0011` | rd | rs1 | imm6 ||
| `ori rd, rs1, imm6` | `0100` | rd | rs1 | imm6 ||
| `slti rd, rs1, imm6` | `0101` | rd | rs1 | imm6 ||
| `slli rd, rs1, shamt` | `0110` | rd | rs1 | `00`+shamt ||
| `srli rd, rs1, shamt` | `0110` | rd | rs1 | `01`+shamt ||
| `srai rd, rs1, shamt` | `0110` | rd | rs1 | `10`+shamt ||
| `li rd, imm8` | `0111` | rd | `0`+imm8 |||
| `lhi rd, imm8` | `0111` | rd | `1`+imm8 |||
| `lw rd, off(rs1)` | `1000` | rd | rs1 | off/2 ||
| `sw rs2, off(rs1)` | `1001` | rs2 | rs1 | off/2 ||
| `lb rd, off(rs1)` | `1010` | rd | rs1 | off ||
| `sb rs2, off(rs1)` | `1011` | rs2 | rs1 | off ||
| `beq rs1, rs2, off` | `1100` | rs2 | rs1 | off/2 ||
| `bne rs1, rs2, off` | `1101` | rs2 | rs1 | off/2 ||
| `j off` | `1110` | `0`+off/2 ||||
| `jal off` | `1110` | `1`+off/2 ||||
| `jalr rd, rs1` | `1111` | rd | rs1 | `000000` ||
| `ecall` | `1111` | `-` | `-` | `000001` ||
| `ebreak` | `1111` | `-` | `-` | `000010` ||
| `halt` | `1111` | `-` | `-` | `000011` ||

Thirty instructions, of which three are an optional extension.

---

## 5. Assembler macros (pseudo-instructions)

These are not encodings; they are expansions the assembler performs.

**`t1` is the assembler temporary.** Most macros touch only the registers named
in the source, but the ones marked † below need a scratch register and use `t1`
for it. A value in `t1` must therefore be treated as dead across any of them,
exactly as `$at` works on MIPS. The assembler cannot check this for you: it does
not know which of your registers are live. When in doubt, keep long-lived values
in `s0` (callee-saved) or spill them.

| Macro | Expansion |
|---|---|
| `nop` | `add x0, x0, x0` |
| `mv rd, rs` | `addi rd, rs, 0` |
| `not rd, rs` | `nor rd, rs, x0` |
| `neg rd, rs` | `sub rd, x0, rs` |
| `li rd, imm16` | `li rd, lo8` (+ `lhi rd, hi8` when the value does not fit in 8 signed bits) |
| `la rd, symbol` | `li`/`lhi` pair for the symbol's address |
| `ret` | `jalr x0, ra` |
| `jr rs` | `jalr x0, rs` |
| `call symbol` † | `jal symbol`, or `la t1, symbol` + `jalr ra, t1` when out of reach |
| `beqz rs, label` | `beq rs, x0, label` |
| `bnez rs, label` | `bne rs, x0, label` |
| `blt rs1, rs2, label` † | `slt t1, rs1, rs2` + `bne t1, x0, label` |
| `bge rs1, rs2, label` † | `slt t1, rs1, rs2` + `beq t1, x0, label` |
| `bgt rs1, rs2, label` † | `blt rs2, rs1, label` |
| `ble rs1, rs2, label` † | `bge rs2, rs1, label` |
| `bltu`/`bgeu`/`bgtu`/`bleu` † | as above with `sltu` |
| `xori rd, rs, imm` † | `li t1, imm` + `xor rd, rs, t1` |
| `sltiu rd, rs, imm` † | `li t1, imm` + `sltu rd, rs, t1` |
| `lbu rd, off(rs)` | `lb rd, off(rs)` + `slli rd, rd, 8` + `srli rd, rd, 8` |
| `push rs` | `addi sp, sp, -2` + `sw rs, 0(sp)` |
| `pop rd` | `lw rd, 0(sp)` + `addi sp, sp, 2` |

**Long branches.** A `beq`/`bne` whose target is farther than ±32 instructions is
automatically rewritten as an inverted short branch over a `j`:

```asm
beq a0, a1, far   ->   bne a0, a1, .Lskip
                       j   far
                  .Lskip:
```

This needs no scratch register and extends conditional branch reach to ±1 KiWord.
Beyond that the assembler reports an error rather than silently falling back on a
register: a branch is the one place where doing so cannot be hidden behind the
`t1` convention, because the condition is already using the registers in play.

**Long calls.** `call` has the opposite trade-off — it is already allowed to
clobber `t1`, so when the target is beyond the ±2 KiB reach of `jal` it relaxes
into `la t1, symbol` + `jalr ra, t1` instead of failing. This is what lets the
Pebble compiler emit `call` without tracking code size.

Relaxation runs to a fixed point: growing one call or branch can push another out
of range, so the assembler repeats the layout pass until nothing changes.

---

## 6. Environment interface

### 6.1 Memory-mapped I/O

The reference SoC (`hw/prism16/prism16_soc.sv`) and the emulator agree on this
map. All registers are 16 bits and word-aligned.

| Address | Name | Access | Meaning |
|---|---|---|---|
| `0xFF00` | `LED` | read/write | LED outputs; reads return the last value written |
| `0xFF02` | `SW` | read | switch/button inputs |
| `0xFF04` | `UART` | write | transmit `value[7:0]` as a character |
| `0xFF04` | `UART` | read | bit 0 = transmitter ready |
| `0xFF06` | `CYCLE_LO` | read | low 16 bits of the cycle counter |
| `0xFF08` | `CYCLE_HI` | read | high 16 bits of the cycle counter |
| `0xFF0A` | `HEX` | read/write | seven-segment display value (hex) |

Writes to unmapped MMIO addresses are dropped; reads return 0.

**The cycle counter counts cycles, not instructions.** It is a free-running 32-bit
counter that starts at reset, and it is the only register in the map whose value
depends on the implementation rather than the architecture. That makes it the one
place where a reference emulator cannot get away with an approximation: a program
that times itself must see the same numbers in simulation as on hardware, so the
emulator models the reference core's timing instead of reporting its instruction
count. For the core in `hw/prism16` that timing is exactly two cycles per
instruction — a load's third cycle is the next instruction's fetch, which
overlaps it — so an instruction executes with the counter reading `2n + 1`, where
`n` counts the instructions retired before it. `examples/pebble/bench.peb` reads
the counter and is checked under `make cosim`, which is what keeps the two honest.

`CYCLE_LO` and `CYCLE_HI` are separate reads and are therefore not atomic. A
program that cares about the boundary should read `HI`, `LO`, `HI` and retry if
the two `HI` values differ.

### 6.2 `ecall`

`ecall` is defined by the environment, not the architecture. The reference
emulator implements a tiny host interface with the call number in `a0` and the
argument in `a1`:

| `a0` | Call | Effect |
|---|---|---|
| `0` | `exit(a1)` | stop the machine with exit status `a1` |
| `1` | `putchar(a1)` | write `a1[7:0]` to the host's standard output |
| `2` | `getchar()` | read a byte into `a0`, or −1 at end of input |

The reference *hardware* has no host, so it treats `ecall` exactly like `halt`.
Portable programs that want to run on both should use the `UART` MMIO register
for output and `halt` to stop; the Pebble runtime does.

---

## 7. Faults

PRISM-16 v1.0 has no privileged mode, no trap vectors and no interrupts. Three
conditions are architecturally defined as **faults**, and a fault stops the
machine and reports the faulting `pc`:

1. **Illegal instruction** — a reserved opcode/`fn` combination, or an M-extension
   instruction on an implementation without the extension.
2. **Misaligned word access** — `lw`/`sw` with an odd effective address.
3. **Misaligned jump** — impossible with the defined encodings, since every
   target is scaled by 2, but `jalr` masks bit 0 of the target rather than
   faulting.

The reference emulator exits non-zero and prints the fault; the reference RTL
raises the `fault` output and freezes. Anything a debugger would like to see
(`pc`, the instruction word, the register file) is preserved.

---

## 8. Worked example

`gcd`, iteratively, as a leaf function under the ABI of §9:

```asm
# int gcd(int a, int b)   a -> a0, b -> a1, result -> a0
gcd:
        beqz    a1, .done           # while (b != 0)
.loop:
        # t0 = a % b, by repeated subtraction of the largest shifted b
        mv      t0, a0
.mod:
        blt     t0, a1, .modded     # slt t1, t0, a1 ; bne t1, x0, .modded
        sub     t0, t0, a1
        j       .mod
.modded:
        mv      a0, a1
        mv      a1, t0
        bnez    a1, .loop
.done:
        ret
```

The `blt` and `ret` lines are macros; everything else is a single 16-bit word.

---

## 9. Procedure call standard

The toolchain's ABI, used by the Pebble compiler and expected by the runtime:

* **Arguments** are pushed on the stack right to left, so `arg0` is at the lowest
  address. The caller removes them after the call. (Registers `a0`/`a1` are named
  for arguments and the compiler is free to use them, but the portable
  convention with only eight registers is a stack ABI.)
* **Return value** in `a0`.
* **`ra`** holds the return address; a non-leaf function must save it.
* **`sp`** is always even and points at the lowest occupied stack byte. The stack
  grows down.
* **`s0`** is the frame pointer and is callee-saved. `sp` is callee-saved.
  `a0`, `a1`, `t0`, `t1` and `ra` are caller-saved.
* A standard frame, after the prologue, looks like:

```
    higher addresses
    ...
    arg1                <- s0 + 6
    arg0                <- s0 + 4
    saved ra            <- s0 + 2
    saved s0            <- s0        (s0 points here)
    local 0             <- s0 - 2
    local 1             <- s0 - 4
    ...                 <- sp
    lower addresses
```

Prologue and epilogue:

```asm
f:      addi    sp, sp, -4
        sw      ra, 2(sp)
        sw      s0, 0(sp)
        mv      s0, sp
        addi    sp, sp, -FRAME      # locals
        ...
        mv      sp, s0
        lw      ra, 2(sp)
        lw      s0, 0(sp)
        addi    sp, sp, 4
        ret
```

---

## 10. Design notes and trade-offs

Things that were considered and rejected, recorded so the next person does not
have to re-derive them:

* **Ordered branches (`blt`, `bge`) as real instructions.** They cost four
  opcodes (signed/unsigned × two directions) or a `fn` field that would shrink
  the branch displacement to ±8 instructions. Synthesising them from `slt` costs
  one extra instruction on a path that is rarely the bottleneck in this class of
  machine.
* **`lui`-style constants.** With a 16-bit word, "load upper immediate" plus
  "add lower immediate" needs the upper field to be 8 bits and the lower field to
  be 8 bits, and an I-type `imm6` cannot provide 8. Making the second
  instruction *overwrite* the high byte (`lhi`) instead of adding to it removes
  the carry problem entirely.
* **Unscaled load/store offsets.** A 6-bit byte offset reaches ±32 bytes, i.e. 16
  words — too small for realistic stack frames, and half the offsets are illegal
  anyway because they are odd. Scaling `lw`/`sw` by 2 doubles the reach at zero
  hardware cost (a wire shift).
* **A `rd` field on `jal`.** Every call in practice links to `ra`. Spending three
  bits on it would have cut the jump displacement by a factor of eight.
* **Byte-addressed vs word-addressed memory.** Word addressing would have freed
  the scaling trick and the alignment fault, but makes `char` arrays and strings
  painful — and a compiler that cannot do strings is not much of a compiler.
* **Condition flags.** A flags register is cheap in gates and expensive in
  everything else: it serialises instruction scheduling, it has to be saved and
  restored, and it turns every ALU operation into a two-destination write.
  Compare-into-a-register keeps the machine stateless between instructions.
* **16 registers instead of 8.** Four-bit register fields would leave 4 bits for
  R-type `fn`+opcode, which does not fit a 16-bit instruction with three
  operands. Eight registers plus a stack ABI is the price of a 16-bit encoding.

---

## 11. Version history

| Version | Change |
|---|---|
| 1.0 | Initial specification: 35 instructions, 8 formats, optional M extension |
