// Package emu is the reference PRISM-16 interpreter. It is the golden model for
// the RTL: `make -C hw/prism16 cosim` runs the same image through both and
// compares the final architectural state and console output.
package emu

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/PeteXC/picoMIPS-for-DE0-CV/tools/prism/asm"
	"github.com/PeteXC/picoMIPS-for-DE0-CV/tools/prism/isa"
)

// MemSize is the whole PRISM-16 address space.
const MemSize = 1 << 16

// Machine is a PRISM-16 core plus the reference SoC's I/O devices.
type Machine struct {
	Regs [isa.NumRegs]uint16
	PC   uint16
	Mem  []byte

	Steps   uint64 // instructions retired
	Halted  bool
	Exit    uint16
	Fault   string // set (with Halted) when the machine faulted
	FaultPC uint16

	// Devices
	LED      uint16
	Hex      uint16
	Switches uint16

	// Configuration
	MulEnabled bool      // M extension present
	MaxSteps   uint64    // 0 means unlimited
	Stdout     io.Writer // UART transmit and ecall putchar
	Stdin      io.Reader // ecall getchar
	Trace      io.Writer // one line per instruction when non-nil

	stdin *bufio.Reader
}

// New returns a machine with the reference configuration: M extension present,
// stack pointer at the top of RAM, PC at the reset vector.
func New() *Machine {
	m := &Machine{
		Mem:        make([]byte, MemSize),
		MulEnabled: true,
		MaxSteps:   10_000_000,
	}
	m.PC = isa.ResetPC
	m.Regs[isa.RegSP] = isa.StackTop
	return m
}

// LoadImage places an assembled image in memory.
func (m *Machine) LoadImage(img *asm.Image) {
	m.LoadWords(img.CodeBase, img.Code)
	m.LoadWords(img.DataBase, img.Data)
	m.PC = img.Entry
}

// LoadWords writes 16-bit words little-endian starting at base.
func (m *Machine) LoadWords(base uint16, words []uint16) {
	addr := int(base)
	for _, w := range words {
		if addr+1 >= MemSize {
			return
		}
		m.Mem[addr] = byte(w)
		m.Mem[addr+1] = byte(w >> 8)
		addr += 2
	}
}

func (m *Machine) fault(format string, args ...any) {
	if m.Fault == "" {
		m.Fault = fmt.Sprintf(format, args...)
		m.FaultPC = m.PC
	}
	m.Halted = true
}

func (m *Machine) readWord(addr uint16) uint16 {
	return uint16(m.Mem[addr]) | uint16(m.Mem[uint16(addr+1)])<<8
}

func (m *Machine) writeWord(addr, v uint16) {
	m.Mem[addr] = byte(v)
	m.Mem[uint16(addr+1)] = byte(v >> 8)
}

// load16 reads a 16-bit datum, honouring the MMIO window.
func (m *Machine) load16(addr uint16) uint16 {
	if addr >= isa.MMIOBase {
		return m.mmioRead(addr)
	}
	return m.readWord(addr)
}

func (m *Machine) store16(addr, v uint16) {
	if addr >= isa.MMIOBase {
		m.mmioWrite(addr, v)
		return
	}
	m.writeWord(addr, v)
}

func (m *Machine) load8(addr uint16) uint16 {
	if addr >= isa.MMIOBase {
		return m.mmioRead(addr & ^uint16(1)) & 0xFF
	}
	return uint16(m.Mem[addr])
}

func (m *Machine) store8(addr uint16, v uint16) {
	if addr >= isa.MMIOBase {
		// Byte access to a device register updates the addressed half.
		reg := addr & ^uint16(1)
		cur := m.mmioRead(reg)
		if addr&1 == 0 {
			cur = cur&0xFF00 | v&0xFF
		} else {
			cur = cur&0x00FF | (v&0xFF)<<8
		}
		m.mmioWrite(reg, cur)
		return
	}
	m.Mem[addr] = byte(v)
}

func (m *Machine) reg(i uint8) uint16 {
	if i == isa.RegZero {
		return 0
	}
	return m.Regs[i]
}

func (m *Machine) setReg(i uint8, v uint16) {
	if i != isa.RegZero {
		m.Regs[i] = v
	}
}

