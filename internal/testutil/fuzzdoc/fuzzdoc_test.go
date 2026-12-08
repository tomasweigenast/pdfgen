package fuzzdoc

import (
	"math/rand"
	"strings"
	"testing"
)

func randomInputs(n, size int) [][]byte {
	r := rand.New(rand.NewSource(1))
	out := make([][]byte, n)
	for i := range out {
		b := make([]byte, r.Intn(size))
		r.Read(b)
		out[i] = b
	}
	return out
}

func TestDeterministic(t *testing.T) {
	for _, in := range randomInputs(200, 2048) {
		cfg := Config{}
		a := Generate(in, cfg)
		b := Generate(append([]byte(nil), in...), cfg)
		if a != b {
			t.Fatalf("same input gave different documents:\n%s\n%s", a, b)
		}
	}
}

func TestDifferentInputsDiffer(t *testing.T) {
	seen := map[string]bool{}
	for _, in := range randomInputs(100, 512) {
		seen[Generate(in, Config{})] = true
	}
	if len(seen) < 50 {
		t.Fatalf("only %d distinct documents out of 100 inputs", len(seen))
	}
}

func TestBounds(t *testing.T) {
	configs := []Config{
		{},
		{MaxNodes: 1, MaxBytes: 1},
		{MaxNodes: 5, MaxBytes: 1000},
		{MaxNodes: 1000, MaxBytes: 4096, MaxSpan: 3},
		{Features: Tables, MaxNodes: 10},
		{Features: SVG | Images, MaxBytes: 2048},
	}
	for _, cfg := range configs {
		n := cfg.normalized()
		for _, in := range randomInputs(300, 8192) {
			doc := Generate(in, cfg)
			if len(doc) > n.MaxBytes {
				t.Fatalf("%+v: %d bytes, more than %d", cfg, len(doc), n.MaxBytes)
			}
			if !strings.HasPrefix(doc, head) || !strings.HasSuffix(doc, tail) {
				t.Fatalf("%+v: broken skeleton: %s", cfg, doc)
			}
			body := doc[strings.Index(doc, mid)+len(mid):]
			// An SVG shape may hold several tags but counts as one node,
			// so count each SVG subtree as a single element here.
			for {
				i := strings.Index(body, "<svg ")
				if i < 0 {
					break
				}
				j := strings.Index(body[i:], "</svg>")
				body = body[:i] + "<g>" + body[i+j+len("</svg>"):]
			}
			tags := strings.Count(body, "<") - strings.Count(body, "</")
			if tags > n.MaxNodes {
				t.Fatalf("%+v: %d elements, more than %d: %s", cfg, tags, n.MaxNodes, body)
			}
		}
	}
}

func TestBalancedTags(t *testing.T) {
	void := map[string]bool{"br": true, "img": true, "col": true}
	for _, in := range randomInputs(300, 4096) {
		doc := Generate(in, Config{MaxBytes: 3000})
		body := doc[strings.Index(doc, mid)+len(mid) : len(doc)-len(tail)]
		var stack []string
		for rest := body; ; {
			i := strings.IndexByte(rest, '<')
			if i < 0 {
				break
			}
			rest = rest[i+1:]
			end := strings.IndexAny(rest, " >/")
			name := rest[:end]
			switch {
			case strings.HasPrefix(name, "/") || (end == 0 && rest[0] == '/'):
				j := strings.IndexByte(rest, '>')
				closing := rest[1:j]
				if len(stack) == 0 || stack[len(stack)-1] != closing {
					t.Fatalf("unbalanced </%s> in %s", closing, body)
				}
				stack = stack[:len(stack)-1]
			case void[name]:
			default:
				j := strings.IndexByte(rest, '>')
				if rest[j-1] != '/' {
					stack = append(stack, name)
				}
			}
		}
		if len(stack) != 0 {
			t.Fatalf("unclosed %v in %s", stack, body)
		}
	}
}

func TestFeaturesFocus(t *testing.T) {
	for _, in := range randomInputs(200, 4096) {
		doc := Generate(in, Config{Features: FlowBlocks})
		for _, s := range []string{"<table", "<svg", "<img", "@page", "display:grid", "display:flex", "float:"} {
			if strings.Contains(doc, s) {
				t.Fatalf("FlowBlocks document contains %q: %s", s, doc)
			}
		}
	}
	var tables, svgs int
	for _, in := range randomInputs(200, 4096) {
		doc := Generate(in, Config{})
		if strings.Contains(doc, "<table") {
			tables++
		}
		if strings.Contains(doc, "<svg") {
			svgs++
		}
	}
	if tables == 0 || svgs == 0 {
		t.Fatalf("All rarely uses its groups: %d tables, %d svgs", tables, svgs)
	}
}

func TestEmptyInput(t *testing.T) {
	// Zero bytes choose the first alternative everywhere: the @page rule
	// with its defaults and no body elements.
	want := head + "@page{size:200px 150px;margin:10px;}" + mid + tail
	if got := Generate(nil, Config{}); got != want {
		t.Fatalf("empty input gave %q, want %q", got, want)
	}
	if got := Generate(nil, Config{Features: FlowBlocks}); got != head+mid+tail {
		t.Fatalf("empty FlowBlocks input gave %q", got)
	}
}

func FuzzGenerate(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte("abcdefghijklmnop"))
	f.Fuzz(func(t *testing.T, in []byte) {
		doc := Generate(in, Config{MaxBytes: 4096})
		if len(doc) > 4096 {
			t.Fatalf("%d bytes", len(doc))
		}
	})
}
