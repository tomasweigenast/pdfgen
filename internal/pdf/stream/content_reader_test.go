package stream

import (
	"bytes"
	"fmt"
	"strconv"
)

// A content stream reader for the tests (ISO 32000-1 §7.8.2, §8.2): it
// collects operands until an operator and checks that the operator is known
// and takes what it was given, so an operand that escapes its token shows up
// as an unknown operator or a wrong count.

type item struct {
	kind byte // n number, N name, s string, a array, d dictionary
	text string
	num  float64
	kids []item
}

type operation struct {
	op       string
	operands []item
}

// operandKinds gives the operands of each operator, one letter per operand:
// n number, N name, s string, a array, d dictionary or name (a property list).
// "*" repeats the number before it.
var operandKinds = map[string]string{
	"q": "", "Q": "", "h": "", "S": "", "s": "", "f": "", "f*": "", "B": "", "B*": "", "b": "", "b*": "",
	"n": "", "W": "", "W*": "", "BT": "", "ET": "", "T*": "", "EMC": "",
	"cm": "nnnnnn", "w": "n", "J": "n", "j": "n", "M": "n", "i": "n", "ri": "N", "gs": "N",
	"m": "nn", "l": "nn", "c": "nnnnnn", "v": "nnnn", "y": "nnnn", "re": "nnnn",
	"d": "an", "g": "n", "G": "n", "rg": "nnn", "RG": "nnn", "k": "nnnn", "K": "nnnn",
	"cs": "N", "CS": "N", "sh": "N", "Do": "N",
	"Tc": "n", "Tw": "n", "Tz": "n", "TL": "n", "Tr": "n", "Ts": "n", "Tf": "Nn",
	"Td": "nn", "TD": "nn", "Tm": "nnnnnn", "TJ": "a", "Tj": "s", "'": "s", "\"": "nns",
	"BMC": "N", "BDC": "Nd", "MP": "N", "DP": "Nd",
}

type lexer struct {
	b   []byte
	pos int
}

func isSpace(c byte) bool {
	switch c {
	case 0, '\t', '\n', '\f', '\r', ' ':
		return true
	}
	return false
}

