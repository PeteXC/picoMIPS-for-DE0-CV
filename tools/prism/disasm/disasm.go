// Package disasm renders PRISM-16 machine code as annotated assembly.
package disasm

import (
	"fmt"
	"strings"

	"github.com/PeteXC/picoMIPS-for-DE0-CV/tools/prism/isa"
)

// Options controls the rendering.
type Options struct {
	Base    uint16            // address of the first word
	Symbols map[uint16]string // labels to print, keyed by address
	// Words shows the raw instruction word alongside the mnemonic.
	Words bool
}

// Text disassembles words into a listing. Undecodable words are shown as
// `.word`, so a data region embedded in code does not stop the listing.
func Text(words []uint16, opts Options) string {
	var b strings.Builder
	for i, w := range words {
		addr := opts.Base + uint16(i*isa.InstBytes)
		if name, ok := opts.Symbols[addr]; ok {
			fmt.Fprintf(&b, "\n%s:\n", name)
		}
		text := ""
		if in, err := isa.Decode(w); err == nil {
			text = in.Text(addr)
			if in.Op.Imm != nil && in.Op.Imm.PCRel {
				if name, ok := opts.Symbols[in.Target(addr)]; ok {
					text = trimLastArg(text) + name
				}
			}
		} else {
			text = fmt.Sprintf(".word 0x%04X", w)
		}
		if opts.Words {
			fmt.Fprintf(&b, "%04X:  %04X  %s\n", addr, w, text)
		} else {
			fmt.Fprintf(&b, "%04X:  %s\n", addr, text)
		}
	}
	return b.String()
}

// trimLastArg drops the final operand of a rendered instruction, keeping the
// separator, so a numeric branch target can be replaced by a label.
func trimLastArg(text string) string {
	if i := strings.LastIndex(text, ", "); i >= 0 {
		return text[:i+2]
	}
	if i := strings.Index(text, " "); i >= 0 {
		return text[:i+1]
	}
	return text + " "
}

// SymbolsByAddress inverts an assembler symbol table for use in Options.
func SymbolsByAddress(symbols map[string]uint16) map[uint16]string {
	out := make(map[uint16]string, len(symbols))
	for name, addr := range symbols {
		// Prefer the shortest name at an address, which is usually the
		// function label rather than a compiler-generated one.
		if old, ok := out[addr]; !ok || len(name) < len(old) {
			out[addr] = name
		}
	}
	return out
}
