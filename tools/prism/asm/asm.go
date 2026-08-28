// Package asm implements the PRISM-16 assembler: a two-pass (relaxing)
// assembler with labels, expressions, data directives and the
// pseudo-instruction set described in docs/prism16-isa.md §5.
package asm

import (
	"fmt"
	"sort"
	"strings"

	"github.com/PeteXC/picoMIPS-for-DE0-CV/tools/prism/isa"
)

// Section identifiers. `.text` and `.rodata` land in the instruction memory
// region (both are read-only at run time); `.data` lands in RAM.
const (
	secText = iota
	secRodata
	secData
	numSections
)

var sectionNames = [numSections]string{".text", ".rodata", ".data"}

// Image is an assembled program.
type Image struct {
	// Code holds the text and rodata sections, as 16-bit words starting at
	// CodeBase. Data holds the writable data section, starting at DataBase.
	Code     []uint16
	Data     []uint16
	CodeBase uint16
	DataBase uint16
	Entry    uint16

	// Symbols is every name an expression could use, including .equ constants;
	// Labels is the subset that names an address.
	Symbols map[string]uint16
	Labels  map[string]uint16
	Listing string

	// TextEnd is the first address after the code (i.e. where rodata starts if
	// there is any), useful for reporting.
	TextEnd  uint16
	DataSize int
}

// Options control assembly.
type Options struct {
	// Filename is used in diagnostics only.
	Filename string
	// CodeBase and DataBase override the default memory layout.
	CodeBase uint16
	DataBase uint16
	// AllowMulExt permits the optional M-extension instructions (default true).
	DenyMulExt bool
	// Listing requests a human-readable listing in Image.Listing.
	Listing bool
}

type stmtKind int

const (
	stLabel stmtKind = iota
	stInstr
	stData    // .word/.byte/.ascii/.asciz
	stSpace   // .space
	stAlign   // .align
	stOrg     // .org
	stSection // .text/.data/.rodata
	stEqu     // .equ / name = expr
)

type operandKind int

const (
	opReg operandKind = iota
	opExpr
	opMem // offset(base)
)

type operand struct {
	kind operandKind
	reg  uint8 // register, or base register of a memory reference
	off  node  // expression, or offset of a memory reference (nil means 0)
	text string
}

type stmt struct {
	line    int
	kind    stmtKind
	section int
	addr    int
	size    int

	name  string // label or .equ name
	mnem  string // instruction mnemonic
	ops   []operand
	long  bool // relaxation state: branch expanded to inverted-branch + jump
	liTwo bool // relaxation state: li needs the two-instruction form

	exprs []node // .word/.byte/.space/.align/.org/.equ operands
	unit  int    // bytes per .word/.byte element
	raw   string // source text, for the listing
}

type assembler struct {
	opts  Options
	stmts []stmt
	// symbols is everything an expression can name; labels is the subset that is
	// an address. Only the latter can be used to annotate a disassembly, since a
	// .equ constant that happens to equal an address is not a name for it.
	symbols map[string]int
	labels  map[string]int
	defined map[string]bool
	errs    []string
}

// Assemble assembles source text into an image.
func Assemble(src string, opts Options) (*Image, error) {
	if opts.CodeBase == 0 {
		opts.CodeBase = isa.CodeBase
	}
	if opts.DataBase == 0 {
		opts.DataBase = isa.DataBase
	}
	a := &assembler{opts: opts, symbols: map[string]int{}, defined: map[string]bool{}}
	if err := a.parse(src); err != nil {
		return nil, err
	}
	return a.finish()
}

func (a *assembler) errorf(line int, format string, args ...any) {
	where := a.opts.Filename
	if where == "" {
		where = "<asm>"
	}
	a.errs = append(a.errs, fmt.Sprintf("%s:%d: %s", where, line, fmt.Sprintf(format, args...)))
}

func (a *assembler) err() error {
	if len(a.errs) == 0 {
		return nil
	}
	const maxShown = 20
	shown := a.errs
	extra := 0
	if len(shown) > maxShown {
		extra = len(shown) - maxShown
		shown = shown[:maxShown]
	}
	msg := strings.Join(shown, "\n")
	if extra > 0 {
		msg += fmt.Sprintf("\n... and %d more errors", extra)
	}
	return fmt.Errorf("%s", msg)
}

