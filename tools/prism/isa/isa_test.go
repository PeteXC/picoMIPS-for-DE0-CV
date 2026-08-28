package isa

import (
	"fmt"
	"testing"
)

// The size and shape of the instruction set are quoted in docs/prism16-isa.md
// and in the README, and prose does not fail a build when it goes stale. If this
// test fails because an instruction or a format was deliberately added, update
// those two documents rather than just the numbers here.
func TestInstructionSetSizeMatchesTheDocumentation(t *testing.T) {
	const (
		wantTotal    = 35 // §11: "35 instructions, 8 formats"
		wantOptional = 3  // §3: mul, mulh, mulhu form the M extension
		wantFormats  = 8  // §2: R, I, S, B, F, M, J, Y
	)
	if len(Ops) != wantTotal {
		t.Errorf("the instruction table has %d entries, the specification says %d", len(Ops), wantTotal)
	}
	optional := 0
	formats := map[Format]bool{}
	for _, o := range Ops {
		if o.Ext != "" {
			optional++
		}
		formats[o.Format] = true
	}
	if optional != wantOptional {
		t.Errorf("%d instructions are in an extension, the specification says %d", optional, wantOptional)
	}
	if len(formats) != wantFormats {
		t.Errorf("%d encoding formats are in use, the specification says %d", len(formats), wantFormats)
	}
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	cases := []Inst{
		{Op: MustLookup("add"), Rd: 3, Rs1: 4, Rs2: 5},
		{Op: MustLookup("nor"), Rd: 7, Rs1: 0, Rs2: 1},
		{Op: MustLookup("mulh"), Rd: 1, Rs1: 2, Rs2: 3},
		{Op: MustLookup("addi"), Rd: 2, Rs1: 2, Imm: -32},
		{Op: MustLookup("addi"), Rd: 2, Rs1: 2, Imm: 31},
		{Op: MustLookup("andi"), Rd: 5, Rs1: 6, Imm: -1},
		{Op: MustLookup("slti"), Rd: 5, Rs1: 6, Imm: 7},
		{Op: MustLookup("slli"), Rd: 3, Rs1: 3, Imm: 15},
		{Op: MustLookup("srai"), Rd: 3, Rs1: 3, Imm: 1},
		{Op: MustLookup("li"), Rd: 3, Imm: -128},
		{Op: MustLookup("li"), Rd: 3, Imm: 127},
		{Op: MustLookup("lhi"), Rd: 3, Imm: -1},
		{Op: MustLookup("lw"), Rd: 3, Rs1: 2, Imm: -64},
		{Op: MustLookup("lw"), Rd: 3, Rs1: 2, Imm: 62},
		{Op: MustLookup("sw"), Rs2: 4, Rs1: 2, Imm: 8},
		{Op: MustLookup("lb"), Rd: 3, Rs1: 5, Imm: -32},
		{Op: MustLookup("sb"), Rs2: 3, Rs1: 5, Imm: 31},
		{Op: MustLookup("beq"), Rs1: 3, Rs2: 4, Imm: -64},
		{Op: MustLookup("bne"), Rs1: 3, Rs2: 0, Imm: 62},
		{Op: MustLookup("j"), Imm: -2048},
		{Op: MustLookup("jal"), Imm: 2046},
		{Op: MustLookup("jalr"), Rd: 0, Rs1: 1},
		{Op: MustLookup("ecall")},
		{Op: MustLookup("halt")},
	}
	for _, want := range cases {
		w, err := Encode(want)
		if err != nil {
			t.Errorf("Encode(%s) failed: %v", want.Op.Name, err)
			continue
		}
		got, err := Decode(w)
		if err != nil {
			t.Errorf("Decode(0x%04X) from %s failed: %v", w, want.Op.Name, err)
			continue
		}
		if got.Op != want.Op {
			t.Errorf("0x%04X decoded as %q, want %q", w, got.Op.Name, want.Op.Name)
			continue
		}
		if got.Imm != want.Imm {
			t.Errorf("%s: imm round-trip got %d, want %d (word 0x%04X)", want.Op.Name, got.Imm, want.Imm, w)
		}
		for _, f := range []struct {
			name      string
			got, want uint8
		}{{"rd", got.Rd, want.Rd}, {"rs1", got.Rs1, want.Rs1}, {"rs2", got.Rs2, want.Rs2}} {
			// Fields not present in a format decode as zero; only compare the
			// ones the format actually carries.
			if f.want != 0 && f.got != f.want {
				t.Errorf("%s: %s got x%d, want x%d", want.Op.Name, f.name, f.got, f.want)
			}
		}
	}
}

func TestNopIsAllZeros(t *testing.T) {
	w := MustEncode(Inst{Op: MustLookup("add")})
	if w != 0 {
		t.Fatalf("add x0, x0, x0 encoded as 0x%04X, want 0x0000", w)
	}
	in, err := Decode(0)
	if err != nil || in.Op.Name != "add" {
		t.Fatalf("0x0000 should decode as the canonical nop, got %v (%v)", in, err)
	}
}

