package media

import (
	"io"
	"log/slog"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
)

func FuzzParse(f *testing.F) {
	for _, seed := range []string{"", "print", "only screen, PRINT", "all and (min-width: 1px)", "not print", ",", "(", "a b"} {
		f.Add(seed)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 16<<10 {
			t.Skip()
		}
		q, ok := Parse(logger, syntax.ParseComponentValueList(input, false))
		if !ok {
			if q != nil {
				t.Fatalf("invalid query gave %v", q)
			}
			return
		}
		if len(q) == 0 {
			t.Fatal("valid query with no media type")
		}
		for _, mediaType := range q {
			if mediaType == "" || syntax.AsciiLower(mediaType) != mediaType {
				t.Fatalf("media type %q is not a lower-case name", mediaType)
			}
		}
		if Evaluate(q, "print") != containsType(q, "print") {
			t.Fatalf("Evaluate disagrees for %v", q)
		}
	})
}

func containsType(q Query, name string) bool {
	for _, t := range q {
		if t == name || t == "all" {
			return true
		}
	}
	return false
}