// ---------------------------------------------------------------- parsing

func (a *assembler) parse(src string) error {
	toks, err := newScanner(src).tokens()
	if err != nil {
		return err
	}
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	section := secText

	// Split the token stream into lines.
	var line []token
	flush := func() {
		if len(line) == 0 {
			return
		}
		raw := ""
		if n := line[0].line - 1; n >= 0 && n < len(lines) {
			raw = strings.TrimRight(lines[n], " \t")
		}
		section = a.parseLine(line, section, raw)
		line = nil
	}
	for _, t := range toks {
		switch t.kind {
		case tokEOL, tokEOF:
			flush()
		default:
			line = append(line, t)
		}
	}
	flush()
	return a.err()
}

// parseLine parses one logical line and returns the section in effect after it.
func (a *assembler) parseLine(toks []token, section int, raw string) int {
	lineNo := toks[0].line

	// Leading labels: `name:` (possibly several).
	for len(toks) >= 2 && toks[0].kind == tokIdent && toks[1].is(":") {
		name := toks[0].text
		if a.defined[name] {
			a.errorf(lineNo, "symbol %q redefined", name)
		}
		a.defined[name] = true
		a.stmts = append(a.stmts, stmt{line: lineNo, kind: stLabel, section: section, name: name, raw: raw})
		toks = toks[2:]
		raw = ""
	}
	if len(toks) == 0 {
		return section
	}

	// `name = expr` is an alternative spelling of `.equ name, expr`.
	if len(toks) >= 3 && toks[0].kind == tokIdent && toks[1].is("=") {
		a.addEqu(lineNo, toks[0].text, toks[2:], section, raw)
		return section
	}

	head := toks[0]
	if head.kind != tokIdent {
		a.errorf(lineNo, "expected a label, instruction or directive, found %s", head)
		return section
	}
	rest := toks[1:]

	if strings.HasPrefix(head.text, ".") {
		return a.parseDirective(lineNo, head.text, rest, section, raw)
	}

	ops, err := a.parseOperands(rest)
	if err != nil {
		a.errorf(lineNo, "%v", err)
		return section
	}
	if section == secData || section == secRodata {
		a.errorf(lineNo, "instruction %q in %s; instructions must be in .text", head.text, sectionNames[section])
		return section
	}
	s := stmt{line: lineNo, kind: stInstr, section: section, mnem: strings.ToLower(head.text), ops: ops, raw: raw}
	if _, _, err := a.expansionFor(&s, 0, resolver{lookup: func(string) (int, bool) { return 0, false }}); err != nil {
		a.errorf(lineNo, "%v", err)
		return section
	}
	a.stmts = append(a.stmts, s)
	return section
}

func (a *assembler) addEqu(lineNo int, name string, toks []token, section int, raw string) {
	p := &exprParser{toks: toks}
	e, err := p.parseExpr(0)
	if err != nil {
		a.errorf(lineNo, "%v", err)
		return
	}
	if p.pos != len(toks) {
		a.errorf(lineNo, "unexpected %s after constant definition", p.peek())
		return
	}
	if a.defined[name] {
		a.errorf(lineNo, "symbol %q redefined", name)
	}
	a.defined[name] = true
	a.stmts = append(a.stmts, stmt{line: lineNo, kind: stEqu, section: section, name: name, exprs: []node{e}, raw: raw})
}