func TestKnownEncodings(t *testing.T) {
	// Hand-checked words, so a refactor cannot silently renumber the ISA.
	cases := []struct {
		text string
		in   Inst
		want uint16
	}{
		{"add a0, a1, t0", Inst{Op: MustLookup("add"), Rd: 3, Rs1: 4, Rs2: 5}, 0x0728},
		{"sub sp, sp, ra", Inst{Op: MustLookup("sub"), Rd: 2, Rs1: 2, Rs2: 1}, 0x0489},
		{"addi sp, sp, -4", Inst{Op: MustLookup("addi"), Rd: 2, Rs1: 2, Imm: -4}, 0x24BC},
		{"li a0, 1", Inst{Op: MustLookup("li"), Rd: 3, Imm: 1}, 0x7601},
		{"lhi a0, 0x12", Inst{Op: MustLookup("lhi"), Rd: 3, Imm: 0x12}, 0x7712},
		{"lw a0, 4(sp)", Inst{Op: MustLookup("lw"), Rd: 3, Rs1: 2, Imm: 4}, 0x8682},
		{"sw ra, 2(sp)", Inst{Op: MustLookup("sw"), Rs2: 1, Rs1: 2, Imm: 2}, 0x9281},
		{"halt", Inst{Op: MustLookup("halt")}, 0xF003},
		{"ret == jalr zero, ra", Inst{Op: MustLookup("jalr"), Rd: 0, Rs1: 1}, 0xF040},
	}
	for _, c := range cases {
		got, err := Encode(c.in)
		if err != nil {
			t.Errorf("%s: %v", c.text, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s encoded as 0x%04X, want 0x%04X", c.text, got, c.want)
		}
	}
}

func TestDecodeRejectsReserved(t *testing.T) {
	reserved := []uint16{
		0x1006, // op=ALX fn=6
		0x1007, // op=ALX fn=7
		0x6030, // op=SHFI fn2=3
		0xF03F, // op=SYS fn6=0x3F
	}
	for _, w := range reserved {
		if in, err := Decode(w); err == nil {
			t.Errorf("0x%04X decoded as %q, want illegal instruction", w, in.Op.Name)
		}
	}
}

func TestEveryOpcodeSlotIsUsed(t *testing.T) {
	seen := map[uint16]bool{}
	for _, o := range Ops {
		seen[o.Opcode] = true
	}
	for op := uint16(0); op < 16; op++ {
		if !seen[op] {
			t.Errorf("opcode 0x%X is unassigned; the map in docs/prism16-isa.md claims all 16 are used", op)
		}
	}
}

func TestRegisterAliases(t *testing.T) {
	for i, name := range ABINames {
		if got, ok := LookupRegister(name); !ok || got != i {
			t.Errorf("LookupRegister(%q) = %d, %v; want %d", name, got, ok, i)
		}
		if got, ok := LookupRegister(fmt.Sprintf("x%d", i)); !ok || got != i {
			t.Errorf("LookupRegister(x%d) = %d, %v", i, got, ok)
		}
	}
	if got, ok := LookupRegister("fp"); !ok || got != RegS0 {
		t.Errorf("fp should alias s0, got %d %v", got, ok)
	}
	if _, ok := LookupRegister("x8"); ok {
		t.Error("x8 should not resolve: PRISM-16 has eight registers")
	}
}

func TestImmediateRanges(t *testing.T) {
	cases := []struct {
		op     string
		lo, hi int
		scale  int
	}{
		{"addi", -32, 31, 1},
		{"lw", -64, 62, 2},
		{"lb", -32, 31, 1},
		{"beq", -64, 62, 2},
		{"j", -2048, 2046, 2},
		{"li", -128, 127, 1},
		{"slli", 0, 15, 1},
	}
	for _, c := range cases {
		s := MustLookup(c.op).Imm
		lo, hi := s.Range()
		if lo != c.lo || hi != c.hi || s.Scale != c.scale {
			t.Errorf("%s range = [%d,%d] scale %d, want [%d,%d] scale %d",
				c.op, lo, hi, s.Scale, c.lo, c.hi, c.scale)
		}
		if s.Scale == 2 && s.Fits(1) {
			t.Errorf("%s should reject odd offsets", c.op)
		}
		if s.Fits(hi + c.scale) {
			t.Errorf("%s should reject %d", c.op, hi+c.scale)
		}
	}
}

func TestTextRendering(t *testing.T) {
	cases := []struct {
		word uint16
		pc   uint16
		want string
	}{
		{0x0728, 0, "add a0, a1, t0"},
		{0x8682, 0, "lw a0, 4(sp)"},
		{0x9281, 0, "sw ra, 2(sp)"},
		{0xF003, 0, "halt"},
		{0xF040, 0, "jalr zero, ra"},
	}
	for _, c := range cases {
		in, err := Decode(c.word)
		if err != nil {
			t.Errorf("0x%04X: %v", c.word, err)
			continue
		}
		if got := in.Text(c.pc); got != c.want {
			t.Errorf("0x%04X rendered %q, want %q", c.word, got, c.want)
		}
	}
}
