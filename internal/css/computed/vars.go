package computed

import (
	"errors"

	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	tk "github.com/tomasweigenast/pdfgen/internal/css/tokens"
)

// maxVarDepth bounds the nesting of functions var() substitution goes
// through, so that pathological values cannot exhaust the stack.
const maxVarDepth = 64

// resolveVar substitutes the var() references in token (CSS Variables 1
// §3). The boolean is false when token holds no reference. A var() whose
// custom property is not set and that has no fallback becomes nothing.
func (s *Style) resolveVar(token syntax.Node, depth int, budget *varBudget) ([]syntax.Node, bool) {
	if !tk.CheckVar(token) || depth > maxVarDepth || budget.spent {
		return nil, false
	}

	fn, isFunction := token.(*syntax.FunctionBlock)
	if !isFunction || fn.LowerName != "var" {
		var items []syntax.Node
		if isFunction {
			items = fn.Arguments
		} else {
			items = token.(*syntax.ParenthesesBlock).Content
		}
		substituted := make([]syntax.Node, 0, len(items))
		for _, item := range items {
			switch item.(type) {
			case *syntax.FunctionBlock, *syntax.ParenthesesBlock:
				if resolved, ok := s.resolveVar(item, depth+1, budget); ok {
					substituted = append(substituted, resolved...)
					continue
				}
			}
			substituted = append(substituted, item)
		}
		line, column := token.Pos()
		var rebuilt syntax.Node
		if isFunction {
			rebuilt = syntax.NewFunctionBlock(line, column, fn.Name, substituted)
		} else {
			rebuilt = syntax.NewParenthesesBlock(line, column, substituted)
		}
		// The values substituted are already resolved, so rebuilt is not
		// resolved again: when a reference is left, because it is deeper
		// than maxVarDepth, doing so would visit every level twice, which
		// takes 2^maxVarDepth steps.
		return []syntax.Node{rebuilt}, true
	}

	arguments := tk.NewFunction(token).SplitCommaGroups(true)
	if len(arguments) == 0 || len(arguments[0]) != 1 {
		return []syntax.Node{}, true
	}
	name := ""
	if ident, ok := arguments[0][0].(*syntax.IdentToken); ok {
		name = ident.Value
	}
	if value := s.Custom(name); len(value) > 0 {
		budget.take(deepLen(value, budget.left+1))
		return value, true
	}
	if len(arguments) < 2 {
		return []syntax.Node{}, true
	}
	fallback := []syntax.Node{}
	for _, t := range arguments[1] {
		if resolved, ok := s.resolveVar(t, depth+1, budget); ok {
			fallback = append(fallback, resolved...)
		} else {
			fallback = append(fallback, t)
		}
	}
	return fallback, true
}

// maxVarTokens bounds the tokens a value has once its var() references are
// substituted. Every reference can multiply the size of the value, so a few
// hundred bytes of nested custom properties expand to billions of tokens;
// CSS Variables 1 §3.2 lets a user agent treat a value over its limit as
// invalid at computed-value time.
const maxVarTokens = 1 << 16

// maxContextVarTokens bounds the substituted tokens that all the custom
// properties of a document keep. Each property that repeats a large one keeps
// its own copy, so a stylesheet of a few thousand short declarations could
// otherwise hold gigabytes.
const maxContextVarTokens = 1 << 22

// keepVarTokens records n more substituted tokens kept by the document, and
// is false when that goes over maxContextVarTokens.
func (c *Context) keepVarTokens(n int) bool {
	if c.varTokens+n > maxContextVarTokens {
		return false
	}
	c.varTokens += n
	return true
}

var errVarTooLong = errors.New("var() substitution is too long")

// varBudget counts the tokens substitution has produced for one value.
type varBudget struct {
	left  int
	spent bool
}

// deepLen counts the nodes of nodes, those inside blocks and functions
// included, and stops counting once the total reaches limit. Blocks are
// shared between the values that substitute them, so the size of a value is
// not the size of its top-level list: ten nested levels of ten references
// each hold 10^10 nodes in a handful of slices.
func deepLen(nodes []syntax.Node, limit int) int {
	n := 0
	var walk func([]syntax.Node)
	walk = func(list []syntax.Node) {
		for _, node := range list {
			if n >= limit {
				return
			}
			n++
			switch b := node.(type) {
			case *syntax.FunctionBlock:
				walk(b.Arguments)
			case *syntax.ParenthesesBlock:
				walk(b.Content)
			case *syntax.SquareBracketsBlock:
				walk(b.Content)
			case *syntax.CurlyBracketsBlock:
				walk(b.Content)
			}
		}
	}
	walk(nodes)
	return n
}

// take uses n tokens of the budget and marks it spent when they do not fit.
func (b *varBudget) take(n int) {
	b.left -= n
	if b.left < 0 {
		b.spent = true
	}
}
