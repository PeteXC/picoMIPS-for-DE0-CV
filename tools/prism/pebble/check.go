package pebble

import (
	"fmt"
	"strings"
)

// builtin describes a compiler-provided function.
type builtin struct {
	name   string
	params []*Type
	result *Type
	// runtime is the assembly label when the builtin is a real call; empty for
	// an intrinsic expanded inline by the code generator.
	runtime string
}

var builtins = map[string]*builtin{
	"putchar":       {name: "putchar", params: []*Type{typeInt}, result: typeVoid, runtime: "__putchar"},
	"print_int":     {name: "print_int", params: []*Type{typeInt}, result: typeVoid, runtime: "__print_int"},
	"print_str":     {name: "print_str", params: []*Type{ptrTo(typeChar)}, result: typeVoid, runtime: "__print_str"},
	"halt":          {name: "halt", params: nil, result: typeVoid},
	"mulh":          {name: "mulh", params: []*Type{typeInt, typeInt}, result: typeInt},
	"mulhu":         {name: "mulhu", params: []*Type{typeInt, typeInt}, result: typeInt},
	"mmio_read":     {name: "mmio_read", params: []*Type{typeInt}, result: typeInt},
	"mmio_write":    {name: "mmio_write", params: []*Type{typeInt, typeInt}, result: typeVoid},
	"set_leds":      {name: "set_leds", params: []*Type{typeInt}, result: typeVoid},
	"set_hex":       {name: "set_hex", params: []*Type{typeInt}, result: typeVoid},
	"read_switches": {name: "read_switches", params: nil, result: typeInt},
	"cycles":        {name: "cycles", params: nil, result: typeInt},
}

type scope struct {
	names  map[string]*symbol
	parent *scope
}

func newScope(parent *scope) *scope {
	return &scope{names: map[string]*symbol{}, parent: parent}
}

func (s *scope) lookup(name string) *symbol {
	for sc := s; sc != nil; sc = sc.parent {
		if sym, ok := sc.names[name]; ok {
			return sym
		}
	}
	return nil
}

type checker struct {
	file    *File
	globals *scope
	scope   *scope
	fn      *FuncDecl
	loops   int
	errs    []string
	strs    int
	source  string // filename for diagnostics
}

func (c *checker) errorf(line int, format string, args ...any) {
	c.errs = append(c.errs, fmt.Sprintf("%s:%d: %s", c.source, line, fmt.Sprintf(format, args...)))
}

func (c *checker) err() error {
	if len(c.errs) == 0 {
		return nil
	}
	return fmt.Errorf("%s", strings.Join(c.errs, "\n"))
}

// check resolves names, type-checks the program and lays out stack frames.
func check(f *File, filename string) error {
	c := &checker{file: f, globals: newScope(nil), source: filename}
	c.scope = c.globals

	for _, g := range f.Globals {
		if _, dup := c.globals.names[g.Name]; dup {
			c.errorf(g.Line, "%q is declared twice", g.Name)
		}
		if g.VarT.Kind == kVoid {
			c.errorf(g.Line, "a variable cannot have type void")
		}
		g.Label = "g_" + g.Name
		g.Sym = &symbol{Name: g.Name, Type: g.VarT, Kind: symGlobal, Label: g.Label}
		c.globals.names[g.Name] = g.Sym
	}
	for _, fn := range f.Funcs {
		if _, dup := c.globals.names[fn.Name]; dup {
			c.errorf(fn.Line, "%q is declared twice", fn.Name)
		}
		if b := builtins[fn.Name]; b != nil {
			c.errorf(fn.Line, "%q is a builtin and cannot be redefined", fn.Name)
		}
		fn.Label = "f_" + fn.Name
		fn.Sym = &symbol{Name: fn.Name, Type: fn.Result, Kind: symFunc, Label: fn.Label, Fn: fn}
		c.globals.names[fn.Name] = fn.Sym
	}
	main := c.globals.lookup("main")
	if main == nil || main.Kind != symFunc {
		c.errorf(1, "every program needs a `fn main() -> int`")
	} else {
		if len(main.Fn.Params) != 0 {
			c.errorf(main.Fn.Line, "main takes no parameters")
		}
		if !main.Fn.Result.isInteger() {
			c.errorf(main.Fn.Line, "main must return int")
		}
	}

	for _, fn := range f.Funcs {
		c.checkFunc(fn)
	}
	return c.err()
}