func (a *assembler) parseDirective(lineNo int, name string, toks []token, section int, raw string) int {
	d := strings.ToLower(name)
	switch d {
	case ".text":
		return secText
	case ".rodata":
		return secRodata
	case ".data", ".bss":
		return secData
	case ".globl", ".global", ".extern", ".type", ".size", ".file", ".ident":
		return section // accepted and ignored: one translation unit, no linker
	case ".equ", ".set", ".define":
		if len(toks) < 3 || toks[0].kind != tokIdent || !toks[1].is(",") {
			a.errorf(lineNo, "usage: %s NAME, expression", d)
			return section
		}
		a.addEqu(lineNo, toks[0].text, toks[2:], section, raw)
		return section
	}

	groups, err := splitCommas(toks)
	if err != nil {
		a.errorf(lineNo, "%v", err)
		return section
	}

	switch d {
	case ".word", ".half", ".byte":
		unit := 2
		if d == ".byte" {
			unit = 1
		}
		s := stmt{line: lineNo, kind: stData, section: section, unit: unit, raw: raw}
		for _, g := range groups {
			if len(g) == 1 && g[0].kind == tokString {
				for _, c := range []byte(g[0].text) {
					s.exprs = append(s.exprs, &numNode{v: int(c)})
				}
				continue
			}
			e, err := parseWhole(g)
			if err != nil {
				a.errorf(lineNo, "%v", err)
				return section
			}
			s.exprs = append(s.exprs, e)
		}
		if len(s.exprs) == 0 {
			a.errorf(lineNo, "%s needs at least one value", d)
			return section
		}
		a.stmts = append(a.stmts, s)

	case ".ascii", ".asciz", ".string":
		s := stmt{line: lineNo, kind: stData, section: section, unit: 1, raw: raw}
		for _, g := range groups {
			if len(g) != 1 || g[0].kind != tokString {
				a.errorf(lineNo, "%s expects string literals", d)
				return section
			}
			for _, c := range []byte(g[0].text) {
				s.exprs = append(s.exprs, &numNode{v: int(c)})
			}
			if d != ".ascii" {
				s.exprs = append(s.exprs, &numNode{v: 0})
			}
		}
		a.stmts = append(a.stmts, s)

	case ".space", ".skip", ".zero":
		if len(groups) != 1 {
			a.errorf(lineNo, "usage: %s size", d)
			return section
		}
		e, err := parseWhole(groups[0])
		if err != nil {
			a.errorf(lineNo, "%v", err)
			return section
		}
		a.stmts = append(a.stmts, stmt{line: lineNo, kind: stSpace, section: section, exprs: []node{e}, raw: raw})

	case ".align", ".balign":
		e := node(&numNode{v: 2})
		if len(groups) == 1 {
			var err error
			if e, err = parseWhole(groups[0]); err != nil {
				a.errorf(lineNo, "%v", err)
				return section
			}
		}
		a.stmts = append(a.stmts, stmt{line: lineNo, kind: stAlign, section: section, exprs: []node{e}, raw: raw})

	case ".org":
		if len(groups) != 1 {
			a.errorf(lineNo, "usage: .org address")
			return section
		}
		e, err := parseWhole(groups[0])
		if err != nil {
			a.errorf(lineNo, "%v", err)
			return section
		}
		a.stmts = append(a.stmts, stmt{line: lineNo, kind: stOrg, section: section, exprs: []node{e}, raw: raw})

	default:
		a.errorf(lineNo, "unknown directive %q", name)
	}
	return section
}

// splitCommas splits a token slice on top-level commas.
func splitCommas(toks []token) ([][]token, error) {
	var out [][]token
	depth, start := 0, 0
	for i, t := range toks {
		switch {
		case t.is("("):
			depth++
		case t.is(")"):
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("unbalanced )")
			}
		case t.is(",") && depth == 0:
			out = append(out, toks[start:i])
			start = i + 1
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("unbalanced (")
	}
	if start < len(toks) {
		out = append(out, toks[start:])
	} else if start > 0 {
		return nil, fmt.Errorf("trailing comma")
	}
	return out, nil
}

func parseWhole(toks []token) (node, error) {
	if len(toks) == 0 {
		return nil, fmt.Errorf("expected an expression")
	}
	p := &exprParser{toks: toks}
	e, err := p.parseExpr(0)
	if err != nil {
		return nil, err
	}
	if p.pos != len(toks) {
		return nil, fmt.Errorf("unexpected %s in expression", p.peek())
	}
	return e, nil
}

