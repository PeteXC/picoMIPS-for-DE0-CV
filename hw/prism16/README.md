# PRISM-16 hardware

A multicycle implementation of the whole [PRISM-16](../../docs/prism16-isa.md)
instruction set, plus the reference SoC the emulator is defined against and an
FPGA wrapper for the DE-series boards.

```
make rtl-test    # the self-checking testbenches
make cosim       # every example program, RTL against the Go emulator
```

## Layout

| Path | Contents |
|---|---|
| `prism16_isa.svh` | opcodes, register numbers, the memory map — **generated**, see below |
| `prism16_decode.sv` | instruction word to control signals |
| `prism16_alu.sv` | arithmetic, logic, shifts and the optional multiplier |
| `prism16_regfile.sv` | eight registers, `x0` hardwired, `sp` reset to `0xC000` |
| `prism16_core.sv` | the state machine tying those together |
| `prism16_memory.sv` | dual-port instruction memory, byte-enabled data memory |
| `prism16_soc.sv` | core, memories, address decode and the MMIO devices |
| `prism16_fpga_top.sv` | board wiring: clock divider, keys, switches, LEDs, seven-segment |
| `tb/` | self-checking testbenches and the co-simulation harness |

## The generated header

`prism16_isa.svh` is produced from the Go instruction table by
`prism isa -emit-sv`, and `make test` fails if the committed copy is stale. This
is the mechanism that stops the classic problem where an assembler and a decoder
each have their own copy of the encoding and one of them is quietly wrong. There
is one table; the hardware and the toolchain are both derived from it.

Do not edit the header by hand. Change `tools/prism/isa/isa.go` and run
`make isa-header`.

## The core

Two cycles per instruction, with no pipeline visible to the programmer — no delay
slots, no interlocks, no forwarding, because there is nothing to forward across.

```
    FETCH : present pc to the instruction memory
    EXEC  : decode, compute, branch, write back, start any data access
    LOAD  : capture the load result and write it back
    STOP  : halted or faulted; nothing is fetched until reset
```

The one interesting decision is that `LOAD` returns to `EXEC` rather than
`FETCH`. The program counter is updated during `EXEC`, so the instruction memory
is already presenting the *next* instruction while the load data is in flight,
and re-fetching it would waste a cycle. A load therefore occupies three cycles but
the instruction after it occupies one, and the cost works out to exactly two
cycles per instruction whatever the mix. That is why every example in this
repository reports 2.00 CPI, and it is what lets the emulator model the cycle
counter with a multiply instead of a timing table.

Memories are synchronous-read because that is what an FPGA block RAM is. The
state machine is built around that one-cycle latency rather than pretending it
away with a combinational read that would not synthesise into block RAM.

Two things in the core exist purely so that the hardware and the emulator report
identical state, and both look like mistakes if you do not know why:

- The decoder points read port 2 at `a0` for `halt`, `ecall` and `ebreak`, so the
  core can latch the exit status from a register field the encoding does not
  actually contain.
- `pc` advances past a `halt` before the machine stops, because the emulator's
  `pc` has advanced by the time it notices it has halted.

## The SoC

Address decoding follows the ISA's memory map: below `0x8000` is the instruction
memory, which loads can read, since a single address space is what makes string
and table constants live in the code image; `0x8000` upwards is data memory;
`0xFF00` upwards is devices. Because every read source is registered, the read
mux selects on the region captured when the address was issued rather than the
region of whatever address happens to be on the bus a cycle later.

The devices are the ones in
[§6.1 of the ISA document](../../docs/prism16-isa.md#61-memory-mapped-io): LED and
seven-segment registers, a switch input, a write-only UART, and the 32-bit cycle
counter.

## Testbenches

`make rtl-test` runs `tb/tb_prism16_alu.sv`, `tb/tb_prism16_regfile.sv` and
`tb/tb_prism16_core.sv`. They are directed and self-checking: they compare against
expected values and fail loudly, rather than leaving a human to read waveforms.

`tb/tb_prism16_cosim.sv` is the important one. It runs an assembled image and
writes the final architectural state in exactly the format `prism run
-dump-state` produces, so `scripts/cosim.sh` can compare the two with `diff`.
Every example program in the repository goes through both, and when they disagree
the diff names the register or memory word that differs. That check is what makes
this RTL and the Go emulator one design rather than two implementations that are
each self-consistent.

## Synthesis

`prism16_fpga_top.sv` targets the boards this project has always used: `KEY[0]`
is an active-low reset, `SW` drives the switch register, `LEDR[7:0]` mirrors the
LED register with `LEDR[9:8]` reporting fault and halt, and `HEX0..3` show the
`HEX` register. The core runs from a divided clock so LED activity is visible to a
human.

The program is baked in through `IMEM_INIT`/`DMEM_INIT`, which `$readmemh`
resolves against the tool's working directory — for Quartus that is the project
directory, `synthesis/`, hence the leading `../` in the defaults. Build an image
first:

```
make build/peb/primes.hex
```

`make rtl-test` compiles this module even though no testbench instantiates it,
because otherwise nothing would notice if the board wiring stopped elaborating.