func isDelimiter(c byte) bool {
	switch c {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

func (l *lexer) skip() {
	for l.pos < len(l.b) && isSpace(l.b[l.pos]) {
		l.pos++
	}
}

func (l *lexer) regular() string {
	start := l.pos
	for l.pos < len(l.b) && !isSpace(l.b[l.pos]) && !isDelimiter(l.b[l.pos]) {
		l.pos++
	}
	return string(l.b[start:l.pos])
}

func unhexDigit(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// operand reads one operand; a bare keyword is returned as an operator.
func (l *lexer) operand() (it item, keyword string, err error) {
	l.skip()
	if l.pos >= len(l.b) {
		return item{}, "", fmt.Errorf("unexpected end")
	}
	switch c := l.b[l.pos]; {
	case c == '/':
		l.pos++
		tok := l.regular()
		var out []byte
		for i := 0; i < len(tok); i++ {
			if tok[i] != '#' {
				out = append(out, tok[i])
				continue
			}
			if i+2 >= len(tok) {
				return item{}, "", fmt.Errorf("truncated #xx in %q", tok)
			}
			hi, ok1 := unhexDigit(tok[i+1])
			lo, ok2 := unhexDigit(tok[i+2])
			if !ok1 || !ok2 {
				return item{}, "", fmt.Errorf("bad #xx in %q", tok)
			}
			out = append(out, hi<<4|lo)
			i += 2
		}
		return item{kind: 'N', text: string(out)}, "", nil
	case c == '(':
		l.pos++
		depth := 1
		var out []byte
		for l.pos < len(l.b) {
			c := l.b[l.pos]
			l.pos++
			switch {
			case c == '\\' && l.pos < len(l.b):
				out = append(out, l.b[l.pos])
				l.pos++
			case c == '(':
				depth++
				out = append(out, c)
			case c == ')':
				depth--
				if depth == 0 {
					return item{kind: 's', text: string(out)}, "", nil
				}
				out = append(out, c)
			default:
				out = append(out, c)
			}
		}
		return item{}, "", fmt.Errorf("unterminated string")
	case c == '<' && l.pos+1 < len(l.b) && l.b[l.pos+1] == '<':
		l.pos += 2
		d := item{kind: 'd'}
		for {
			l.skip()
			if bytes.HasPrefix(l.b[l.pos:], []byte(">>")) {
				l.pos += 2
				return d, "", nil
			}
			k, kw, err := l.operand()
			if err != nil || kw != "" {
				return item{}, "", fmt.Errorf("bad dictionary (%v %q)", err, kw)
			}
			d.kids = append(d.kids, k)
		}
	case c == '<':
		l.pos++
		start := l.pos
		for l.pos < len(l.b) && l.b[l.pos] != '>' {
			if _, ok := unhexDigit(l.b[l.pos]); !ok && !isSpace(l.b[l.pos]) {
				return item{}, "", fmt.Errorf("bad hex digit %q", l.b[l.pos])
			}
			l.pos++
		}
		if l.pos >= len(l.b) {
			return item{}, "", fmt.Errorf("unterminated hex string")
		}
		s := string(l.b[start:l.pos])
		l.pos++
		return item{kind: 's', text: s}, "", nil
	case c == '[':
		l.pos++
		a := item{kind: 'a'}
		for {
			l.skip()
			if l.pos < len(l.b) && l.b[l.pos] == ']' {
				l.pos++
				return a, "", nil
			}
			k, kw, err := l.operand()
			if err != nil || kw != "" {
				return item{}, "", fmt.Errorf("bad array (%v %q)", err, kw)
			}
			a.kids = append(a.kids, k)
		}
	case isDelimiter(c):
		return item{}, "", fmt.Errorf("unexpected %q at %d", c, l.pos)
	}
	tok := l.regular()
	if f, err := strconv.ParseFloat(tok, 64); err == nil && validNumber(tok) {
		return item{kind: 'n', num: f, text: tok}, "", nil
	}
	return item{}, tok, nil
}

// validNumber reports whether tok is [+-]digits[.digits], with a digit.
func validNumber(tok string) bool {
	i, digits := 0, 0
	if i < len(tok) && (tok[i] == '+' || tok[i] == '-') {
		i++
	}
	for ; i < len(tok) && tok[i] >= '0' && tok[i] <= '9'; i++ {
		digits++
	}
	if i < len(tok) && tok[i] == '.' {
		i++
		for ; i < len(tok) && tok[i] >= '0' && tok[i] <= '9'; i++ {
			digits++
		}
	}
	return digits > 0 && i == len(tok)
}

// readContent splits a content stream into operations and checks them.
func readContent(b []byte) ([]operation, error) {
	l := &lexer{b: b}
	var ops []operation
	var stack []item
	for {
		l.skip()
		if l.pos >= len(l.b) {
			if len(stack) > 0 {
				return ops, fmt.Errorf("%d operands without an operator", len(stack))
			}
			return ops, nil
		}
		it, kw, err := l.operand()
		if err != nil {
			return ops, fmt.Errorf("at %d: %w", l.pos, err)
		}
		if kw == "" {
			stack = append(stack, it)
			continue
		}
		switch kw {
		case "BI":
			// Inline image: key/value pairs up to ID, then ASCII85 data up
			// to its end marker, then EI.
			if len(stack) > 0 {
				return ops, fmt.Errorf("BI after %d operands", len(stack))
			}
			var pairs []item
			for {
				k, w, err := l.operand()
				if err != nil {
					return ops, err
				}
				if w == "ID" {
					break
				}
				if w != "" {
					return ops, fmt.Errorf("keyword %q in an inline image dictionary", w)
				}
				pairs = append(pairs, k)
			}
			if l.pos >= len(l.b) || !isSpace(l.b[l.pos]) {
				return ops, fmt.Errorf("no space after ID")
			}
			l.pos++
			end := bytes.Index(l.b[l.pos:], []byte("~>"))
			if end < 0 {
				return ops, fmt.Errorf("inline image data without end marker")
			}
			l.pos += end + 2
			if _, w, err := l.operand(); err != nil || w != "EI" {
				return ops, fmt.Errorf("inline image not closed by EI (%v %q)", err, w)
			}
			ops = append(ops, operation{op: "BI", operands: pairs})
		case "scn", "SCN":
			for i, o := range stack {
				if o.kind != 'n' && (o.kind != 'N' || i != len(stack)-1) {
					return ops, fmt.Errorf("%s operand %d is %c", kw, i, o.kind)
				}
			}
			ops = append(ops, operation{op: kw, operands: stack})
			stack = nil
		case "sc", "SC":
			if len(stack) < 1 || len(stack) > 4 {
				return ops, fmt.Errorf("%s with %d operands", kw, len(stack))
			}
			for _, o := range stack {
				if o.kind != 'n' {
					return ops, fmt.Errorf("%s operand is %c", kw, o.kind)
				}
			}
			ops = append(ops, operation{op: kw, operands: stack})
			stack = nil
		default:
			kinds, ok := operandKinds[kw]
			if !ok {
				return ops, fmt.Errorf("unknown operator %q after %d operands", kw, len(stack))
			}
			if len(stack) != len(kinds) {
				return ops, fmt.Errorf("%s takes %d operands, has %d", kw, len(kinds), len(stack))
			}
			for i, k := range []byte(kinds) {
				got := stack[i].kind
				if k == 'd' && (got == 'N' || got == 'd') || got == k {
					continue
				}
				return ops, fmt.Errorf("%s operand %d is %c, want %c", kw, i, got, k)
			}
			ops = append(ops, operation{op: kw, operands: stack})
			stack = nil
		}
	}
}
