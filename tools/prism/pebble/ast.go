package pebble

import "fmt"

// ---------------------------------------------------------------- types

type typeKind int

const (
	kInt  typeKind = iota // 16-bit signed
	kChar                 // 8-bit signed
	kBool                 // 16-bit, 0 or 1
	kVoid
	kPtr
	kArray
)

// Type is a Pebble type. Types are compared structurally by equal().
type Type struct {
	Kind typeKind
	Elem *Type // pointer target or array element
	Len  int   // array length
}

var (
	typeInt  = &Type{Kind: kInt}
	typeChar = &Type{Kind: kChar}
	typeBool = &Type{Kind: kBool}
	typeVoid = &Type{Kind: kVoid}
)

func ptrTo(t *Type) *Type          { return &Type{Kind: kPtr, Elem: t} }
func arrayOf(t *Type, n int) *Type { return &Type{Kind: kArray, Elem: t, Len: n} }

func (t *Type) size() int {
	switch t.Kind {
	case kChar:
		return 1
	case kInt, kBool, kPtr:
		return 2
	case kArray:
		return t.Len * t.Elem.size()
	}
	return 0
}

// align is the alignment a value of this type needs; only words and bytes exist.
func (t *Type) align() int {
	switch t.Kind {
	case kChar:
		return 1
	case kArray:
		return t.Elem.align()
	}
	return 2
}

func (t *Type) isScalar() bool {
	switch t.Kind {
	case kInt, kChar, kBool, kPtr:
		return true
	}
	return false
}

func (t *Type) isInteger() bool {
	switch t.Kind {
	case kInt, kChar, kBool:
		return true
	}
	return false
}

func (t *Type) String() string {
	switch t.Kind {
	case kInt:
		return "int"
	case kChar:
		return "char"
	case kBool:
		return "bool"
	case kVoid:
		return "void"
	case kPtr:
		return "*" + t.Elem.String()
	case kArray:
		return fmt.Sprintf("[%d]%s", t.Len, t.Elem.String())
	}
	return "?"
}

func equal(a, b *Type) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case kPtr:
		return equal(a.Elem, b.Elem)
	case kArray:
		return a.Len == b.Len && equal(a.Elem, b.Elem)
	}
	return true
}

// decay converts an array type to a pointer to its element, as happens when an
// array is used as a value.
func decay(t *Type) *Type {
	if t != nil && t.Kind == kArray {
		return ptrTo(t.Elem)
	}
	return t
}

// ---------------------------------------------------------------- symbols

type symKind int

const (
	symLocal symKind = iota // in the current frame, at Offset from s0
	symGlobal
	symFunc
)

type symbol struct {
	Name   string
	Type   *Type
	Kind   symKind
	Offset int    // frame offset (locals and parameters)
	Label  string // assembly label (globals and functions)
	Fn     *FuncDecl
}

// ---------------------------------------------------------------- expressions

// Expr is an expression node. Types are filled in by the checker.
type Expr interface {
	Line() int
	setType(*Type)
	Type() *Type
}

type exprBase struct {
	line int
	typ  *Type
}

func (e *exprBase) Line() int       { return e.line }
func (e *exprBase) setType(t *Type) { e.typ = t }
func (e *exprBase) Type() *Type     { return e.typ }

type IntLit struct {
	exprBase
	Value int
}

type StrLit struct {
	exprBase
	Value string
	Label string // assigned by the checker, emitted in .rodata
}

type Ident struct {
	exprBase
	Name string
	Sym  *symbol
}

type Unary struct {
	exprBase
	Op string // "-", "!", "~", "*" (deref), "&" (address-of)
	X  Expr
}

type Binary struct {
	exprBase
	Op   string
	L, R Expr
	// PtrScale is the element size when this is pointer arithmetic.
	PtrScale int
}

type Assign struct {
	exprBase
	Op     string // "=" or a compound assignment such as "+="
	Target Expr
	Value  Expr
}

type Index struct {
	exprBase
	X, I  Expr
	Scale int
}

type Call struct {
	exprBase
	Name    string
	Args    []Expr
	Sym     *symbol
	Builtin string // non-empty for an intrinsic
}

type Cast struct {
	exprBase
	To *Type
	X  Expr
}

type SizeofType struct {
	exprBase
	Of *Type
}

// ---------------------------------------------------------------- statements

type Stmt interface {
	Line() int
}

type stmtBase struct{ line int }

func (s *stmtBase) Line() int { return s.line }

type VarDecl struct {
	stmtBase
	Name string
	VarT *Type
	Init Expr
	Sym  *symbol
}

type ExprStmt struct {
	stmtBase
	X Expr
}

type Block struct {
	stmtBase
	Stmts []Stmt
}

type If struct {
	stmtBase
	Cond Expr
	Then *Block
	Else Stmt // *Block or *If, may be nil
}

type While struct {
	stmtBase
	Cond Expr
	Body *Block
}

type For struct {
	stmtBase
	Init Stmt
	Cond Expr
	Post Stmt
	Body *Block
}

type Return struct {
	stmtBase
	Value Expr // nil for a bare return
}

type Break struct{ stmtBase }

type Continue struct{ stmtBase }

// ---------------------------------------------------------------- declarations

type Param struct {
	Name string
	Type *Type
	Line int
	Sym  *symbol
}

type FuncDecl struct {
	Name   string
	Params []*Param
	Result *Type
	Body   *Block
	Line   int
	Label  string
	Sym    *symbol
	// FrameSize is the number of bytes of locals, filled in by the checker.
	FrameSize int
	Locals    []*symbol
}

type GlobalDecl struct {
	Name  string
	VarT  *Type
	Init  []int // constant initialiser words/bytes, may be nil
	Line  int
	Label string
	Sym   *symbol
}

// File is a whole parsed program.
type File struct {
	Funcs   []*FuncDecl
	Globals []*GlobalDecl
	Strings []*StrLit
}
