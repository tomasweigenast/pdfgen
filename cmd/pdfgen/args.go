package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// config holds what the command line asks for.
type config struct {
	input, output string

	stylesheets             []string
	attachments             []string
	attachmentRelationships []string
	pdfIdentifier           string
	pdfVariant              string
	pdfVersion              string
	pdfForms, pdfTags       bool
	uncompressedPDF         bool
	xmpMetadata             []string
	customMetadata          bool
	outputIntent            string
	presentationalHints     bool
	optimizeImages          bool
	jpegQuality, dpi        *int
	fullFonts, hinting      bool
	cacheFolder             string
	zoom                    float64
	shaper                  string

	encoding            string
	mediaType           string
	baseURL             string
	baseURLSet          bool
	timeout             int
	timeoutSet          bool
	allowedProtocols    string
	allowedProtocolsSet bool
	noHTTPRedirects     bool
	blockPrivate        bool
	failOnHTTPErrors    bool
	httpHeaders         []string

	verbose, debug, quiet bool

	// action is the option that stops the parsing and prints something.
	action optionKind
}

// maxZoom is the largest value of --zoom: a larger zoom makes a PDF file that
// viewers cannot open, and a smaller one than 0.001 a page without size.
const maxZoom = 10000

// usageError is a mistake in the command line. The command prints the usage
// and exits with status 2.
type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

func usageErrorf(format string, args ...any) error {
	return &usageError{fmt.Sprintf(format, args...)}
}

func intValue(v string) *int {
	n, _ := parseInt(v)
	return &n
}

func floatValue(v string) float64 {
	f, _ := parseFloat(v)
	return f
}

// parseInt reads a decimal integer like most scripting languages do: surrounding
// white space, a sign and underscores between digits are accepted.
func parseInt(s string) (int, error) {
	t, ok := dropUnderscores(strings.TrimSpace(s))
	if !ok {
		return 0, errors.New("invalid")
	}
	n, err := strconv.ParseInt(t, 10, 0)
	return int(n), err
}

// parseFloat reads a number like parseInt does.
func parseFloat(s string) (float64, error) {
	t, ok := dropUnderscores(strings.TrimSpace(s))
	if !ok {
		return 0, errors.New("invalid")
	}
	return strconv.ParseFloat(t, 64)
}

// dropUnderscores removes the underscores that separate digits, such as the
// one in 1_000, and reports false for an underscore anywhere else.
func dropUnderscores(s string) (string, bool) {
	if !strings.Contains(s, "_") {
		return s, true
	}
	digit := func(i int) bool { return i >= 0 && i < len(s) && s[i] >= '0' && s[i] <= '9' }
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '_' {
			b.WriteByte(s[i])
		} else if !digit(i-1) || !digit(i+1) {
			return "", false
		}
	}
	return b.String(), true
}

// newFlagSet registers every option of the table in a flag set. Setting a flag
// validates the value and stores it in cfg; an invalid value is a usageError.
func newFlagSet(cfg *config) *flag.FlagSet {
	fs := flag.NewFlagSet("pdfgen", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	for _, o := range options {
		if o.kind == kindHelp || o.kind == kindInfo || o.kind == kindVersion {
			continue
		}
		fs.Func(o.long, o.help, func(v string) error {
			switch o.kind {
			case kindInt:
				if _, err := parseInt(v); err != nil {
					return usageErrorf("argument %s: invalid int value: %s", o.names(), quote(v))
				}
			case kindFloat:
				f, err := parseFloat(v)
				if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
					return usageErrorf("argument %s: invalid float value: %s", o.names(), quote(v))
				}
				if f != 0 && (math.Abs(f) < o.minValue || o.maxValue != 0 && f > o.maxValue) {
					return usageErrorf("argument %s: value out of range: %s", o.names(), quote(v))
				}
			case kindChoice:
				if !slices.Contains(o.choices, v) {
					quoted := make([]string, len(o.choices))
					for i, c := range o.choices {
						quoted[i] = quote(c)
					}
					return usageErrorf("argument %s: invalid choice: %s (choose from %s)",
						o.names(), quote(v), strings.Join(quoted, ", "))
				}
			}
			o.set(cfg, v)
			return nil
		})
	}
	return fs
}

// quote shows a value in single quotes,, with double quotes when the value has a single quote.
func quote(s string) string {
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		return `"` + s + `"`
	}
	return "'" + strings.ReplaceAll(s, "'", `\'`) + "'"
}

var negativeNumber = regexp.MustCompile(`^-\d+$|^-\d*\.\d+$`)

// token is a command-line word after classification.
type token struct {
	text     string
	opt      *option // the option the word names, when it is one
	explicit *string // the value attached to the option, if any
	short    bool    // the word is written with a single dash
	fromEq   bool    // the attached value follows an =
	unknown  bool    // the word looks like an option but names none
	isArg    bool    // the word is a plain argument
}