func (c *checker) checkFunc(fn *FuncDecl) {
	c.fn = fn
	c.scope = newScope(c.globals)
	defer func() { c.scope = c.globals; c.fn = nil }()

	// Parameters live in the caller's frame, above the saved registers.
	for i, p := range fn.Params {
		if p.Type.Kind == kArray {
			c.errorf(p.Line, "array parameters are not supported; pass *%s instead", p.Type.Elem)
		}
		if p.Type.Kind == kVoid {
			c.errorf(p.Line, "a parameter cannot have type void")
		}
		p.Sym = &symbol{Name: p.Name, Type: p.Type, Kind: symLocal, Offset: 4 + 2*i}
		if _, dup := c.scope.names[p.Name]; dup {
			c.errorf(p.Line, "parameter %q is declared twice", p.Name)
		}
		c.scope.names[p.Name] = p.Sym
	}

	fn.FrameSize = 0
	c.checkBlock(fn.Body)

	if fn.Result.Kind != kVoid && !returnsOnAllPaths(fn.Body) {
		c.errorf(fn.Line, "function %q must return a value on every path", fn.Name)
	}
}

// allocLocal reserves a frame slot and returns its offset from s0.
func (c *checker) allocLocal(t *Type) int {
	size := t.size()
	if size%2 != 0 {
		size++ // keep the frame word-aligned
	}
	c.fn.FrameSize += size
	return -c.fn.FrameSize
}

func (c *checker) checkBlock(b *Block) {
	saved := c.scope
	c.scope = newScope(saved)
	for _, s := range b.Stmts {
		c.checkStmt(s)
	}
	c.scope = saved
}

func (c *checker) checkStmt(s Stmt) {
	switch n := s.(type) {
	case *Block:
		c.checkBlock(n)

	case *VarDecl:
		if n.VarT.Kind == kVoid {
			c.errorf(n.Line(), "a variable cannot have type void")
		}
		if _, dup := c.scope.names[n.Name]; dup {
			c.errorf(n.Line(), "%q is declared twice in this scope", n.Name)
		}
		if n.Init != nil {
			t := c.checkExpr(n.Init)
			if n.VarT.Kind == kArray {
				c.errorf(n.Line(), "arrays cannot be initialised at declaration; assign elements instead")
			} else if !assignable(n.VarT, t) {
				c.errorf(n.Line(), "cannot initialise %s with %s", n.VarT, t)
			}
		}
		n.Sym = &symbol{Name: n.Name, Type: n.VarT, Kind: symLocal, Offset: c.allocLocal(n.VarT)}
		c.scope.names[n.Name] = n.Sym
		c.fn.Locals = append(c.fn.Locals, n.Sym)

	case *ExprStmt:
		c.checkExpr(n.X)

	case *If:
		c.checkCond(n.Cond)
		c.checkBlock(n.Then)
		if n.Else != nil {
			c.checkStmt(n.Else)
		}

	case *While:
		c.checkCond(n.Cond)
		c.loops++
		c.checkBlock(n.Body)
		c.loops--

	case *For:
		saved := c.scope
		c.scope = newScope(saved)
		if n.Init != nil {
			c.checkStmt(n.Init)
		}
		if n.Cond != nil {
			c.checkCond(n.Cond)
		}
		if n.Post != nil {
			c.checkStmt(n.Post)
		}
		c.loops++
		c.checkBlock(n.Body)
		c.loops--
		c.scope = saved

	case *Return:
		if n.Value == nil {
			if c.fn.Result.Kind != kVoid {
				c.errorf(n.Line(), "%q must return %s", c.fn.Name, c.fn.Result)
			}
			return
		}
		t := c.checkExpr(n.Value)
		if c.fn.Result.Kind == kVoid {
			c.errorf(n.Line(), "%q returns nothing, but a value was given", c.fn.Name)
		} else if !assignable(c.fn.Result, t) {
			c.errorf(n.Line(), "cannot return %s from a function returning %s", t, c.fn.Result)
		}

	case *Break:
		if c.loops == 0 {
			c.errorf(n.Line(), "break outside a loop")
		}
	case *Continue:
		if c.loops == 0 {
			c.errorf(n.Line(), "continue outside a loop")
		}
	}
}

func (c *checker) checkCond(e Expr) {
	t := c.checkExpr(e)
	if t != nil && !t.isScalar() {
		c.errorf(e.Line(), "a condition must be a scalar, found %s", t)
	}
}

// assignable reports whether a value of type from can be stored in dst without
// an explicit cast.
func assignable(dst, from *Type) bool {
	if dst == nil || from == nil {
		return true // an error was already reported
	}
	from = decay(from)
	if equal(dst, from) {
		return true
	}
	if dst.isInteger() && from.isInteger() {
		return true // int, char and bool convert freely
	}
	if dst.Kind == kPtr && from.Kind == kPtr {
		// Any pointer converts to *void-like usage only through a cast, except
		// when the element types match, which equal() already covered.
		return false
	}
	return false
}

func isLvalue(e Expr) bool {
	switch n := e.(type) {
	case *Ident:
		return n.Sym != nil && n.Sym.Kind != symFunc
	case *Index:
		return true
	case *Unary:
		return n.Op == "*"
	}
	return false
}

