package pebble

import (
	"fmt"
)

type parser struct {
	toks []tok
	pos  int
	file string
}

func parse(src, filename string) (*File, error) {
	lx := &lexer{src: src, file: filename}
	toks, err := lx.all()
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks, file: filename}
	return p.parseFile()
}

func (p *parser) peek() tok { return p.toks[p.pos] }
func (p *parser) at(n int) tok {
	if p.pos+n < len(p.toks) {
		return p.toks[p.pos+n]
	}
	return p.toks[len(p.toks)-1]
}
func (p *parser) advance() tok {
	t := p.toks[p.pos]
	if p.pos < len(p.toks)-1 {
		p.pos++
	}
	return t
}

func (p *parser) errorf(line int, format string, args ...any) error {
	return fmt.Errorf("%s:%d: %s", p.file, line, fmt.Sprintf(format, args...))
}

func (p *parser) expectOp(op string) error {
	if !p.peek().isOp(op) {
		return p.errorf(p.peek().line, "expected %q, found %s", op, p.peek())
	}
	p.advance()
	return nil
}

func (p *parser) expectIdent() (tok, error) {
	t := p.peek()
	if t.kind != tIdent {
		return t, p.errorf(t.line, "expected an identifier, found %s", t)
	}
	p.advance()
	return t, nil
}

// ---------------------------------------------------------------- top level

func (p *parser) parseFile() (*File, error) {
	f := &File{}
	for p.peek().kind != tEOF {
		switch {
		case p.peek().isKeyword("fn"):
			fn, err := p.parseFunc()
			if err != nil {
				return nil, err
			}
			f.Funcs = append(f.Funcs, fn)
		case p.peek().isKeyword("var"):
			g, err := p.parseGlobal()
			if err != nil {
				return nil, err
			}
			f.Globals = append(f.Globals, g)
		default:
			return nil, p.errorf(p.peek().line, "expected `fn` or `var` at the top level, found %s", p.peek())
		}
	}
	return f, nil
}

