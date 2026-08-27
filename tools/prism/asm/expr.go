package asm

import (
	"fmt"
	"strings"
)

// resolver looks up a symbol. `ok` is false for a symbol that exists in the
// program but whose address is not known yet (a forward reference during
// layout); an unknown symbol is reported as an error at emit time.
type resolver struct {
	lookup func(name string) (int, bool)
	here   int // value of `$`, the address of the current statement
}

// node is an expression tree node. Expressions are re-evaluated on every layout
// pass, because symbol values move as the layout settles.
type node interface {
	eval(r resolver) (int, bool, error)
	String() string
}

type numNode struct{ v int }

func (n *numNode) eval(resolver) (int, bool, error) { return n.v, true, nil }
func (n *numNode) String() string                   { return fmt.Sprintf("%d", n.v) }

type symNode struct{ name string }

func (n *symNode) eval(r resolver) (int, bool, error) {
	if n.name == "$" {
		return r.here, true, nil
	}
	v, ok := r.lookup(n.name)
	if !ok {
		return 0, false, nil
	}
	return v, true, nil
}
func (n *symNode) String() string { return n.name }

type unaryNode struct {
	op string
	x  node
}

func (n *unaryNode) eval(r resolver) (int, bool, error) {
	v, ok, err := n.x.eval(r)
	if err != nil || !ok {
		return 0, ok, err
	}
	switch n.op {
	case "-":
		return -v, true, nil
	case "+":
		return v, true, nil
	case "~":
		return ^v, true, nil
	case "lo":
		return v & 0xFF, true, nil
	case "hi":
		return (v >> 8) & 0xFF, true, nil
	}
	return 0, false, fmt.Errorf("unknown unary operator %q", n.op)
}
func (n *unaryNode) String() string { return n.op + "(" + n.x.String() + ")" }

type binNode struct {
	op   string
	x, y node
}

func (n *binNode) eval(r resolver) (int, bool, error) {
	a, ok1, err := n.x.eval(r)
	if err != nil {
		return 0, false, err
	}
	b, ok2, err := n.y.eval(r)
	if err != nil {
		return 0, false, err
	}
	if !ok1 || !ok2 {
		return 0, false, nil
	}
	switch n.op {
	case "+":
		return a + b, true, nil
	case "-":
		return a - b, true, nil
	case "*":
		return a * b, true, nil
	case "/":
		if b == 0 {
			return 0, false, fmt.Errorf("division by zero")
		}
		return a / b, true, nil
	case "%":
		if b == 0 {
			return 0, false, fmt.Errorf("division by zero")
		}
		return a % b, true, nil
	case "&":
		return a & b, true, nil
	case "|":
		return a | b, true, nil
	case "^":
		return a ^ b, true, nil
	case "<<":
		return a << uint(b), true, nil
	case ">>":
		return a >> uint(b), true, nil
	}
	return 0, false, fmt.Errorf("unknown operator %q", n.op)
}
func (n *binNode) String() string {
	return "(" + n.x.String() + " " + n.op + " " + n.y.String() + ")"
}

// exprParser is a precedence-climbing parser over a line's tokens.
type exprParser struct {
	toks []token
	pos  int
}

var precedence = map[string]int{
	"|": 1, "^": 1,
	"&":  2,
	"<<": 3, ">>": 3,
	"+": 4, "-": 4,
	"*": 5, "/": 5, "%": 5,
}

func (p *exprParser) peek() token {
	if p.pos < len(p.toks) {
		return p.toks[p.pos]
	}
	return token{kind: tokEOF}
}

func (p *exprParser) parseExpr(minPrec int) (node, error) {
	lhs, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for {
		t := p.peek()
		if t.kind != tokPunct {
			return lhs, nil
		}
		prec, ok := precedence[t.text]
		if !ok || prec < minPrec {
			return lhs, nil
		}
		p.pos++
		rhs, err := p.parseExpr(prec + 1)
		if err != nil {
			return nil, err
		}
		lhs = &binNode{op: t.text, x: lhs, y: rhs}
	}
}

func (p *exprParser) parseUnary() (node, error) {
	t := p.peek()
	if t.kind == tokPunct && (t.text == "-" || t.text == "+" || t.text == "~") {
		p.pos++
		x, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &unaryNode{op: t.text, x: x}, nil
	}
	return p.parsePrimary()
}

func (p *exprParser) parsePrimary() (node, error) {
	t := p.peek()
	switch {
	case t.kind == tokNumber:
		p.pos++
		return &numNode{v: t.val}, nil

	case t.kind == tokIdent:
		p.pos++
		name := t.text
		// lo(x) and hi(x) extract the halves of a 16-bit value, for hand-written
		// li/lhi pairs.
		if fn := strings.ToLower(name); (fn == "lo" || fn == "hi") && p.peek().is("(") {
			p.pos++
			x, err := p.parseExpr(0)
			if err != nil {
				return nil, err
			}
			if !p.peek().is(")") {
				return nil, fmt.Errorf("missing ) after %s(", fn)
			}
			p.pos++
			return &unaryNode{op: fn, x: x}, nil
		}
		return &symNode{name: name}, nil

	case t.is("("):
		p.pos++
		x, err := p.parseExpr(0)
		if err != nil {
			return nil, err
		}
		if !p.peek().is(")") {
			return nil, fmt.Errorf("missing )")
		}
		p.pos++
		return x, nil
	}
	return nil, fmt.Errorf("expected an expression, found %s", t)
}
