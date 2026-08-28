// Command prism is the PRISM-16 toolchain: assembler, disassembler, emulator
// and Pebble compiler.
//
//	prism asm    hello.s -o build/hello      assemble to $readmemh images
//	prism build  hello.peb -o build/hello    compile Pebble, then assemble
//	prism run    build/hello.hex             run in the reference emulator
//	prism dis    build/hello.hex             disassemble
//	prism isa    --emit-sv                   regenerate the RTL encoding header
//
// See docs/toolchain.md.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/PeteXC/picoMIPS-for-DE0-CV/tools/prism/asm"
	"github.com/PeteXC/picoMIPS-for-DE0-CV/tools/prism/disasm"
	"github.com/PeteXC/picoMIPS-for-DE0-CV/tools/prism/emu"
	"github.com/PeteXC/picoMIPS-for-DE0-CV/tools/prism/isa"
	"github.com/PeteXC/picoMIPS-for-DE0-CV/tools/prism/pebble"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "asm":
		err = cmdAsm(os.Args[2:])
	case "build", "cc":
		err = cmdBuild(os.Args[2:])
	case "run":
		err = cmdRun(os.Args[2:])
	case "dis", "disasm":
		err = cmdDis(os.Args[2:])
	case "isa":
		err = cmdISA(os.Args[2:])
	case "help", "-h", "--help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "prism: unknown subcommand %q\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "prism: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `prism - the PRISM-16 toolchain

usage: prism <command> [flags] [file]

commands:
  asm     assemble PRISM-16 assembly into $readmemh images
  build   compile a Pebble program (.peb) and assemble it
  run     execute an image or source file in the reference emulator
  dis     disassemble a .hex image
  isa     print the instruction table, or regenerate the RTL header