func (p *parser) parseFunc() (*FuncDecl, error) {
	line := p.advance().line // fn
	name, err := p.expectIdent()
	if err != nil {
		return nil, err
	}
	fn := &FuncDecl{Name: name.text, Line: line, Result: typeVoid}
	if err := p.expectOp("("); err != nil {
		return nil, err
	}
	for !p.peek().isOp(")") {
		pname, err := p.expectIdent()
		if err != nil {
			return nil, err
		}
		if err := p.expectOp(":"); err != nil {
			return nil, err
		}
		ptype, err := p.parseType()
		if err != nil {
			return nil, err
		}
		fn.Params = append(fn.Params, &Param{Name: pname.text, Type: ptype, Line: pname.line})
		if p.peek().isOp(",") {
			p.advance()
			continue
		}
		break
	}
	if err := p.expectOp(")"); err != nil {
		return nil, err
	}
	if p.peek().isOp("->") {
		p.advance()
		t, err := p.parseType()
		if err != nil {
			return nil, err
		}
		fn.Result = t
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	fn.Body = body
	return fn, nil
}

func (p *parser) parseGlobal() (*GlobalDecl, error) {
	line := p.advance().line // var
	name, err := p.expectIdent()
	if err != nil {
		return nil, err
	}
	if err := p.expectOp(":"); err != nil {
		return nil, err
	}
	t, err := p.parseType()
	if err != nil {
		return nil, err
	}
	g := &GlobalDecl{Name: name.text, VarT: t, Line: line}
	if p.peek().isOp("=") {
		p.advance()
		vals, err := p.parseConstInit(t)
		if err != nil {
			return nil, err
		}
		g.Init = vals
	}
	if err := p.expectOp(";"); err != nil {
		return nil, err
	}
	return g, nil
}

// parseConstInit parses a global initialiser: a constant expression, or a
// braced list for an array.
func (p *parser) parseConstInit(t *Type) ([]int, error) {
	if p.peek().isOp("{") {
		line := p.advance().line
		var vals []int
		for !p.peek().isOp("}") {
			v, err := p.parseConstExpr()
			if err != nil {
				return nil, err
			}
			vals = append(vals, v)
			if p.peek().isOp(",") {
				p.advance()
				continue
			}
			break
		}
		if err := p.expectOp("}"); err != nil {
			return nil, err
		}
		if t.Kind != kArray {
			return nil, p.errorf(line, "a braced initialiser needs an array type, not %s", t)
		}
		if len(vals) > t.Len {
			return nil, p.errorf(line, "%d initialisers for an array of %d", len(vals), t.Len)
		}
		return vals, nil
	}
	if p.peek().kind == tString {
		t2 := p.advance()
		if t.Kind != kArray || t.Elem.Kind != kChar {
			return nil, p.errorf(t2.line, "a string initialiser needs a char array, not %s", t)
		}
		vals := make([]int, 0, len(t2.text)+1)
		for _, c := range []byte(t2.text) {
			vals = append(vals, int(c))
		}
		vals = append(vals, 0)
		if len(vals) > t.Len {
			return nil, p.errorf(t2.line, "string of %d bytes does not fit in %s", len(vals), t)
		}
		return vals, nil
	}
	v, err := p.parseConstExpr()
	if err != nil {
		return nil, err
	}
	return []int{v}, nil
}

// parseConstExpr evaluates a constant expression at parse time. Globals are
// initialised from the data image, so their initialisers cannot involve
// run-time values.
func (p *parser) parseConstExpr() (int, error) {
	e, err := p.parseExpr()
	if err != nil {
		return 0, err
	}
	v, ok := constFold(e)
	if !ok {
		return 0, p.errorf(e.Line(), "global initialisers must be constant expressions")
	}
	return v, nil
}

func constFold(e Expr) (int, bool) {
	switch n := e.(type) {
	case *IntLit:
		return n.Value, true
	case *Unary:
		v, ok := constFold(n.X)
		if !ok {
			return 0, false
		}
		switch n.Op {
		case "-":
			return -v, true
		case "~":
			return ^v, true
		case "!":
			if v == 0 {
				return 1, true
			}
			return 0, true
		}
	case *Binary:
		a, ok1 := constFold(n.L)
		b, ok2 := constFold(n.R)
		if !ok1 || !ok2 {
			return 0, false
		}
		switch n.Op {
		case "+":
			return a + b, true
		case "-":
			return a - b, true
		case "*":
			return a * b, true
		case "/":
			if b == 0 {
				return 0, false
			}
			return a / b, true
		case "%":
			if b == 0 {
				return 0, false
			}
			return a % b, true
		case "&":
			return a & b, true
		case "|":
			return a | b, true
		case "^":
			return a ^ b, true
		case "<<":
			return a << uint(b), true
		case ">>":
			return a >> uint(b), true
		}
	case *SizeofType:
		return n.Of.size(), true
	}
	return 0, false
}

// ---------------------------------------------------------------- types

func (p *parser) parseType() (*Type, error) {
	t := p.peek()
	switch {
	case t.isOp("*"):
		p.advance()
		elem, err := p.parseType()
		if err != nil {
			return nil, err
		}
		return ptrTo(elem), nil

	case t.isOp("["):
		p.advance()
		n, err := p.parseConstExpr()
		if err != nil {
			return nil, err
		}
		if n <= 0 {
			return nil, p.errorf(t.line, "array length must be positive")
		}
		if err := p.expectOp("]"); err != nil {
			return nil, err
		}
		elem, err := p.parseType()
		if err != nil {
			return nil, err
		}
		return arrayOf(elem, n), nil

	case t.isKeyword("int"):
		p.advance()
		return typeInt, nil
	case t.isKeyword("char"):
		p.advance()
		return typeChar, nil
	case t.isKeyword("bool"):
		p.advance()
		return typeBool, nil
	case t.isKeyword("void"):
		p.advance()
		return typeVoid, nil
	}
	return nil, p.errorf(t.line, "expected a type, found %s", t)
}

// ---------------------------------------------------------------- statements

func (p *parser) parseBlock() (*Block, error) {
	line := p.peek().line
	if err := p.expectOp("{"); err != nil {
		return nil, err
	}
	b := &Block{stmtBase: stmtBase{line: line}}
	for !p.peek().isOp("}") {
		if p.peek().kind == tEOF {
			return nil, p.errorf(line, "unterminated block")
		}
		s, err := p.parseStmt()
		if err != nil {
			return nil, err
		}
		b.Stmts = append(b.Stmts, s)
	}
	p.advance()
	return b, nil
}

func (p *parser) parseStmt() (Stmt, error) {
	t := p.peek()
	switch {
	case t.isOp("{"):
		return p.parseBlock()

	case t.isKeyword("let"), t.isKeyword("var"):
		return p.parseLet()

	case t.isKeyword("if"):
		p.advance()
		cond, err := p.parseParenExpr()
		if err != nil {
			return nil, err
		}
		then, err := p.parseBlock()
		if err != nil {
			return nil, err
		}
		st := &If{stmtBase: stmtBase{line: t.line}, Cond: cond, Then: then}
		if p.peek().isKeyword("else") {
			p.advance()
			if p.peek().isKeyword("if") {
				els, err := p.parseStmt()
				if err != nil {
					return nil, err
				}
				st.Else = els
			} else {
				els, err := p.parseBlock()
				if err != nil {
					return nil, err
				}
				st.Else = els
			}
		}
		return st, nil

	case t.isKeyword("while"):
		p.advance()
		cond, err := p.parseParenExpr()
		if err != nil {
			return nil, err
		}
		body, err := p.parseBlock()
		if err != nil {
			return nil, err
		}
		return &While{stmtBase: stmtBase{line: t.line}, Cond: cond, Body: body}, nil

	case t.isKeyword("for"):
		p.advance()
		if err := p.expectOp("("); err != nil {
			return nil, err
		}
		st := &For{stmtBase: stmtBase{line: t.line}}
		if !p.peek().isOp(";") {
			var err error
			if p.peek().isKeyword("let") || p.peek().isKeyword("var") {
				st.Init, err = p.parseLet()
				if err != nil {
					return nil, err
				}
			} else {
				e, err := p.parseExpr()
				if err != nil {
					return nil, err
				}
				st.Init = &ExprStmt{stmtBase: stmtBase{line: e.Line()}, X: e}
				if err := p.expectOp(";"); err != nil {
					return nil, err
				}
			}
		} else {
			p.advance()
		}
		if !p.peek().isOp(";") {
			e, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			st.Cond = e
		}
		if err := p.expectOp(";"); err != nil {
			return nil, err
		}
		if !p.peek().isOp(")") {
			e, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			st.Post = &ExprStmt{stmtBase: stmtBase{line: e.Line()}, X: e}
		}
		if err := p.expectOp(")"); err != nil {
			return nil, err
		}
		body, err := p.parseBlock()
		if err != nil {
			return nil, err
		}
		st.Body = body
		return st, nil

	case t.isKeyword("return"):
		p.advance()
		st := &Return{stmtBase: stmtBase{line: t.line}}
		if !p.peek().isOp(";") {
			e, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			st.Value = e
		}
		return st, p.expectOp(";")

	case t.isKeyword("break"):
		p.advance()
		return &Break{stmtBase{line: t.line}}, p.expectOp(";")

	case t.isKeyword("continue"):
		p.advance()
		return &Continue{stmtBase{line: t.line}}, p.expectOp(";")

	case t.isOp(";"):
		p.advance()
		return &Block{stmtBase: stmtBase{line: t.line}}, nil
	}

	e, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	return &ExprStmt{stmtBase: stmtBase{line: e.Line()}, X: e}, p.expectOp(";")
}

func (p *parser) parseLet() (Stmt, error) {
	line := p.advance().line // let / var
	name, err := p.expectIdent()
	if err != nil {
		return nil, err
	}
	if err := p.expectOp(":"); err != nil {
		return nil, err
	}
	t, err := p.parseType()
	if err != nil {
		return nil, err
	}
	d := &VarDecl{stmtBase: stmtBase{line: line}, Name: name.text, VarT: t}
	if p.peek().isOp("=") {
		p.advance()
		e, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		d.Init = e
	}
	return d, p.expectOp(";")
}

func (p *parser) parseParenExpr() (Expr, error) {
	if err := p.expectOp("("); err != nil {
		return nil, err
	}
	e, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	return e, p.expectOp(")")
}

// ---------------------------------------------------------------- expressions

// Binary operator precedence, loosest first.
var binPrec = map[string]int{
	"||": 1,
	"&&": 2,
	"|":  3,
	"^":  4,
	"&":  5,
	"==": 6, "!=": 6,
	"<": 7, "<=": 7, ">": 7, ">=": 7,
	"<<": 8, ">>": 8,
	"+": 9, "-": 9,
	"*": 10, "/": 10, "%": 10,
}

var assignOps = map[string]bool{
	"=": true, "+=": true, "-=": true, "*=": true, "/=": true, "%=": true,
	"&=": true, "|=": true, "^=": true, "<<=": true, ">>=": true,
}

func (p *parser) parseExpr() (Expr, error) {
	lhs, err := p.parseBinary(1)
	if err != nil {
		return nil, err
	}
	t := p.peek()
	if t.kind == tOp && assignOps[t.text] {
		p.advance()
		rhs, err := p.parseExpr() // right associative
		if err != nil {
			return nil, err
		}
		return &Assign{exprBase: exprBase{line: t.line}, Op: t.text, Target: lhs, Value: rhs}, nil
	}
	return lhs, nil
}

func (p *parser) parseBinary(minPrec int) (Expr, error) {
	lhs, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for {
		t := p.peek()
		if t.isKeyword("as") {
			p.advance()
			to, err := p.parseType()
			if err != nil {
				return nil, err
			}
			lhs = &Cast{exprBase: exprBase{line: t.line}, To: to, X: lhs}
			continue
		}
		if t.kind != tOp {
			return lhs, nil
		}
		prec, ok := binPrec[t.text]
		if !ok || prec < minPrec {
			return lhs, nil
		}
		p.advance()
		rhs, err := p.parseBinary(prec + 1)
		if err != nil {
			return nil, err
		}
		lhs = &Binary{exprBase: exprBase{line: t.line}, Op: t.text, L: lhs, R: rhs}
	}
}

func (p *parser) parseUnary() (Expr, error) {
	t := p.peek()
	if t.kind == tOp {
		switch t.text {
		case "-", "!", "~", "*", "&":
			p.advance()
			x, err := p.parseUnary()
			if err != nil {
				return nil, err
			}
			return &Unary{exprBase: exprBase{line: t.line}, Op: t.text, X: x}, nil
		case "+":
			p.advance()
			return p.parseUnary()
		}
	}
	if t.isKeyword("sizeof") {
		p.advance()
		if err := p.expectOp("("); err != nil {
			return nil, err
		}
		to, err := p.parseType()
		if err != nil {
			return nil, err
		}
		if err := p.expectOp(")"); err != nil {
			return nil, err
		}
		return &SizeofType{exprBase: exprBase{line: t.line}, Of: to}, nil
	}
	return p.parsePostfix()
}

func (p *parser) parsePostfix() (Expr, error) {
	x, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	for {
		t := p.peek()
		switch {
		case t.isOp("["):
			p.advance()
			idx, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			if err := p.expectOp("]"); err != nil {
				return nil, err
			}
			x = &Index{exprBase: exprBase{line: t.line}, X: x, I: idx}
		case t.isOp("("):
			id, ok := x.(*Ident)
			if !ok {
				return nil, p.errorf(t.line, "only named functions can be called")
			}
			p.advance()
			call := &Call{exprBase: exprBase{line: t.line}, Name: id.Name}
			for !p.peek().isOp(")") {
				a, err := p.parseExpr()
				if err != nil {
					return nil, err
				}
				call.Args = append(call.Args, a)
				if p.peek().isOp(",") {
					p.advance()
					continue
				}
				break
			}
			if err := p.expectOp(")"); err != nil {
				return nil, err
			}
			x = call
		default:
			return x, nil
		}
	}
}

func (p *parser) parsePrimary() (Expr, error) {
	t := p.peek()
	switch {
	case t.kind == tInt:
		p.advance()
		return &IntLit{exprBase: exprBase{line: t.line}, Value: t.ival}, nil
	case t.kind == tChar:
		p.advance()
		return &IntLit{exprBase: exprBase{line: t.line}, Value: t.ival}, nil
	case t.kind == tString:
		p.advance()
		return &StrLit{exprBase: exprBase{line: t.line}, Value: t.text}, nil
	case t.isKeyword("true"):
		p.advance()
		return &IntLit{exprBase: exprBase{line: t.line}, Value: 1}, nil
	case t.isKeyword("false"):
		p.advance()
		return &IntLit{exprBase: exprBase{line: t.line}, Value: 0}, nil
	case t.kind == tIdent:
		p.advance()
		return &Ident{exprBase: exprBase{line: t.line}, Name: t.text}, nil
	case t.isOp("("):
		p.advance()
		e, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		return e, p.expectOp(")")
	}
	return nil, p.errorf(t.line, "expected an expression, found %s", t)
}