// Step executes one instruction. It returns false once the machine has halted.
func (m *Machine) Step() bool {
	if m.Halted {
		return false
	}
	pc := m.PC
	word := m.readWord(pc)
	in, err := isa.Decode(word)
	if err != nil {
		m.fault("illegal instruction 0x%04X at 0x%04X", word, pc)
		return false
	}
	if in.Op.Ext == "M" && !m.MulEnabled {
		m.fault("%s at 0x%04X requires the M extension", in.Op.Name, pc)
		return false
	}

	next := pc + isa.InstBytes
	a := m.reg(in.Rs1)
	b := m.reg(in.Rs2)

	switch in.Op.Name {
	case "add":
		m.setReg(in.Rd, a+b)
	case "sub":
		m.setReg(in.Rd, a-b)
	case "and":
		m.setReg(in.Rd, a&b)
	case "or":
		m.setReg(in.Rd, a|b)
	case "xor":
		m.setReg(in.Rd, a^b)
	case "slt":
		m.setReg(in.Rd, boolWord(int16(a) < int16(b)))
	case "sltu":
		m.setReg(in.Rd, boolWord(a < b))
	case "nor":
		m.setReg(in.Rd, ^(a | b))
	case "sll":
		m.setReg(in.Rd, a<<(b&isa.ShamtMask))
	case "srl":
		m.setReg(in.Rd, a>>(b&isa.ShamtMask))
	case "sra":
		m.setReg(in.Rd, uint16(int16(a)>>(b&isa.ShamtMask)))
	case "mul":
		m.setReg(in.Rd, uint16(int32(int16(a))*int32(int16(b))))
	case "mulh":
		m.setReg(in.Rd, uint16((int32(int16(a))*int32(int16(b)))>>16))
	case "mulhu":
		m.setReg(in.Rd, uint16((uint32(a)*uint32(b))>>16))

	case "addi":
		m.setReg(in.Rd, a+uint16(in.Imm))
	case "andi":
		m.setReg(in.Rd, a&uint16(in.Imm))
	case "ori":
		m.setReg(in.Rd, a|uint16(in.Imm))
	case "slti":
		m.setReg(in.Rd, boolWord(int16(a) < int16(in.Imm)))

	case "slli":
		m.setReg(in.Rd, a<<uint(in.Imm))
	case "srli":
		m.setReg(in.Rd, a>>uint(in.Imm))
	case "srai":
		m.setReg(in.Rd, uint16(int16(a)>>uint(in.Imm)))

	case "li":
		m.setReg(in.Rd, uint16(in.Imm))
	case "lhi":
		m.setReg(in.Rd, uint16(in.Imm)<<8|m.reg(in.Rd)&0x00FF)

	case "lw":
		addr := a + uint16(in.Imm)
		if addr&1 != 0 {
			m.fault("misaligned lw from 0x%04X at 0x%04X", addr, pc)
			return false
		}
		m.setReg(in.Rd, m.load16(addr))
	case "sw":
		addr := a + uint16(in.Imm)
		if addr&1 != 0 {
			m.fault("misaligned sw to 0x%04X at 0x%04X", addr, pc)
			return false
		}
		m.store16(addr, b)
	case "lb":
		v := m.load8(a + uint16(in.Imm))
		m.setReg(in.Rd, uint16(int16(int8(v))))
	case "sb":
		m.store8(a+uint16(in.Imm), b)

	case "beq":
		if a == b {
			next = in.Target(pc)
		}
	case "bne":
		if a != b {
			next = in.Target(pc)
		}

	case "j":
		next = in.Target(pc)
	case "jal":
		m.setReg(isa.RegRA, pc+isa.InstBytes)
		next = in.Target(pc)
	case "jalr":
		target := a & ^uint16(1)
		m.setReg(in.Rd, pc+isa.InstBytes)
		next = target

	case "ecall":
		m.ecall()
	case "ebreak":
		m.Halted = true
		m.Exit = m.reg(isa.RegA0)
	case "halt":
		m.Halted = true
		m.Exit = m.reg(isa.RegA0)

	default:
		m.fault("unimplemented instruction %q at 0x%04X", in.Op.Name, pc)
		return false
	}

	if m.Trace != nil {
		m.traceLine(pc, word, in)
	}
	m.PC = next
	m.Steps++
	if m.MaxSteps > 0 && m.Steps >= m.MaxSteps && !m.Halted {
		m.fault("step limit of %d instructions exceeded (infinite loop?)", m.MaxSteps)
	}
	return !m.Halted
}

func (m *Machine) traceLine(pc, word uint16, in isa.Inst) {
	var regs strings.Builder
	for i := 1; i < isa.NumRegs; i++ {
		fmt.Fprintf(&regs, " %s=%04X", isa.ABINames[i], m.Regs[i])
	}
	fmt.Fprintf(m.Trace, "%04X  %04X  %-20s |%s\n", pc, word, in.Text(pc), regs.String())
}

func (m *Machine) ecall() {
	switch m.reg(isa.RegA0) {
	case isa.SysExit:
		m.Halted = true
		m.Exit = m.reg(isa.RegA1)
	case isa.SysPutchar:
		m.putchar(byte(m.reg(isa.RegA1)))
	case isa.SysGetchar:
		m.setReg(isa.RegA0, m.getchar())
	default:
		m.fault("unknown ecall %d at 0x%04X", m.reg(isa.RegA0), m.PC)
	}
}

func (m *Machine) putchar(c byte) {
	if m.Stdout != nil {
		m.Stdout.Write([]byte{c})
	}
}

func (m *Machine) getchar() uint16 {
	if m.Stdin == nil {
		return 0xFFFF
	}
	if m.stdin == nil {
		m.stdin = bufio.NewReader(m.Stdin)
	}
	c, err := m.stdin.ReadByte()
	if err != nil {
		return 0xFFFF
	}
	return uint16(c)
}

// Run executes until the machine halts or faults.
func (m *Machine) Run() error {
	for m.Step() {
	}
	if m.Fault != "" {
		return fmt.Errorf("fault: %s", m.Fault)
	}
	return nil
}

func boolWord(b bool) uint16 {
	if b {
		return 1
	}
	return 0
}
