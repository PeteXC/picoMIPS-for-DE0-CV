package asm

import (
	"fmt"
	"strings"
	"testing"

	"github.com/PeteXC/picoMIPS-for-DE0-CV/tools/prism/isa"
)

func assemble(t *testing.T, src string) *Image {
	t.Helper()
	img, err := Assemble(src, Options{Filename: "test.s"})
	if err != nil {
		t.Fatalf("assemble failed: %v\nsource:\n%s", err, src)
	}
	return img
}

// disasm renders the image's code words, for readable assertions.
func disasm(t *testing.T, img *Image) []string {
	t.Helper()
	out := make([]string, 0, len(img.Code))
	for i, w := range img.Code {
		in, err := isa.Decode(w)
		if err != nil {
			t.Fatalf("word %d (0x%04X) does not decode: %v", i, w, err)
		}
		out = append(out, in.Text(img.CodeBase+uint16(i*2)))
	}
	return out
}

func TestBasicInstructions(t *testing.T) {
	img := assemble(t, `
		add  a0, a1, t0
		addi sp, sp, -8
		lw   a0, 4(sp)
		sw   a1, -2(s0)
		halt
	`)
	want := []string{
		"add a0, a1, t0",
		"addi sp, sp, -8",
		"lw a0, 4(sp)",
		"sw a1, -2(s0)",
		"halt",
	}
	got := disasm(t, img)
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLabelsAndBranches(t *testing.T) {
	img := assemble(t, `
	loop:
		addi a0, a0, -1
		bne  a0, zero, loop
		j    loop
		halt
	`)
	// bne is at 0x0002 and targets 0x0000, so the displacement is -2.
	in, err := isa.Decode(img.Code[1])
	if err != nil {
		t.Fatal(err)
	}
	if in.Op.Name != "bne" || in.Imm != -2 {
		t.Errorf("bne encoded with imm %d, want -2", in.Imm)
	}
	if in.Target(2) != 0 {
		t.Errorf("bne target = 0x%04X, want 0x0000", in.Target(2))
	}
	if got := disasm(t, img)[2]; got != "j 0x0000" {
		t.Errorf("jump rendered as %q", got)
	}
}

func TestMacroExpansions(t *testing.T) {
	cases := []struct {
		src  string
		want []string
	}{
		{"nop", []string{"add zero, zero, zero"}},
		{"mv a0, a1", []string{"addi a0, a1, 0"}},
		{"not a0, a1", []string{"nor a0, a1, zero"}},
		{"neg a0, a1", []string{"sub a0, zero, a1"}},
		{"ret", []string{"jalr zero, ra"}},
		{"jr t0", []string{"jalr zero, t0"}},
		{"li a0, 5", []string{"li a0, 5"}},
		{"li a0, -128", []string{"li a0, -128"}},
		{"li a0, 0x1234", []string{"li a0, 52", "lhi a0, 0x12"}},
		{"li a0, 0xFFFF", []string{"li a0, -1", "lhi a0, 0xFF"}},
		{"push ra", []string{"addi sp, sp, -2", "sw ra, 0(sp)"}},
		{"pop ra", []string{"lw ra, 0(sp)", "addi sp, sp, 2"}},
		{"snez a0, a1", []string{"sltu a0, zero, a1"}},
		{"lbu a0, 1(t0)", []string{"lb a0, 1(t0)", "slli a0, a0, 8", "srli a0, a0, 8"}},
		{"xori a0, a1, 3", []string{"li t1, 3", "xor a0, a1, t1"}},
	}
	for _, c := range cases {
		img := assemble(t, c.src)
		got := disasm(t, img)
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%q expanded to %q, want %q", c.src, got, c.want)
		}
	}
}