// parseOperands turns the operand tokens of an instruction into operands,
// recognising registers, `offset(base)` memory references and expressions.
func (a *assembler) parseOperands(toks []token) ([]operand, error) {
	groups, err := splitCommas(toks)
	if err != nil {
		return nil, err
	}
	var out []operand
	for _, g := range groups {
		op, err := parseOperand(g)
		if err != nil {
			return nil, err
		}
		out = append(out, op)
	}
	return out, nil
}

func parseOperand(g []token) (operand, error) {
	text := tokensText(g)
	if len(g) == 1 && g[0].kind == tokIdent {
		if r, ok := isa.LookupRegister(g[0].text); ok {
			return operand{kind: opReg, reg: uint8(r), text: text}, nil
		}
	}
	// offset(base) or (base)
	if len(g) >= 3 && g[len(g)-1].is(")") {
		if open := matchOpen(g); open >= 0 {
			inner := g[open+1 : len(g)-1]
			if len(inner) == 1 && inner[0].kind == tokIdent {
				if r, ok := isa.LookupRegister(inner[0].text); ok {
					var off node
					if open > 0 {
						e, err := parseWhole(g[:open])
						if err != nil {
							return operand{}, err
						}
						off = e
					}
					return operand{kind: opMem, reg: uint8(r), off: off, text: text}, nil
				}
			}
		}
	}
	e, err := parseWhole(g)
	if err != nil {
		return operand{}, err
	}
	return operand{kind: opExpr, off: e, text: text}, nil
}