run "prism <command> -h" for the flags of one command.
`)
}

// parseFlags allows flags to appear after positional arguments, so
// `prism build prog.peb -o out` works as well as `prism build -o out prog.peb`.
func parseFlags(fs *flag.FlagSet, args []string) []string {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") || a == "-" {
			positional = append(positional, a)
			continue
		}
		flags = append(flags, a)
		// A flag that needs a value takes the next argument, unless it was
		// given as -flag=value or is a boolean.
		if strings.Contains(a, "=") {
			continue
		}
		name := strings.TrimLeft(a, "-")
		f := fs.Lookup(name)
		if f == nil {
			continue
		}
		if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bf.IsBoolFlag() {
			continue
		}
		if i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	fs.Parse(append(flags, positional...))
	return fs.Args()
}

// outputPaths derives the names of the artefacts written for an output prefix.
type outputPaths struct {
	code    string
	data    string
	listing string
	asmSrc  string
	symbols string
}

func pathsFor(prefix string) outputPaths {
	prefix = strings.TrimSuffix(prefix, ".hex")
	return outputPaths{
		code:    prefix + ".hex",
		data:    prefix + ".data.hex",
		listing: prefix + ".lst",
		asmSrc:  prefix + ".s",
		symbols: prefix + ".sym",
	}
}

func writeFile(path string, write func(io.Writer) error) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	var buf bytes.Buffer
	if err := write(&buf); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// writeImage writes the code image, the data image (always, so a stale file
// from a previous build cannot be picked up by a testbench) and the listing.
func writeImage(img *asm.Image, out outputPaths, listing bool, quiet bool) error {
	if err := writeFile(out.code, func(w io.Writer) error { return asm.WriteHex(w, img.Code) }); err != nil {
		return err
	}
	if err := writeFile(out.data, func(w io.Writer) error { return asm.WriteHex(w, img.Data) }); err != nil {
		return err
	}
	if err := writeFile(out.symbols, func(w io.Writer) error { return asm.WriteSymbols(w, img) }); err != nil {
		return err
	}
	if listing {
		if err := writeFile(out.listing, func(w io.Writer) error {
			_, err := io.WriteString(w, img.Listing)
			return err
		}); err != nil {
			return err
		}
	}
	if !quiet {
		fmt.Printf("%s\n%s\n", out.code, indent(img.Summary()))
	}
	return nil
}

func indent(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i := range lines {
		lines[i] = "  " + lines[i]
	}
	return strings.Join(lines, "\n")
}

func cmdAsm(args []string) error {
	fs := flag.NewFlagSet("asm", flag.ExitOnError)
	out := fs.String("o", "", "output prefix (writes PREFIX.hex, PREFIX.data.hex, PREFIX.lst, PREFIX.sym)")
	noMul := fs.Bool("no-mul", false, "reject the optional M extension (mul/mulh/mulhu)")
	quiet := fs.Bool("q", false, "print nothing on success")
	parseFlags(fs, args)
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: prism asm [flags] file.s")
	}
	src, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	img, err := asm.Assemble(string(src), asm.Options{
		Filename:   fs.Arg(0),
		DenyMulExt: *noMul,
		Listing:    true,
	})
	if err != nil {
		return err
	}
	prefix := *out
	if prefix == "" {
		prefix = strings.TrimSuffix(fs.Arg(0), filepath.Ext(fs.Arg(0)))
	}
	return writeImage(img, pathsFor(prefix), true, *quiet)
}

func cmdBuild(args []string) error {
	fs := flag.NewFlagSet("build", flag.ExitOnError)
	out := fs.String("o", "", "output prefix (writes PREFIX.s, PREFIX.hex, PREFIX.data.hex, PREFIX.lst)")
	asmOnly := fs.Bool("S", false, "stop after generating assembly")
	quiet := fs.Bool("q", false, "print nothing on success")
	noMul := fs.Bool("no-mul", false, "target a core without the M extension (multiply in software)")
	comments := fs.Bool("comments", false, "annotate the generated assembly")
	parseFlags(fs, args)
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: prism build [flags] file.peb")
	}
	src, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	asmText, err := pebble.Compile(string(src), pebble.Options{
		Filename: fs.Arg(0),
		NoMul:    *noMul,
		Comments: *comments,
	})
	if err != nil {
		return err
	}
	prefix := *out
	if prefix == "" {
		prefix = strings.TrimSuffix(fs.Arg(0), filepath.Ext(fs.Arg(0)))
	}
	paths := pathsFor(prefix)
	if err := writeFile(paths.asmSrc, func(w io.Writer) error {
		_, err := io.WriteString(w, asmText)
		return err
	}); err != nil {
		return err
	}
	if *asmOnly {
		if !*quiet {
			fmt.Println(paths.asmSrc)
		}
		return nil
	}
	img, err := asm.Assemble(asmText, asm.Options{Filename: paths.asmSrc, Listing: true})
	if err != nil {
		return fmt.Errorf("compiler produced assembly that does not assemble: %w", err)
	}
	return writeImage(img, paths, true, *quiet)
}

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	dataFile := fs.String("data", "", "data image (.data.hex); defaults to PREFIX.data.hex beside the code image")
	trace := fs.Bool("trace", false, "print one line per instruction to stderr")
	dumpState := fs.String("dump-state", "", "write the final architectural state to a file")
	dumpWords := fs.Int("dump-words", 64, "words of data memory to include in -dump-state")
	switches := fs.Int("switches", 0, "initial value of the switch input register")
	maxSteps := fs.Uint64("max-steps", 10_000_000, "instruction budget before declaring a runaway program")
	noMul := fs.Bool("no-mul", false, "simulate a core built without the M extension")
	quiet := fs.Bool("q", false, "suppress the exit summary")
	parseFlags(fs, args)
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: prism run [flags] file.hex|file.s|file.peb")
	}

	path := fs.Arg(0)
	img, err := loadProgram(path, *dataFile)
	if err != nil {
		return err
	}

	m := emu.New()
	m.Stdout = os.Stdout
	m.Stdin = os.Stdin
	m.MaxSteps = *maxSteps
	m.MulEnabled = !*noMul
	m.Switches = uint16(*switches)
	if *trace {
		m.Trace = os.Stderr
	}
	m.LoadImage(img)
	runErr := m.Run()

	if *dumpState != "" {
		if err := writeFile(*dumpState, func(w io.Writer) error { return m.DumpState(w, *dumpWords) }); err != nil {
			return err
		}
	}
	if !*quiet {
		fmt.Fprintf(os.Stderr, "\n[%d instructions, pc=0x%04X, exit=%d]\n", m.Steps, m.PC, m.Exit)
	}
	if runErr != nil {
		return runErr
	}
	if m.Exit != 0 {
		os.Exit(int(m.Exit) & 0x7F)
	}
	return nil
}

// loadProgram accepts assembly, Pebble source or an assembled hex image.
func loadProgram(path, dataPath string) (*asm.Image, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".s", ".asm":
		return asm.Assemble(string(src), asm.Options{Filename: path})
	case ".peb", ".pebble":
		text, err := pebble.Compile(string(src), pebble.Options{Filename: path})
		if err != nil {
			return nil, err
		}
		return asm.Assemble(text, asm.Options{Filename: path + ".s"})
	}

	code, err := asm.ParseHex(string(src))
	if err != nil {
		return nil, err
	}
	img := &asm.Image{Code: code, CodeBase: isa.CodeBase, DataBase: isa.DataBase, Entry: isa.ResetPC}
	if dataPath == "" {
		guess := strings.TrimSuffix(path, ".hex") + ".data.hex"
		if _, err := os.Stat(guess); err == nil {
			dataPath = guess
		}
	}
	if dataPath != "" {
		dsrc, err := os.ReadFile(dataPath)
		if err != nil {
			return nil, err
		}
		if img.Data, err = asm.ParseHex(string(dsrc)); err != nil {
			return nil, err
		}
	}
	return img, nil
}

func cmdDis(args []string) error {
	fs := flag.NewFlagSet("dis", flag.ExitOnError)
	base := fs.Int("base", int(isa.CodeBase), "address of the first word")
	words := fs.Bool("words", true, "show raw instruction words")
	symFile := fs.String("sym", "", "symbol file (PREFIX.sym) used to label addresses")
	parseFlags(fs, args)
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: prism dis [flags] file.hex")
	}
	src, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	code, err := asm.ParseHex(string(src))
	if err != nil {
		return err
	}
	symbols := map[uint16]string{}
	if *symFile != "" {
		text, err := os.ReadFile(*symFile)
		if err != nil {
			return err
		}
		table := map[string]uint16{}
		for _, line := range strings.Split(string(text), "\n") {
			fields := strings.Fields(line)
			if len(fields) != 2 {
				continue
			}
			var addr uint32
			if _, err := fmt.Sscanf(fields[0], "%x", &addr); err != nil {
				continue
			}
			table[fields[1]] = uint16(addr)
		}
		symbols = disasm.SymbolsByAddress(table)
	}
	fmt.Print(disasm.Text(code, disasm.Options{Base: uint16(*base), Words: *words, Symbols: symbols}))
	return nil
}

func cmdISA(args []string) error {
	fs := flag.NewFlagSet("isa", flag.ExitOnError)
	emitSV := fs.Bool("emit-sv", false, "print the SystemVerilog encoding header")
	check := fs.String("check-sv", "", "verify that a checked-in header matches the table")
	parseFlags(fs, args)

	switch {
	case *emitSV:
		fmt.Print(isa.EmitSystemVerilog())
		return nil
	case *check != "":
		have, err := os.ReadFile(*check)
		if err != nil {
			return err
		}
		want := isa.EmitSystemVerilog()
		if string(have) != want {
			return fmt.Errorf("%s is out of date; regenerate with: go run ./tools/prism isa --emit-sv > %s", *check, *check)
		}
		fmt.Printf("%s matches the instruction table\n", *check)
		return nil
	}

	fmt.Printf("%-8s %-6s %-6s %-6s %s\n", "MNEMONIC", "FORMAT", "OPCODE", "FN", "OPERATION")
	for _, o := range isa.Ops {
		fn := "-"
		if o.Format != isa.FormatI && o.Format != isa.FormatS && o.Format != isa.FormatB {
			fn = fmt.Sprintf("0x%02X", o.Fn)
		}
		ext := ""
		if o.Ext != "" {
			ext = fmt.Sprintf("   [%s extension]", o.Ext)
		}
		fmt.Printf("%-8s %-6s 0x%X    %-6s %s%s\n", o.Name, o.Format, o.Opcode, fn, o.Doc, ext)
	}
	return nil
}