func (c *checker) checkExpr(e Expr) *Type {
	switch n := e.(type) {
	case *IntLit:
		n.setType(typeInt)
		return typeInt

	case *StrLit:
		n.Label = fmt.Sprintf("s_%d", c.strs)
		c.strs++
		c.file.Strings = append(c.file.Strings, n)
		n.setType(ptrTo(typeChar))
		return n.Type()

	case *SizeofType:
		n.setType(typeInt)
		return typeInt

	case *Ident:
		sym := c.scope.lookup(n.Name)
		if sym == nil {
			if builtins[n.Name] != nil {
				c.errorf(n.Line(), "builtin %q can only be called", n.Name)
			} else {
				c.errorf(n.Line(), "undefined name %q", n.Name)
			}
			return nil
		}
		n.Sym = sym
		n.setType(sym.Type)
		return sym.Type

	case *Cast:
		from := c.checkExpr(n.X)
		if from != nil && !decay(from).isScalar() {
			c.errorf(n.Line(), "cannot cast %s", from)
		}
		if !n.To.isScalar() {
			c.errorf(n.Line(), "cannot cast to %s", n.To)
		}
		n.setType(n.To)
		return n.To

	case *Unary:
		return c.checkUnary(n)

	case *Binary:
		return c.checkBinary(n)

	case *Index:
		base := decay(c.checkExpr(n.X))
		idx := c.checkExpr(n.I)
		if idx != nil && !idx.isInteger() {
			c.errorf(n.Line(), "an index must be an integer, found %s", idx)
		}
		if base == nil {
			return nil
		}
		if base.Kind != kPtr {
			c.errorf(n.Line(), "cannot index %s", base)
			return nil
		}
		n.Scale = base.Elem.size()
		n.setType(base.Elem)
		return base.Elem

	case *Assign:
		return c.checkAssign(n)

	case *Call:
		return c.checkCall(n)
	}
	return nil
}

func (c *checker) checkUnary(n *Unary) *Type {
	if n.Op == "&" {
		t := c.checkExpr(n.X)
		if !isLvalue(n.X) {
			c.errorf(n.Line(), "cannot take the address of this expression")
			return nil
		}
		if t == nil {
			return nil
		}
		res := ptrTo(t)
		n.setType(res)
		return res
	}
	t := decay(c.checkExpr(n.X))
	if t == nil {
		return nil
	}
	switch n.Op {
	case "*":
		if t.Kind != kPtr {
			c.errorf(n.Line(), "cannot dereference %s", t)
			return nil
		}
		n.setType(t.Elem)
		return t.Elem
	case "-", "~":
		if !t.isInteger() {
			c.errorf(n.Line(), "%s needs an integer, found %s", n.Op, t)
		}
		n.setType(typeInt)
		return typeInt
	case "!":
		if !t.isScalar() {
			c.errorf(n.Line(), "! needs a scalar, found %s", t)
		}
		n.setType(typeBool)
		return typeBool
	}
	return nil
}

func (c *checker) checkBinary(n *Binary) *Type {
	lt := decay(c.checkExpr(n.L))
	rt := decay(c.checkExpr(n.R))
	if lt == nil || rt == nil {
		return nil
	}

	switch n.Op {
	case "&&", "||":
		if !lt.isScalar() || !rt.isScalar() {
			c.errorf(n.Line(), "%s needs scalars, found %s and %s", n.Op, lt, rt)
		}
		n.setType(typeBool)
		return typeBool

	case "==", "!=", "<", "<=", ">", ">=":
		switch {
		case lt.isInteger() && rt.isInteger():
		case lt.Kind == kPtr && rt.Kind == kPtr && equal(lt, rt):
		case lt.Kind == kPtr && rt.isInteger(), lt.isInteger() && rt.Kind == kPtr:
			c.errorf(n.Line(), "cannot compare %s with %s without a cast", lt, rt)
		default:
			c.errorf(n.Line(), "cannot compare %s with %s", lt, rt)
		}
		n.setType(typeBool)
		return typeBool

	case "+", "-":
		switch {
		case lt.Kind == kPtr && rt.isInteger():
			n.PtrScale = lt.Elem.size()
			n.setType(lt)
			return lt
		case lt.isInteger() && rt.Kind == kPtr && n.Op == "+":
			n.PtrScale = rt.Elem.size()
			n.L, n.R = n.R, n.L // canonicalise to pointer-first
			n.setType(rt)
			return rt
		case lt.Kind == kPtr && rt.Kind == kPtr && n.Op == "-":
			if !equal(lt, rt) {
				c.errorf(n.Line(), "cannot subtract %s from %s", rt, lt)
			}
			size := lt.Elem.size()
			if size != 1 && size != 2 {
				c.errorf(n.Line(), "pointer difference needs an element size of 1 or 2 bytes")
			}
			n.PtrScale = -size // negative marks a pointer difference
			n.setType(typeInt)
			return typeInt
		case lt.isInteger() && rt.isInteger():
			n.setType(typeInt)
			return typeInt
		default:
			c.errorf(n.Line(), "cannot apply %s to %s and %s", n.Op, lt, rt)
			return nil
		}

	case "*", "/", "%", "&", "|", "^", "<<", ">>":
		if !lt.isInteger() || !rt.isInteger() {
			c.errorf(n.Line(), "%s needs integers, found %s and %s", n.Op, lt, rt)
		}
		n.setType(typeInt)
		return typeInt
	}
	c.errorf(n.Line(), "unknown operator %q", n.Op)
	return nil
}

