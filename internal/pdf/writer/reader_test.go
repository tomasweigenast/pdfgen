package writer

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
)

// A minimal PDF object reader for the tests. It follows ISO 32000-1 §7.2 and
// §7.3 closely and knows nothing about the writer, so what it reads back is
// what any conforming reader would.

type (
	rName string
	rStr  []byte
	rRef  int
	rArr  []any
	rDict struct {
		keys []rName
		vals []any
	}
	// rKeyword is a regular-character token that is neither a number nor a
	// name, such as "true", "nan" or "R".
	rKeyword string
)

type reader struct {
	b   []byte
	pos int
}

func isWhite(c byte) bool {
	switch c {
	case 0, '\t', '\n', '\f', '\r', ' ':
		return true
	}
	return false
}

func isDelim(c byte) bool {
	switch c {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

func (r *reader) skipSpace() {
	for r.pos < len(r.b) && isWhite(r.b[r.pos]) {
		r.pos++
	}
}

func (r *reader) done() bool {
	r.skipSpace()
	return r.pos >= len(r.b)
}

var errEOF = errors.New("unexpected end of input")

// object reads one object. A "N 0 R" sequence is read as a single reference.
func (r *reader) object() (any, error) {
	r.skipSpace()
	if r.pos >= len(r.b) {
		return nil, errEOF
	}
	switch c := r.b[r.pos]; {
	case c == '/':
		return r.name()
	case c == '(':
		return r.literal()
	case c == '<' && r.pos+1 < len(r.b) && r.b[r.pos+1] == '<':
		return r.dict()
	case c == '<':
		return r.hex()
	case c == '[':
		return r.array()
	case c == '%':
		return nil, fmt.Errorf("comment at %d", r.pos)
	case isDelim(c):
		return nil, fmt.Errorf("unexpected %q at %d", c, r.pos)
	}
	tok := r.regular()
	if n, err := strconv.ParseInt(string(tok), 10, 64); err == nil {
		save := r.pos
		if g, ok := r.regularAfterSpace(); ok && string(g) == "0" {
			if k, ok := r.regularAfterSpace(); ok && string(k) == "R" {
				return rRef(n), nil
			}
		}
		r.pos = save
		return n, nil
	}
	if isNumber(tok) {
		f, err := strconv.ParseFloat(string(tok), 64)
		if err != nil {
			return nil, err
		}
		return f, nil
	}
	switch string(tok) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	case "null":
		return nil, nil
	}
	return rKeyword(tok), nil
}

func (r *reader) regular() []byte {
	start := r.pos
	for r.pos < len(r.b) && !isWhite(r.b[r.pos]) && !isDelim(r.b[r.pos]) {
		r.pos++
	}
	return r.b[start:r.pos]
}

func (r *reader) regularAfterSpace() ([]byte, bool) {
	r.skipSpace()
	if r.pos >= len(r.b) || isDelim(r.b[r.pos]) {
		return nil, false
	}
	return r.regular(), true
}

// isNumber reports whether tok is [+-]digits[.digits] with at least a digit.
func isNumber(tok []byte) bool {
	i := 0
	if i < len(tok) && (tok[i] == '+' || tok[i] == '-') {
		i++
	}
	digits := 0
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

func unhex(c byte) (byte, bool) {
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

func (r *reader) name() (any, error) {
	r.pos++ // the solidus
	tok := r.regular()
	out := make([]byte, 0, len(tok))
	for i := 0; i < len(tok); i++ {
		if tok[i] != '#' {
			out = append(out, tok[i])
			continue
		}
		if i+2 >= len(tok) {
			return nil, fmt.Errorf("truncated #xx escape in name %q", tok)
		}
		hi, ok1 := unhex(tok[i+1])
		lo, ok2 := unhex(tok[i+2])
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("bad #xx escape in name %q", tok)
		}
		out = append(out, hi<<4|lo)
		i += 2
	}
	return rName(out), nil
}

// literal reads a literal string, with the end-of-line normalization of
// §7.3.4.2: an unescaped CR or CRLF reads as LF.
func (r *reader) literal() (any, error) {
	r.pos++ // the parenthesis
	depth := 1
	var out []byte
	for r.pos < len(r.b) {
		c := r.b[r.pos]
		r.pos++
		switch c {
		case '(':
			depth++
			out = append(out, c)
		case ')':
			depth--
			if depth == 0 {
				return rStr(out), nil
			}
			out = append(out, c)
		case '\r':
			if r.pos < len(r.b) && r.b[r.pos] == '\n' {
				r.pos++
			}
			out = append(out, '\n')
		case '\\':
			if r.pos >= len(r.b) {
				return nil, errEOF
			}
			e := r.b[r.pos]
			r.pos++
			switch e {
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case 'b':
				out = append(out, '\b')
			case 'f':
				out = append(out, '\f')
			case '\r':
				if r.pos < len(r.b) && r.b[r.pos] == '\n' {
					r.pos++
				}
			case '\n':
			case '0', '1', '2', '3', '4', '5', '6', '7':
				v := int(e - '0')
				for k := 0; k < 2 && r.pos < len(r.b) && r.b[r.pos] >= '0' && r.b[r.pos] <= '7'; k++ {
					v = v*8 + int(r.b[r.pos]-'0')
					r.pos++
				}
				out = append(out, byte(v))
			default:
				out = append(out, e)
			}
		default:
			out = append(out, c)
		}
	}
	return nil, errEOF
}

func (r *reader) hex() (any, error) {
	r.pos++ // the angle bracket
	var out []byte
	var half, have = byte(0), false
	for r.pos < len(r.b) {
		c := r.b[r.pos]
		r.pos++
		if c == '>' {
			if have {
				out = append(out, half<<4)
			}
			return rStr(out), nil
		}
		if isWhite(c) {
			continue
		}
		v, ok := unhex(c)
		if !ok {
			return nil, fmt.Errorf("bad hex digit %q", c)
		}
		if have {
			out = append(out, half<<4|v)
			have = false
		} else {
			half, have = v, true
		}
	}
	return nil, errEOF
}

func (r *reader) array() (any, error) {
	r.pos++ // the bracket
	a := rArr{}
	for {
		r.skipSpace()
		if r.pos >= len(r.b) {
			return nil, errEOF
		}
		if r.b[r.pos] == ']' {
			r.pos++
			return a, nil
		}
		o, err := r.object()
		if err != nil {
			return nil, err
		}
		a = append(a, o)
	}
}

func (r *reader) dict() (any, error) {
	r.pos += 2 // the two angle brackets
	d := rDict{}
	for {
		r.skipSpace()
		if r.pos >= len(r.b) {
			return nil, errEOF
		}
		if bytes.HasPrefix(r.b[r.pos:], []byte(">>")) {
			r.pos += 2
			return d, nil
		}
		k, err := r.object()
		if err != nil {
			return nil, err
		}
		key, ok := k.(rName)
		if !ok {
			return nil, fmt.Errorf("dictionary key is %T, not a name", k)
		}
		v, err := r.object()
		if err != nil {
			return nil, err
		}
		d.keys = append(d.keys, key)
		d.vals = append(d.vals, v)
	}
}
