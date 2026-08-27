package pebble

import (
	"fmt"
	"strconv"
	"strings"
)

type tokKind int

const (
	tEOF tokKind = iota
	tIdent
	tInt
	tString
	tChar
	tKeyword
	tOp
)

type tok struct {
	kind tokKind
	text string
	ival int
	line int
}

func (t tok) String() string {
	switch t.kind {
	case tEOF:
		return "end of file"
	case tString:
		return strconv.Quote(t.text)
	default:
		return t.text
	}
}

func (t tok) isOp(s string) bool      { return t.kind == tOp && t.text == s }
func (t tok) isKeyword(s string) bool { return t.kind == tKeyword && t.text == s }

var keywords = map[string]bool{
	"fn": true, "let": true, "var": true, "return": true, "if": true,
	"else": true, "while": true, "for": true, "break": true, "continue": true,
	"int": true, "char": true, "void": true, "bool": true,
	"true": true, "false": true, "as": true, "sizeof": true,
}

// Longest-first so that multi-character operators win.
var operators = []string{
	"<<=", ">>=",
	"&&", "||", "==", "!=", "<=", ">=", "<<", ">>",
	"+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "->",
	"+", "-", "*", "/", "%", "&", "|", "^", "~", "!", "=", "<", ">",
	"(", ")", "{", "}", "[", "]", ",", ";", ":",
}

type lexer struct {
	src  string
	pos  int
	line int
	file string
}

func (l *lexer) errorf(line int, format string, args ...any) error {
	return fmt.Errorf("%s:%d: %s", l.file, line, fmt.Sprintf(format, args...))
}

func (l *lexer) all() ([]tok, error) {
	var out []tok
	l.line = 1
	for {
		t, err := l.next()
		if err != nil {
			return nil, err
		}
		out = append(out, t)
		if t.kind == tEOF {
			return out, nil
		}
	}
}

func (l *lexer) next() (tok, error) {
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch {
		case c == '\n':
			l.line++
			l.pos++
		case c == ' ' || c == '\t' || c == '\r':
			l.pos++
		case c == '/' && l.peekAt(1) == '/':
			for l.pos < len(l.src) && l.src[l.pos] != '\n' {
				l.pos++
			}
		case c == '/' && l.peekAt(1) == '*':
			start := l.line
			l.pos += 2
			for {
				if l.pos+1 >= len(l.src) {
					return tok{}, l.errorf(start, "unterminated block comment")
				}
				if l.src[l.pos] == '*' && l.src[l.pos+1] == '/' {
					l.pos += 2
					break
				}
				if l.src[l.pos] == '\n' {
					l.line++
				}
				l.pos++
			}
		case c == '#':
			for l.pos < len(l.src) && l.src[l.pos] != '\n' {
				l.pos++
			}
		default:
			return l.scan()
		}
	}
	return tok{kind: tEOF, line: l.line}, nil
}

func (l *lexer) peekAt(n int) byte {
	if l.pos+n < len(l.src) {
		return l.src[l.pos+n]
	}
	return 0
}

func isAlpha(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func (l *lexer) scan() (tok, error) {
	line := l.line
	c := l.src[l.pos]

	if isAlpha(c) {
		start := l.pos
		for l.pos < len(l.src) && (isAlpha(l.src[l.pos]) || isDigit(l.src[l.pos])) {
			l.pos++
		}
		text := l.src[start:l.pos]
		if keywords[text] {
			return tok{kind: tKeyword, text: text, line: line}, nil
		}
		return tok{kind: tIdent, text: text, line: line}, nil
	}

	if isDigit(c) {
		start := l.pos
		for l.pos < len(l.src) && (isAlpha(l.src[l.pos]) || isDigit(l.src[l.pos])) {
			l.pos++
		}
		text := strings.ReplaceAll(l.src[start:l.pos], "_", "")
		v, err := strconv.ParseInt(text, 0, 64)
		if err != nil {
			return tok{}, l.errorf(line, "bad integer literal %q", text)
		}
		return tok{kind: tInt, text: text, ival: int(v), line: line}, nil
	}

	if c == '\'' {
		l.pos++
		v, err := l.escaped()
		if err != nil {
			return tok{}, l.errorf(line, "%v", err)
		}
		if l.pos >= len(l.src) || l.src[l.pos] != '\'' {
			return tok{}, l.errorf(line, "unterminated character literal")
		}
		l.pos++
		return tok{kind: tChar, text: string(rune(v)), ival: int(v), line: line}, nil
	}

	if c == '"' {
		l.pos++
		var b strings.Builder
		for {
			if l.pos >= len(l.src) || l.src[l.pos] == '\n' {
				return tok{}, l.errorf(line, "unterminated string literal")
			}
			if l.src[l.pos] == '"' {
				l.pos++
				break
			}
			v, err := l.escaped()
			if err != nil {
				return tok{}, l.errorf(line, "%v", err)
			}
			b.WriteByte(v)
		}
		return tok{kind: tString, text: b.String(), line: line}, nil
	}

	for _, op := range operators {
		if strings.HasPrefix(l.src[l.pos:], op) {
			l.pos += len(op)
			return tok{kind: tOp, text: op, line: line}, nil
		}
	}
	return tok{}, l.errorf(line, "unexpected character %q", string(c))
}

func (l *lexer) escaped() (byte, error) {
	if l.pos >= len(l.src) {
		return 0, fmt.Errorf("unexpected end of input")
	}
	c := l.src[l.pos]
	l.pos++
	if c != '\\' {
		return c, nil
	}
	if l.pos >= len(l.src) {
		return 0, fmt.Errorf("dangling escape")
	}
	e := l.src[l.pos]
	l.pos++
	switch e {
	case 'n':
		return '\n', nil
	case 'r':
		return '\r', nil
	case 't':
		return '\t', nil
	case '0':
		return 0, nil
	case '\\', '\'', '"':
		return e, nil
	case 'x':
		if l.pos+1 >= len(l.src) {
			return 0, fmt.Errorf("truncated \\x escape")
		}
		v, err := strconv.ParseUint(l.src[l.pos:l.pos+2], 16, 8)
		if err != nil {
			return 0, fmt.Errorf("bad \\x escape")
		}
		l.pos += 2
		return byte(v), nil
	}
	return 0, fmt.Errorf("unknown escape \\%c", e)
}
