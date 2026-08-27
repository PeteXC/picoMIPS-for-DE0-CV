package isa

import (
	"fmt"
	"strings"
)

// Inst is a decoded instruction. Immediates are stored in their *scaled*
// (architectural) units: byte offsets for memory operands, byte displacements
// for branches and jumps, plain values otherwise.
type Inst struct {
	Op  *Op
	Rd  uint8
	Rs1 uint8
	Rs2 uint8
	Imm int
	Raw uint16
}

// ErrIllegal reports an instruction word that does not decode.
type ErrIllegal struct {
	Word   uint16
	Reason string
}

func (e *ErrIllegal) Error() string {
	return fmt.Sprintf("illegal instruction 0x%04X: %s", e.Word, e.Reason)
}

func fieldOK(v uint8) bool { return int(v) < NumRegs }

// Encode assembles a decoded instruction into its 16-bit word. Immediates are
// given in architectural units, so a branch Imm is a byte displacement from the
// branch itself and an lw Imm is a byte offset.
func Encode(in Inst) (uint16, error) {
	o := in.Op
	if o == nil {
		return 0, fmt.Errorf("encode: nil op")
	}
	for _, r := range []uint8{in.Rd, in.Rs1, in.Rs2} {
		if !fieldOK(r) {
			return 0, fmt.Errorf("encode %s: register x%d out of range", o.Name, r)
		}
	}
	var immField uint16
	if o.HasImm() {
		s := *o.Imm
		if !s.Fits(in.Imm) {
			lo, hi := s.Range()
			if in.Imm%s.Scale != 0 {
				return 0, fmt.Errorf("encode %s: immediate %d is not a multiple of %d", o.Name, in.Imm, s.Scale)
			}
			return 0, fmt.Errorf("encode %s: immediate %d out of range [%d,%d]", o.Name, in.Imm, lo, hi)
		}
		immField = uint16(in.Imm/s.Scale) & uint16((1<<s.Bits)-1)
	}

	w := o.Opcode << 12
	switch o.Format {
	case FormatR:
		w |= uint16(in.Rd)<<9 | uint16(in.Rs1)<<6 | uint16(in.Rs2)<<3 | (o.Fn & 0x7)
	case FormatI:
		w |= uint16(in.Rd)<<9 | uint16(in.Rs1)<<6 | immField
	case FormatS, FormatB:
		w |= uint16(in.Rs2)<<9 | uint16(in.Rs1)<<6 | immField
	case FormatF:
		w |= uint16(in.Rd)<<9 | uint16(in.Rs1)<<6 | (o.Fn&0x3)<<4 | (immField & 0xF)
	case FormatM:
		w |= uint16(in.Rd)<<9 | (o.Fn&0x1)<<8 | (immField & 0xFF)
	case FormatJ:
		w |= (o.Fn&0x1)<<11 | (immField & 0x7FF)
	case FormatY:
		w |= uint16(in.Rd)<<9 | uint16(in.Rs1)<<6 | (o.Fn & 0x3F)
	default:
		return 0, fmt.Errorf("encode %s: unknown format", o.Name)
	}
	return w, nil
}

// MustEncode is Encode for callers that have already validated their operands.
func MustEncode(in Inst) uint16 {
	w, err := Encode(in)
	if err != nil {
		panic(err)
	}
	return w
}

// signExtend sign-extends the low `bits` bits of v.
func signExtend(v uint16, bits int) int {
	shift := uint(WordBits - bits)
	return int(int16(v<<shift) >> shift)
}

// decodeTable maps (opcode, secondary function) to an instruction. The
// secondary key is 0 for opcodes with a single instruction.
var decodeTable = func() map[uint32]*Op {
	m := make(map[uint32]*Op, len(Ops))
	for _, o := range Ops {
		key := uint32(o.Opcode)<<8 | uint32(o.Fn)
		m[key] = o
	}
	return m
}()

// Decode disassembles one instruction word into its fields.
func Decode(w uint16) (Inst, error) {
	opcode := w >> 12
	var fn uint16
	switch opcode {
	case OpALU, OpALX:
		fn = w & 0x7
	case OpSHFI:
		fn = (w >> 4) & 0x3
	case OpLI:
		fn = (w >> 8) & 0x1
	case OpJAL:
		fn = (w >> 11) & 0x1
	case OpSYS:
		fn = w & 0x3F
	}
	o, ok := decodeTable[uint32(opcode)<<8|uint32(fn)]
	if !ok {
		return Inst{Raw: w}, &ErrIllegal{Word: w, Reason: fmt.Sprintf("reserved op=0x%X fn=0x%02X", opcode, fn)}
	}

	in := Inst{Op: o, Raw: w}
	switch o.Format {
	case FormatR:
		in.Rd = uint8((w >> 9) & 0x7)
		in.Rs1 = uint8((w >> 6) & 0x7)
		in.Rs2 = uint8((w >> 3) & 0x7)
	case FormatI:
		in.Rd = uint8((w >> 9) & 0x7)
		in.Rs1 = uint8((w >> 6) & 0x7)
		in.Imm = signExtend(w&0x3F, 6) * o.Imm.Scale
	case FormatS, FormatB:
		in.Rs2 = uint8((w >> 9) & 0x7)
		in.Rs1 = uint8((w >> 6) & 0x7)
		in.Imm = signExtend(w&0x3F, 6) * o.Imm.Scale
	case FormatF:
		in.Rd = uint8((w >> 9) & 0x7)
		in.Rs1 = uint8((w >> 6) & 0x7)
		in.Imm = int(w & 0xF)
	case FormatM:
		in.Rd = uint8((w >> 9) & 0x7)
		in.Imm = signExtend(w&0xFF, 8)
	case FormatJ:
		in.Imm = signExtend(w&0x7FF, 11) * o.Imm.Scale
	case FormatY:
		in.Rd = uint8((w >> 9) & 0x7)
		in.Rs1 = uint8((w >> 6) & 0x7)
	}
	return in, nil
}

// Target returns the absolute branch or jump target of a pc-relative
// instruction placed at address pc.
func (in Inst) Target(pc uint16) uint16 {
	return uint16(int(pc) + in.Imm)
}

// Text renders the instruction in assembly syntax. Branch and jump targets are
// printed as absolute addresses, using pc as the reference point.
func (in Inst) Text(pc uint16) string {
	if in.Op == nil {
		return fmt.Sprintf(".word 0x%04X", in.Raw)
	}
	var args []string
	for _, a := range in.Op.Args {
		switch a {
		case ArgRd:
			args = append(args, RegName(in.Rd))
		case ArgRs1:
			args = append(args, RegName(in.Rs1))
		case ArgRs2:
			args = append(args, RegName(in.Rs2))
		case ArgMemRef:
			args = append(args, fmt.Sprintf("%d(%s)", in.Imm, RegName(in.Rs1)))
		case ArgImm:
			if in.Op.Imm.PCRel {
				args = append(args, fmt.Sprintf("0x%04X", in.Target(pc)))
			} else if in.Op.Name == "lhi" {
				args = append(args, fmt.Sprintf("0x%02X", uint8(in.Imm)))
			} else {
				args = append(args, fmt.Sprintf("%d", in.Imm))
			}
		}
	}
	if len(args) == 0 {
		return in.Op.Name
	}
	return in.Op.Name + " " + strings.Join(args, ", ")
}
