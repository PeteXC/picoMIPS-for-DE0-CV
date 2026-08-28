package emu

import (
	"fmt"
	"io"

	"github.com/PeteXC/picoMIPS-for-DE0-CV/tools/prism/isa"
)

// CyclesPerInstruction is the reference core's throughput. The multicycle
// implementation in hw/prism16 spends one cycle fetching and one executing, and
// a load's extra cycle is paid back by the following instruction, whose fetch
// overlapped it (see prism16_core.sv). So the cost is exactly two cycles per
// instruction, whatever the mix.
const CyclesPerInstruction = 2

// Cycles is the value the reference hardware's cycle counter holds while the
// current instruction executes.
//
// The counter has to be modelled rather than approximated by the instruction
// count: a program that reads it would otherwise get a different answer from the
// emulator than from the RTL, and CYCLE_LO is the one architectural register
// whose value is a timing property. The +1 is because the counter starts running
// during the first instruction's fetch, which happens while reset is still
// asserted, so the first instruction executes with the counter reading 1.
func (m *Machine) Cycles() uint64 {
	return CyclesPerInstruction*m.Steps + 1
}

// mmioRead implements the device registers of docs/prism16-isa.md §6.1.
func (m *Machine) mmioRead(addr uint16) uint16 {
	switch addr {
	case isa.MMIOLED:
		return m.LED
	case isa.MMIOSwitch:
		return m.Switches
	case isa.MMIOUart:
		return 1 // transmitter always ready
	case isa.MMIOCycleL:
		return uint16(m.Cycles())
	case isa.MMIOCycleH:
		return uint16(m.Cycles() >> 16)
	case isa.MMIOHex:
		return m.Hex
	}
	return 0
}

func (m *Machine) mmioWrite(addr, v uint16) {
	switch addr {
	case isa.MMIOLED:
		m.LED = v
	case isa.MMIOUart:
		m.putchar(byte(v))
	case isa.MMIOHex:
		m.Hex = v
	}
	// Writes elsewhere in the window, including read-only registers, are dropped.
}

// DumpState writes the architectural state in the format the RTL testbench also
// produces, so the two can be compared byte for byte. dataWords selects how many
// words of the data region to include.
//
// Hex digits are lower case because Icarus Verilog prints %X in lower case and
// the whole point of this format is that a plain diff of the two files is the
// equivalence check.
func (m *Machine) DumpState(w io.Writer, dataWords int) error {
	faulted := 0
	if m.Fault != "" {
		faulted = 1
	}
	if _, err := fmt.Fprintf(w, "pc %04x\n", m.PC); err != nil {
		return err
	}
	fmt.Fprintf(w, "halted %d\n", boolWord(m.Halted))
	fmt.Fprintf(w, "fault %d\n", faulted)
	fmt.Fprintf(w, "exit %04x\n", m.Exit)
	for i := 0; i < isa.NumRegs; i++ {
		fmt.Fprintf(w, "x%d %04x\n", i, m.Regs[i])
	}
	fmt.Fprintf(w, "led %04x\n", m.LED)
	fmt.Fprintf(w, "hex %04x\n", m.Hex)
	for i := 0; i < dataWords; i++ {
		addr := int(isa.DataBase) + i*2
		if addr+1 >= MemSize {
			break
		}
		fmt.Fprintf(w, "m%04x %04x\n", addr&0xFFFF, m.readWord(uint16(addr)))
	}
	return nil
}
