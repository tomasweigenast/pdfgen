package syntax

import (
	"strings"
	"testing"
)

func nestingDepth(nodes []Node) int {
	depth := 0
	for len(nodes) > 0 {
		var inner []Node
		for _, n := range nodes {
			switch b := n.(type) {
			case *ParenthesesBlock:
				inner = b.Content
			case *SquareBracketsBlock:
				inner = b.Content
			case *CurlyBracketsBlock:
				inner = b.Content
			case *FunctionBlock:
				inner = b.Arguments
			}
		}
		if inner == nil {
			break
		}
		depth++
		nodes = inner
	}
	return depth
}

// Consumers of component values (serializer, selector and value parsers)
// recurse once per block level, so unbounded nesting overflows the stack.
func TestNestingDepthIsBounded(t *testing.T) {
	for _, open := range []string{"(", "[", "{", "f("} {
		nodes := ParseComponentValueList(strings.Repeat(open, 4*MaxNestingDepth)+"x", false)
		if d := nestingDepth(nodes); d > MaxNestingDepth {
			t.Fatalf("%q: depth %d > %d", open, d, MaxNestingDepth)
		}
		if !containsParseError(nodes) {
			t.Fatalf("%q: no parse error for too deep nesting", open)
		}
		Serialize(nodes)
	}
	// Nesting up to the limit is kept intact, including what follows it.
	src := strings.Repeat("(", MaxNestingDepth) + strings.Repeat(")", MaxNestingDepth) + " a"
	nodes := ParseComponentValueList(src, false)
	if containsParseError(nodes) || nestingDepth(nodes) != MaxNestingDepth || len(nodes) != 3 {
		t.Fatalf("depth %d, %d nodes", nestingDepth(nodes), len(nodes))
	}
}