func TestOrderedBranchMacros(t *testing.T) {
	img := assemble(t, `
	target:
		blt  a0, a1, target
		bge  a0, a1, target
		bgt  a0, a1, target
		bleu a0, a1, target
	`)
	got := disasm(t, img)
	want := []string{
		"slt t1, a0, a1", "bne t1, zero, 0x0000",
		"slt t1, a0, a1", "beq t1, zero, 0x0000",
		"slt t1, a1, a0", "bne t1, zero, 0x0000",
		"sltu t1, a1, a0", "beq t1, zero, 0x0000",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestLongBranchRelaxation(t *testing.T) {
	// A branch over more than 31 instructions must relax to an inverted branch
	// plus a jump, without disturbing anything else.
	var b strings.Builder
	b.WriteString("\tbeq a0, a1, far\n")
	for i := 0; i < 40; i++ {
		b.WriteString("\tnop\n")
	}
	b.WriteString("far:\n\thalt\n")

	img := assemble(t, b.String())
	got := disasm(t, img)
	if len(got) != 1+1+40+1 {
		t.Fatalf("expected 43 words (relaxed branch is 2), got %d: %v", len(got), got[:3])
	}
	if got[0] != "bne a0, a1, 0x0004" || got[1] != "j 0x0054" {
		t.Errorf("relaxed branch is %q, %q", got[0], got[1])
	}
	if img.Symbols["far"] != 0x54 {
		t.Errorf("far = 0x%04X, want 0x0054", img.Symbols["far"])
	}
}

func TestBackwardLongBranch(t *testing.T) {
	var b strings.Builder
	b.WriteString("back:\n")
	for i := 0; i < 40; i++ {
		b.WriteString("\tnop\n")
	}
	b.WriteString("\tbne a0, a1, back\n\thalt\n")
	img := assemble(t, b.String())
	got := disasm(t, img)
	if got[40] != "beq a0, a1, 0x0054" || got[41] != "j 0x0000" {
		t.Errorf("backward relaxation produced %q, %q", got[40], got[41])
	}
}

func TestDataDirectives(t *testing.T) {
	img := assemble(t, `
		.text
		la   a0, msg
		lw   a1, 0(a0)
		halt
		.data
	msg:
		.word 0x1234, -1
	count:
		.byte 1, 2, 3
		.align 2
	buf:
		.space 8
	str:
		.asciz "hi"
	`)
	if got := img.Symbols["msg"]; got != isa.DataBase {
		t.Errorf("msg = 0x%04X, want 0x%04X", got, isa.DataBase)
	}
	if got := img.Symbols["count"]; got != isa.DataBase+4 {
		t.Errorf("count = 0x%04X, want 0x%04X", got, isa.DataBase+4)
	}
	if got := img.Symbols["buf"]; got != isa.DataBase+8 {
		t.Errorf("buf = 0x%04X, want 0x%04X", got, isa.DataBase+8)
	}
	if got := img.Symbols["str"]; got != isa.DataBase+16 {
		t.Errorf("str = 0x%04X, want 0x%04X", got, isa.DataBase+16)
	}
	if img.Data[0] != 0x1234 || img.Data[1] != 0xFFFF {
		t.Errorf(".word emitted %04X %04X", img.Data[0], img.Data[1])
	}
	if img.Data[2] != 0x0201 || img.Data[3]&0xFF != 3 {
		t.Errorf(".byte packing wrong: %04X %04X", img.Data[2], img.Data[3])
	}
	if img.Data[8] != uint16('h')|uint16('i')<<8 || img.Data[9] != 0 {
		t.Errorf(".asciz emitted %04X %04X", img.Data[8], img.Data[9])
	}
	// la must materialise the full 16-bit address in two instructions.
	if got := disasm(t, img); got[0] != "li a0, 0" || got[1] != "lhi a0, 0x80" {
		t.Errorf("la expanded to %q, %q", got[0], got[1])
	}
}

func TestRodataFollowsText(t *testing.T) {
	img := assemble(t, `
		.text
		la a0, table
		halt
		.rodata
	table:
		.word 1, 2, 3
	`)
	// Three instructions of text (la is two words) plus halt = 8 bytes.
	if got := img.Symbols["table"]; got != 0x0006 {
		t.Errorf("table = 0x%04X, want 0x0006", got)
	}
	if len(img.Code) != 3+3 {
		t.Errorf("code has %d words, want 6", len(img.Code))
	}
	if img.Code[3] != 1 || img.Code[5] != 3 {
		t.Errorf("rodata words: %v", img.Code[3:])
	}
}

func TestExpressionsAndConstants(t *testing.T) {
	img := assemble(t, `
		.equ BASE, 0x8000
		SIZE = 4 * 2
		li a0, BASE + SIZE
		li a1, (1 << 3) | 1
		li t0, 'A'
		li t1, ~0
		halt
	`)
	got := disasm(t, img)
	want := []string{
		"li a0, 8", "lhi a0, 0x80",
		"li a1, 9",
		"li t0, 65",
		"li t1, -1",
		"halt",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestHereSymbol(t *testing.T) {
	img := assemble(t, `
		nop
		li a0, $
		halt
	`)
	// $ is the address of the statement: 2.
	if got := disasm(t, img)[1]; got != "li a0, 2" {
		t.Errorf("$ rendered %q", got)
	}
}

func TestErrors(t *testing.T) {
	cases := []struct {
		src  string
		want string
	}{
		{"addi a0, a1, 64", "out of range"},
		{"lw a0, 3(sp)", "not a multiple of 2"},
		{"frobnicate a0", "unknown instruction"},
		{"add a0, a1", "takes 3 operand"},
		{"add a0, a1, 5", "must be a register"},
		{"j nowhere", "unresolved"},
		{"loop: nop\nloop: nop", "redefined"},
		{"slli a0, a0, 16", "out of range"},
		{".data\nadd a0, a1, t0", "must be in .text"},
		{".word 0x10000", "does not fit"},
		{"li a0, 0x10000", "does not fit in 16 bits"},
	}
	for _, c := range cases {
		_, err := Assemble(c.src, Options{Filename: "t.s"})
		if err == nil {
			t.Errorf("%q assembled without error, expected %q", c.src, c.want)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q gave error %q, want it to mention %q", c.src, err, c.want)
		}
	}
}

func TestUnresolvedSymbolIsReported(t *testing.T) {
	_, err := Assemble("li a0, missing\nhalt\n", Options{})
	if err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("expected an unresolved-symbol error, got %v", err)
	}
}

func TestCommentsAndSyntaxVariants(t *testing.T) {
	img := assemble(t, `
		# hash comment
		; semicolon comment
		// slash comment
		add a0, a1, t0   # trailing
		add x3, x4, x5   ; register numbers work too
	`)
	if len(img.Code) != 2 || img.Code[0] != img.Code[1] {
		t.Errorf("x-names and ABI names should encode identically: %v", img.Code)
	}
}

func TestListingAndHex(t *testing.T) {
	img, err := Assemble("start:\n\tli a0, 1\n\thalt\n", Options{Listing: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(img.Listing, "li a0, 1") {
		t.Errorf("listing missing instruction text:\n%s", img.Listing)
	}
	var b strings.Builder
	if err := WriteHex(&b, img.Code); err != nil {
		t.Fatal(err)
	}
	if b.String() != "7601\nF003\n" {
		t.Errorf("hex output = %q", b.String())
	}
	back, err := ParseHex(b.String())
	if err != nil {
		t.Fatal(err)
	}
	if len(back) != 2 || back[0] != img.Code[0] {
		t.Errorf("ParseHex round-trip failed: %v", back)
	}
}

func TestConvergenceOnDenseBranches(t *testing.T) {
	// Nested long branches force several relaxation passes: each one that grows
	// pushes the next target further away.
	var b strings.Builder
	for i := 0; i < 8; i++ {
		fmt.Fprintf(&b, "\tbeq a0, a1, L%d\n", i)
	}
	for i := 0; i < 8; i++ {
		for j := 0; j < 6; j++ {
			b.WriteString("\tnop\n")
		}
		fmt.Fprintf(&b, "L%d:\n", i)
	}
	b.WriteString("\thalt\n")
	img := assemble(t, b.String())
	for i, w := range img.Code {
		if _, err := isa.Decode(w); err != nil {
			t.Fatalf("word %d: %v", i, err)
		}
	}
	// Every branch must still land exactly on its label.
	for i := 0; i < 8; i++ {
		name := fmt.Sprintf("L%d", i)
		if _, ok := img.Symbols[name]; !ok {
			t.Fatalf("label %s missing", name)
		}
	}
}

// The .sym file annotates a disassembly, so it must hold addresses only. A .equ
// constant whose value collides with a code address would otherwise label that
// address with a name that has nothing to do with it.
func TestSymbolFileHoldsLabelsNotConstants(t *testing.T) {
	img := assemble(t, `
		.equ COUNT, 14
	start:
		li   a0, COUNT
	loop:
		addi a0, a0, -1
		bne  a0, zero, loop
		halt
	`)
	if _, ok := img.Symbols["COUNT"]; !ok {
		t.Error("COUNT should be in the symbol table, expressions can name it")
	}
	if _, ok := img.Labels["COUNT"]; ok {
		t.Error("COUNT is a constant, not an address, and must not be in the label table")
	}
	for _, name := range []string{"start", "loop"} {
		if _, ok := img.Labels[name]; !ok {
			t.Errorf("label %s missing from the label table", name)
		}
	}

	var b strings.Builder
	if err := WriteSymbols(&b, img); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "COUNT") {
		t.Errorf("the symbol file names a constant:\n%s", b.String())
	}
}