// classify tells what a word of the command line is. It follows the usual
// conventions: a long option may be abbreviated when that is not
// ambiguous, a value may be attached with = or, for a short option, directly,
// and a word with a space or the look of a negative number is an argument.
func classify(word string) (token, error) {
	t := token{text: word}
	if !strings.HasPrefix(word, "-") || word == "-" {
		t.isArg = true
		return t, nil
	}
	if o := lookup(word); o != nil {
		t.opt, t.short = o, !strings.HasPrefix(word, "--")
		return t, nil
	}
	if name, value, ok := strings.Cut(word, "="); ok {
		if o := lookup(name); o != nil {
			t.opt, t.short, t.explicit, t.fromEq = o, !strings.HasPrefix(name, "--"), &value, true
			return t, nil
		}
	}
	if strings.HasPrefix(word, "--") {
		prefix, value, hasValue := strings.Cut(word, "=")
		var matches []*option
		for _, o := range options {
			if strings.HasPrefix("--"+o.long, prefix) {
				matches = append(matches, o)
			}
		}
		switch len(matches) {
		case 0:
		case 1:
			t.opt = matches[0]
			if hasValue {
				t.explicit, t.fromEq = &value, true
			}
			return t, nil
		default:
			names := make([]string, len(matches))
			for i, o := range matches {
				names[i] = "--" + o.long
			}
			return t, usageErrorf("ambiguous option: %s could match %s", word, strings.Join(names, ", "))
		}
	} else if o := lookup(word[:2]); o != nil {
		value := word[2:]
		t.opt, t.short, t.explicit = o, true, &value
		return t, nil
	}
	if negativeNumber.MatchString(word) || strings.Contains(word, " ") {
		t.isArg = true
		return t, nil
	}
	t.unknown = true
	return t, nil
}

// lookup finds the option spelled exactly like word, "-s" or "--stylesheet".
func lookup(word string) *option {
	for _, o := range options {
		if word == "--"+o.long || (o.short != "" && word == "-"+o.short) {
			return o
		}
	}
	return nil
}

// parseArgs reads the command line. Options may come before, between and
// after the two positional arguments. It stops at the first option that
// prints something, such as --help, and reports it in cfg.action.
func parseArgs(args []string) (*config, error) {
	cfg := &config{mediaType: "print", action: kindBool}
	fs := newFlagSet(cfg)

	var tokens []token
	var rest []string // the arguments after --
	for i, a := range args {
		if a == "--" {
			rest = args[i+1:]
			break
		}
		t, err := classify(a)
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, t)
	}

	var (
		positional []string
		extras     []string
		seen       *option // the option of the exclusive group given first
	)
	// apply handles one option, with its value when it takes one.
	apply := func(o *option, value string) error {
		switch o.kind {
		case kindHelp, kindInfo, kindVersion:
			cfg.action = o.kind
			return nil
		}
		if o.exclusive {
			if seen != nil && seen != o {
				return usageErrorf("argument %s: not allowed with argument %s", o.names(), seen.names())
			}
			seen = o
		}
		if !o.kind.takesValue() {
			value = "true"
		}
		return fs.Set(o.long, value)
	}

	for i := 0; i < len(tokens) && cfg.action == kindBool; i++ {
		t := tokens[i]
		if t.isArg {
			positional = append(positional, t.text)
			continue
		}
		if t.unknown {
			extras = append(extras, t.text)
			continue
		}
		o, hasValue, value := t.opt, t.explicit != nil, ""
		if hasValue {
			value = *t.explicit
		}
		if hasValue && !o.kind.takesValue() {
			// Short options without a value may be grouped: -pq.
			var err error
			if o, hasValue, value, err = ungroup(apply, t, &extras); err != nil {
				return nil, err
			}
		}
		if o == nil {
			continue
		}
		if o.kind.takesValue() && !hasValue {
			if i+1 >= len(tokens) || !tokens[i+1].isArg {
				return nil, usageErrorf("argument %s: expected one argument", o.names())
			}
			i++
			value = tokens[i].text
		}
		if err := apply(o, value); err != nil {
			return nil, err
		}
	}
	if cfg.action != kindBool {
		return cfg, nil
	}

	positional = append(positional, rest...)
	if len(positional) < len(positionals) {
		missing := make([]string, 0, len(positionals))
		for _, p := range positionals[len(positional):] {
			missing = append(missing, p.name)
		}
		return nil, usageErrorf("the following arguments are required: %s", strings.Join(missing, ", "))
	}
	extras = append(extras, positional[len(positionals):]...)
	if len(extras) > 0 {
		return nil, usageErrorf("unrecognized arguments: %s", strings.Join(extras, " "))
	}
	cfg.input, cfg.output = positional[0], positional[1]
	return cfg, nil
}

// ungroup handles the options without a value that come before the last of
// a group such as -pq, whose text after the first option is in t.explicit. It
// returns the last option, which the caller applies, and its value if it was
// attached. A long option or an = leaves nothing to group and is an error.
func ungroup(apply func(*option, string) error, t token, extras *[]string) (*option, bool, string, error) {
	o, text := t.opt, *t.explicit
	if !t.short || t.fromEq {
		return nil, false, "", usageErrorf("argument %s: ignored explicit argument %s", o.names(), quote(text))
	}
	for {
		if err := apply(o, ""); err != nil {
			return nil, false, "", err
		}
		r, size := utf8.DecodeRuneInString(text)
		next := lookup("-" + string(r))
		if next == nil {
			*extras = append(*extras, "-"+text)
			return nil, false, "", nil
		}
		text = text[size:]
		if next.kind.takesValue() {
			return next, text != "", text, nil
		}
		if text == "" {
			return next, false, "", nil
		}
		o = next
	}
}
