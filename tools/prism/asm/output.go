package asm

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/PeteXC/picoMIPS-for-DE0-CV/tools/prism/isa"
)

// WriteHex writes words in the format $readmemh expects: one 16-bit value per
// line, most significant nibble first, no addresses.
func WriteHex(w io.Writer, words []uint16) error {
	bw := bufio.NewWriter(w)
	for _, v := range words {
		if _, err := fmt.Fprintf(bw, "%04X\n", v); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// WriteBin writes words as little-endian bytes.
func WriteBin(w io.Writer, words []uint16) error {
	bw := bufio.NewWriter(w)
	for _, v := range words {
		if err := bw.WriteByte(byte(v)); err != nil {
			return err
		}
		if err := bw.WriteByte(byte(v >> 8)); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// WriteSymbols writes the label table, sorted by address.
//
// Labels only, not .equ constants: the file's purpose is to annotate a
// disassembly, and a constant whose value happens to collide with a code address
// would label that address with a name that has nothing to do with it.
func WriteSymbols(w io.Writer, im *Image) error {
	bw := bufio.NewWriter(w)
	for _, name := range im.SortedLabels() {
		if _, err := fmt.Fprintf(bw, "%04X %s\n", im.Labels[name], name); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// Summary describes the assembled image in one short block, for tool output.
func (im *Image) Summary() string {
	var b strings.Builder
	fmt.Fprintf(&b, "code  0x%04X..0x%04X  %d words (%d bytes)\n",
		im.CodeBase, im.CodeBase+uint16(len(im.Code)*2), len(im.Code), len(im.Code)*2)
	if len(im.Data) > 0 {
		fmt.Fprintf(&b, "data  0x%04X..0x%04X  %d words (%d bytes)\n",
			im.DataBase, im.DataBase+uint16(len(im.Data)*2), len(im.Data), len(im.Data)*2)
	}
	fmt.Fprintf(&b, "entry 0x%04X, %d symbols", im.Entry, len(im.Symbols))
	return b.String()
}

// ParseHex reads a $readmemh-style file back into words, ignoring comments and
// blank lines. It is the inverse of WriteHex and is used by the emulator to run
// images produced for the RTL.
func ParseHex(src string) ([]uint16, error) {
	var out []uint16
	for i, line := range strings.Split(src, "\n") {
		text := line
		for _, marker := range []string{"//", "#", ";"} {
			if idx := strings.Index(text, marker); idx >= 0 {
				text = text[:idx]
			}
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		for _, field := range strings.Fields(text) {
			var v uint32
			if _, err := fmt.Sscanf(field, "%x", &v); err != nil {
				return nil, fmt.Errorf("line %d: bad hex word %q", i+1, field)
			}
			if v > 0xFFFF {
				return nil, fmt.Errorf("line %d: %q does not fit in %d bits", i+1, field, isa.WordBits)
			}
			out = append(out, uint16(v))
		}
	}
	return out, nil
}