// matchOpen finds the `(` matching the final `)` of a token group.
func matchOpen(g []token) int {
	depth := 0
	for i := len(g) - 1; i >= 0; i-- {
		switch {
		case g[i].is(")"):
			depth++
		case g[i].is("("):
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func tokensText(g []token) string {
	var b strings.Builder
	for i, t := range g {
		if i > 0 && t.kind != tokPunct && g[i-1].kind != tokPunct {
			b.WriteByte(' ')
		}
		b.WriteString(t.text)
	}
	return b.String()
}

// ---------------------------------------------------------------- layout

const maxLayoutPasses = 24

func (a *assembler) finish() (*Image, error) {
	if err := a.err(); err != nil {
		return nil, err
	}

	// Relax: iterate layout until addresses and instruction sizes stop moving.
	// Sizes only ever grow, so this terminates.
	var textEnd int
	for pass := 0; pass < maxLayoutPasses; pass++ {
		changed, end, err := a.layoutPass(textEnd)
		if err != nil {
			return nil, err
		}
		if !changed && pass > 0 {
			textEnd = end
			break
		}
		textEnd = end
		if pass == maxLayoutPasses-1 {
			return nil, fmt.Errorf("assembler layout did not converge after %d passes", maxLayoutPasses)
		}
	}
	if err := a.err(); err != nil {
		return nil, err
	}
	return a.emit()
}

// layoutPass assigns addresses and sizes. rodataBase is derived from the text
// size measured by the previous pass, which is why layout iterates.
func (a *assembler) layoutPass(prevTextEnd int) (changed bool, textEnd int, err error) {
	cur := [numSections]int{
		secText:   int(a.opts.CodeBase),
		secRodata: align(maxInt(prevTextEnd, int(a.opts.CodeBase)), 2),
		secData:   int(a.opts.DataBase),
	}
	res := a.resolverAt(0)

	for i := range a.stmts {
		s := &a.stmts[i]
		res.here = cur[s.section]
		if s.addr != cur[s.section] {
			changed = true
		}
		s.addr = cur[s.section]

		size := 0
		switch s.kind {
		case stLabel, stEqu, stSection:
			// no space

		case stInstr:
			insts, grew, err := a.expansionFor(s, s.addr, res)
			if err != nil {
				return false, 0, err
			}
			if grew {
				changed = true
			}
			size = len(insts) * isa.InstBytes

		case stData:
			size = len(s.exprs) * s.unit

		case stSpace:
			v, ok, err := s.exprs[0].eval(res)
			if err != nil {
				a.errorf(s.line, "%v", err)
			} else if ok {
				if v < 0 {
					a.errorf(s.line, ".space size must not be negative")
				} else {
					size = v
				}
			}

		case stAlign:
			v, ok, err := s.exprs[0].eval(res)
			if err != nil {
				a.errorf(s.line, "%v", err)
			} else if ok {
				if v <= 0 {
					a.errorf(s.line, ".align needs a positive alignment")
				} else {
					size = align(s.addr, v) - s.addr
				}
			}

		case stOrg:
			v, ok, err := s.exprs[0].eval(res)
			if err != nil {
				a.errorf(s.line, "%v", err)
			} else if ok {
				if v < s.addr {
					a.errorf(s.line, ".org 0x%X moves backwards from 0x%X", v, s.addr)
				} else {
					size = v - s.addr
				}
			}
		}

		if size != s.size {
			changed = true
			s.size = size
		}
		cur[s.section] += size
	}

	// Refresh the symbol table with the addresses this pass produced.
	a.symbols = map[string]int{}
	a.labels = map[string]int{}
	for i := range a.stmts {
		s := &a.stmts[i]
		switch s.kind {
		case stLabel:
			a.symbols[s.name] = s.addr
			a.labels[s.name] = s.addr
		case stEqu:
			v, ok, err := s.exprs[0].eval(a.resolverAt(s.addr))
			if err != nil {
				a.errorf(s.line, "%v", err)
			} else if ok {
				a.symbols[s.name] = v
			}
		}
	}
	return changed, cur[secText], nil
}

func (a *assembler) resolverAt(here int) resolver {
	return resolver{
		lookup: func(name string) (int, bool) {
			v, ok := a.symbols[name]
			return v, ok
		},
		here: here,
	}
}

func align(v, to int) int {
	if to <= 1 {
		return v
	}
	if r := v % to; r != 0 {
		return v + to - r
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// ---------------------------------------------------------------- emit

func (a *assembler) emit() (*Image, error) {
	code := map[int]uint16{}
	data := map[int]uint16{}
	var listing strings.Builder
	minCode, maxCode := 1<<31, -1
	minData, maxData := 1<<31, -1

	put := func(s *stmt, addr int, w uint16) {
		if s.section == secData {
			data[addr] = w
			if addr < minData {
				minData = addr
			}
			if addr > maxData {
				maxData = addr
			}
			return
		}
		code[addr] = w
		if addr < minCode {
			minCode = addr
		}
		if addr > maxCode {
			maxCode = addr
		}
	}

	// Byte-granular writes are merged into the containing 16-bit word so that
	// .byte and .ascii work at any alignment.
	putByte := func(s *stmt, addr int, b byte) {
		wordAddr := addr & ^1
		var cur uint16
		if s.section == secData {
			cur = data[wordAddr]
		} else {
			cur = code[wordAddr]
		}
		if addr&1 == 0 {
			cur = (cur & 0xFF00) | uint16(b)
		} else {
			cur = (cur & 0x00FF) | uint16(b)<<8
		}
		put(s, wordAddr, cur)
	}

	for i := range a.stmts {
		s := &a.stmts[i]
		res := a.resolverAt(s.addr)
		switch s.kind {
		case stLabel:
			if a.opts.Listing && s.raw != "" {
				fmt.Fprintf(&listing, "%04X                  %s\n", s.addr, s.raw)
			}

		case stEqu:
			if _, ok := a.symbols[s.name]; !ok {
				a.errorf(s.line, "constant %q cannot be evaluated", s.name)
			}
			if a.opts.Listing {
				fmt.Fprintf(&listing, "     = %04X            %s\n", uint16(a.symbols[s.name]), s.raw)
			}

		case stInstr:
			insts, _, err := a.expansionForEmit(s, s.addr, res)
			if err != nil {
				a.errorf(s.line, "%v", err)
				continue
			}
			for j, in := range insts {
				if in.Op.Ext == "M" && a.opts.DenyMulExt {
					a.errorf(s.line, "%s requires the M extension, which is disabled", in.Op.Name)
					continue
				}
				w, err := isa.Encode(in)
				if err != nil {
					a.errorf(s.line, "%v", err)
					continue
				}
				addr := s.addr + j*isa.InstBytes
				put(s, addr, w)
				if a.opts.Listing {
					src := ""
					if j == 0 {
						src = s.raw
					}
					fmt.Fprintf(&listing, "%04X  %04X  %-18s %s\n", addr, w, in.Text(uint16(addr)), src)
				}
			}

		case stData:
			addr := s.addr
			for _, e := range s.exprs {
				v, ok, err := e.eval(res)
				if err != nil {
					a.errorf(s.line, "%v", err)
					v = 0
				} else if !ok {
					a.errorf(s.line, "unresolved symbol in %s", e.String())
					v = 0
				}
				if s.unit == 1 {
					if v < -128 || v > 255 {
						a.errorf(s.line, ".byte value %d does not fit in 8 bits", v)
					}
					putByte(s, addr, byte(v))
					addr++
				} else {
					if v < -32768 || v > 65535 {
						a.errorf(s.line, ".word value %d does not fit in 16 bits", v)
					}
					put(s, addr, uint16(v))
					addr += 2
				}
			}
			if a.opts.Listing && s.raw != "" {
				fmt.Fprintf(&listing, "%04X                  %s\n", s.addr, s.raw)
			}

		case stSpace, stAlign, stOrg:
			for off := 0; off < s.size; off++ {
				putByte(s, s.addr+off, 0)
			}
			if a.opts.Listing && s.raw != "" {
				fmt.Fprintf(&listing, "%04X                  %s\n", s.addr, s.raw)
			}
		}
	}
	if err := a.err(); err != nil {
		return nil, err
	}

	img := &Image{
		CodeBase: a.opts.CodeBase,
		DataBase: a.opts.DataBase,
		Entry:    a.opts.CodeBase,
		Symbols:  map[string]uint16{},
		Labels:   map[string]uint16{},
		Listing:  listing.String(),
	}
	for k, v := range a.symbols {
		img.Symbols[k] = uint16(v)
	}
	for k, v := range a.labels {
		img.Labels[k] = uint16(v)
	}
	if maxCode >= 0 {
		img.Code = flatten(code, int(a.opts.CodeBase), maxCode)
		img.TextEnd = uint16(maxCode + 2)
	}
	if maxData >= 0 {
		if minData < int(a.opts.DataBase) {
			return nil, fmt.Errorf("data at 0x%04X is below the data base 0x%04X", minData, a.opts.DataBase)
		}
		img.Data = flatten(data, int(a.opts.DataBase), maxData)
		img.DataSize = len(img.Data) * 2
	}
	if start, ok := img.Symbols["_start"]; ok && start != img.Entry {
		return nil, fmt.Errorf("_start is at 0x%04X but execution begins at 0x%04X; "+
			"put _start first or jump to it from there", start, img.Entry)
	}
	if minCode < int(a.opts.CodeBase) && maxCode >= 0 {
		return nil, fmt.Errorf("code at 0x%04X is below the code base 0x%04X", minCode, a.opts.CodeBase)
	}
	if int(img.TextEnd) > int(a.opts.DataBase) {
		return nil, fmt.Errorf("code region ends at 0x%04X, overlapping the data base 0x%04X",
			img.TextEnd, a.opts.DataBase)
	}
	return img, nil
}

func flatten(words map[int]uint16, base, max int) []uint16 {
	out := make([]uint16, (max-base)/2+1)
	for addr, w := range words {
		idx := (addr - base) / 2
		if idx >= 0 && idx < len(out) {
			out[idx] = w
		}
	}
	return out
}

// SortedSymbols returns the symbol table ordered by address, for reports.
func (im *Image) SortedSymbols() []string { return sortedByValue(im.Symbols) }

// SortedLabels returns just the address-valued symbols, ordered by address.
func (im *Image) SortedLabels() []string { return sortedByValue(im.Labels) }

func sortedByValue(table map[string]uint16) []string {
	names := make([]string, 0, len(table))
	for n := range table {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		if table[names[i]] != table[names[j]] {
			return table[names[i]] < table[names[j]]
		}
		return names[i] < names[j]
	})
	return names
}
