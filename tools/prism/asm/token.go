package asm

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

type tokenKind int

const (
	tokEOF tokenKind = iota
	tokEOL
	tokIdent
	tokNumber
	tokString
	tokPunct
)

type token struct {
	kind tokenKind
	text string
	val  int // for tokNumber
	line int
	col  int
}

func (t token) String() string {
	switch t.kind {
	case tokEOF:
		return "end of file"
	case tokEOL:
		return "end of line"
	case tokString:
		return strconv.Quote(t.text)
	default:
		return t.text
	}
}

func (t token) is(text string) bool { return t.kind == tokPunct && t.text == text }

// scanner turns assembly source into a token stream. Comments (`#`, `;`, `//`)
// run to end of line; newlines are significant, since one statement is one line.
type scanner struct {
	src  string
	pos  int
	line int
	col  int
}

func newScanner(src string) *scanner {
	return &scanner{src: src, line: 1, col: 1}
}

func (s *scanner) errorf(line int, format string, args ...any) error {
	return fmt.Errorf("line %d: %s", line, fmt.Sprintf(format, args...))
}

func isIdentStart(r byte) bool {
	return r == '_' || r == '.' || r == '$' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func isIdentPart(r byte) bool {
	return isIdentStart(r) || (r >= '0' && r <= '9')
}

func (s *scanner) tokens() ([]token, error) {
	var out []token
	for {
		t, err := s.next()
		if err != nil {
			return nil, err
		}
		out = append(out, t)
		if t.kind == tokEOF {
			return out, nil
		}
	}
}

func (s *scanner) next() (token, error) {
	for s.pos < len(s.src) {
		c := s.src[s.pos]
		switch {
		case c == '\n':
			t := token{kind: tokEOL, text: "\\n", line: s.line, col: s.col}
			s.pos++
			s.line++
			s.col = 1
			return t, nil
		case c == ' ' || c == '\t' || c == '\r':
			s.pos++
			s.col++
		case c == '#' || c == ';':
			s.skipLine()
		case c == '/' && s.pos+1 < len(s.src) && s.src[s.pos+1] == '/':
			s.skipLine()
		default:
			return s.scanToken()
		}
	}
	return token{kind: tokEOF, line: s.line, col: s.col}, nil
}

func (s *scanner) skipLine() {
	for s.pos < len(s.src) && s.src[s.pos] != '\n' {
		s.pos++
	}
}

func (s *scanner) scanToken() (token, error) {
	start, line, col := s.pos, s.line, s.col
	c := s.src[s.pos]

	switch {
	case isIdentStart(c):
		for s.pos < len(s.src) && isIdentPart(s.src[s.pos]) {
			s.pos++
		}
		text := s.src[start:s.pos]
		s.col += len(text)
		return token{kind: tokIdent, text: text, line: line, col: col}, nil

	case unicode.IsDigit(rune(c)):
		for s.pos < len(s.src) && (isIdentPart(s.src[s.pos]) && s.src[s.pos] != '.') {
			s.pos++
		}
		text := s.src[start:s.pos]
		s.col += len(text)
		v, err := parseIntLiteral(text)
		if err != nil {
			return token{}, s.errorf(line, "bad number %q: %v", text, err)
		}
		return token{kind: tokNumber, text: text, val: v, line: line, col: col}, nil

	case c == '\'':
		s.pos++
		v, err := s.scanEscaped('\'')
		if err != nil {
			return token{}, s.errorf(line, "%v", err)
		}
		if s.pos >= len(s.src) || s.src[s.pos] != '\'' {
			return token{}, s.errorf(line, "unterminated character literal")
		}
		s.pos++
		return token{kind: tokNumber, text: "char", val: int(v), line: line, col: col}, nil

	case c == '"':
		s.pos++
		var b strings.Builder
		for {
			if s.pos >= len(s.src) || s.src[s.pos] == '\n' {
				return token{}, s.errorf(line, "unterminated string")
			}
			if s.src[s.pos] == '"' {
				s.pos++
				break
			}
			v, err := s.scanEscaped('"')
			if err != nil {
				return token{}, s.errorf(line, "%v", err)
			}
			b.WriteByte(v)
		}
		return token{kind: tokString, text: b.String(), line: line, col: col}, nil
	}

	// Punctuation, longest match first so << and >> beat < and >.
	for _, p := range []string{"<<", ">>", ",", "(", ")", "+", "-", "*", "/", "%", "&", "|", "^", "~", ":", "@", "="} {
		if strings.HasPrefix(s.src[s.pos:], p) {
			s.pos += len(p)
			s.col += len(p)
			return token{kind: tokPunct, text: p, line: line, col: col}, nil
		}
	}
	return token{}, s.errorf(line, "unexpected character %q", string(c))
}

// scanEscaped reads one possibly-escaped character from inside a quoted literal.
func (s *scanner) scanEscaped(quote byte) (byte, error) {
	if s.pos >= len(s.src) {
		return 0, fmt.Errorf("unexpected end of input in literal")
	}
	c := s.src[s.pos]
	s.pos++
	if c != '\\' {
		return c, nil
	}
	if s.pos >= len(s.src) {
		return 0, fmt.Errorf("dangling escape in literal")
	}
	e := s.src[s.pos]
	s.pos++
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
		if s.pos+1 >= len(s.src) {
			return 0, fmt.Errorf("truncated \\x escape")
		}
		v, err := strconv.ParseUint(s.src[s.pos:s.pos+2], 16, 8)
		if err != nil {
			return 0, fmt.Errorf("bad \\x escape: %v", err)
		}
		s.pos += 2
		return byte(v), nil
	}
	return 0, fmt.Errorf("unknown escape \\%c", e)
}

// parseIntLiteral accepts decimal, 0x/0X hex, 0b binary and 0o/0 octal, with
// underscores allowed as digit separators.
func parseIntLiteral(text string) (int, error) {
	t := strings.ReplaceAll(text, "_", "")
	v, err := strconv.ParseInt(t, 0, 64)
	if err == nil {
		return int(v), nil
	}
	// strconv rejects 0b/0o in some Go versions' base-0 mode only for uints;
	// retry explicitly so error messages stay useful.
	lower := strings.ToLower(t)
	switch {
	case strings.HasPrefix(lower, "0b"):
		v, err2 := strconv.ParseInt(lower[2:], 2, 64)
		if err2 == nil {
			return int(v), nil
		}
	case strings.HasPrefix(lower, "0x"):
		v, err2 := strconv.ParseInt(lower[2:], 16, 64)
		if err2 == nil {
			return int(v), nil
		}
	}
	return 0, err
}