func (c *checker) checkAssign(n *Assign) *Type {
	lt := c.checkExpr(n.Target)
	rt := c.checkExpr(n.Value)
	if !isLvalue(n.Target) {
		c.errorf(n.Line(), "cannot assign to this expression")
		return nil
	}
	if lt == nil || rt == nil {
		return lt
	}
	if lt.Kind == kArray {
		c.errorf(n.Line(), "cannot assign to an array")
		return nil
	}
	if n.Op == "=" {
		if !assignable(lt, rt) {
			c.errorf(n.Line(), "cannot assign %s to %s", rt, lt)
		}
	} else {
		op := strings.TrimSuffix(n.Op, "=")
		if lt.Kind == kPtr {
			if op != "+" && op != "-" {
				c.errorf(n.Line(), "%s is not defined on pointers", n.Op)
			} else if !decay(rt).isInteger() {
				c.errorf(n.Line(), "pointer %s needs an integer", n.Op)
			}
		} else if !lt.isInteger() || !decay(rt).isInteger() {
			c.errorf(n.Line(), "%s needs integers, found %s and %s", n.Op, lt, rt)
		}
	}
	n.setType(lt)
	return lt
}

func (c *checker) checkCall(n *Call) *Type {
	if b := builtins[n.Name]; b != nil && c.globals.lookup(n.Name) == nil {
		n.Builtin = b.name
		if len(n.Args) != len(b.params) {
			c.errorf(n.Line(), "%s takes %d argument(s), got %d", n.Name, len(b.params), len(n.Args))
		}
		for i, a := range n.Args {
			t := c.checkExpr(a)
			if i < len(b.params) && !assignable(b.params[i], t) {
				c.errorf(a.Line(), "argument %d of %s is %s, want %s", i+1, n.Name, t, b.params[i])
			}
		}
		n.setType(b.result)
		return b.result
	}

	sym := c.globals.lookup(n.Name)
	if sym == nil || sym.Kind != symFunc {
		if sym != nil {
			c.errorf(n.Line(), "%q is not a function", n.Name)
		} else {
			c.errorf(n.Line(), "undefined function %q", n.Name)
		}
		for _, a := range n.Args {
			c.checkExpr(a)
		}
		return nil
	}
	n.Sym = sym
	fn := sym.Fn
	if len(n.Args) != len(fn.Params) {
		c.errorf(n.Line(), "%s takes %d argument(s), got %d", n.Name, len(fn.Params), len(n.Args))
	}
	for i, a := range n.Args {
		t := c.checkExpr(a)
		if i < len(fn.Params) && !assignable(fn.Params[i].Type, t) {
			c.errorf(a.Line(), "argument %d of %s is %s, want %s", i+1, n.Name, t, fn.Params[i].Type)
		}
	}
	n.setType(fn.Result)
	return fn.Result
}

// returnsOnAllPaths is a conservative check that a non-void function cannot run
// off its end.
func returnsOnAllPaths(s Stmt) bool {
	switch n := s.(type) {
	case *Return:
		return true
	case *Block:
		for _, st := range n.Stmts {
			if returnsOnAllPaths(st) {
				return true
			}
		}
		return false
	case *If:
		return n.Else != nil && returnsOnAllPaths(n.Then) && returnsOnAllPaths(n.Else)
	case *While:
		// `while (true)` without a break never falls through, but proving that
		// needs more analysis than this compiler does.
		if lit, ok := n.Cond.(*IntLit); ok && lit.Value != 0 && !hasBreak(n.Body) {
			return true
		}
		return false
	case *For:
		return n.Cond == nil && !hasBreak(n.Body)
	}
	return false
}

func hasBreak(s Stmt) bool {
	switch n := s.(type) {
	case *Break:
		return true
	case *Block:
		for _, st := range n.Stmts {
			if hasBreak(st) {
				return true
			}
		}
	case *If:
		if hasBreak(n.Then) {
			return true
		}
		if n.Else != nil {
			return hasBreak(n.Else)
		}
	}
	// A break inside a nested loop belongs to that loop, so While/For are not
	// traversed here.
	return false
}
