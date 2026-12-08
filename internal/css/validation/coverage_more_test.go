package validation

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// TestValidatorsAcceptAndRefuse checks validators that only had indirect
// coverage: each valid value gives a value without warnings, and each
// invalid one is ignored with a warning.
func TestValidatorsAcceptAndRefuse(t *testing.T) {
	valid := []string{
		"transform-origin: left top", "transform-origin: 10px 20% 3px", "transform-origin: center",
		"border-spacing: 1px", "border-spacing: 1px 2px",
		"border-top-left-radius: 1px 2%",
		"outline-color: invert", "outline-color: red",
		"color: light-dark(red, blue)",
		"min-width: auto", "min-height: 10px", "max-width: none", "max-height: 50%",
		"vertical-align: super", "vertical-align: 10%", "vertical-align: -1px",
		"display: inline-block", "display: block flow-root", "display: list-item", "display: inline flex",
		"display: table-cell", "display: none",
		"position: absolute", "position: running(header)", "position: static",
		"opacity: 0.5", "opacity: 2", "z-index: auto", "z-index: -3",
		"appearance: none", "appearance: auto",
		"content: normal", "content: \"a\" counter(x) open-quote", "content: url(a.png) / \"alt\"",
		"content: element(header)", "content: target-counter(attr(href), page)",
		"quotes: none", "quotes: auto", "quotes: \"«\" \"»\" \"‹\" \"›\"",
		"bookmark-label: \"x\" counter(a)", "bookmark-level: none", "bookmark-level: 2",
		"font-language-override: normal", "font-language-override: \"TRK\"",
		"font-feature-settings: \"liga\" off, \"smcp\"",
		"page: auto", "page: chapter", "bleed: 3mm", "bleed: auto", "marks: crop cross", "marks: none",
		"orphans: 3", "widows: 1", "column-gap: normal", "row-gap: 1px",
		"text-decoration-thickness: from-font", "text-decoration-thickness: 1px",
		"tab-size: 4", "tab-size: 1em",
		"hyphens: auto", "hyphenate-character: \"-\"", "hyphenate-character: auto",
		"hyphenate-limit-zone: 10%", "hyphenate-limit-chars: 5 2 2", "hyphenate-limit-chars: auto",
		"image-resolution: 300dpi", "image-resolution: 2dppx", "image-resolution: -1dpi",
		"anchor: \"a\"", "lang: none", "lang: \"en\"", "tab-size: -1",
		"transform: translate(1px) scale(2) rotate(1turn) skewX(1deg) matrix(1, 0, 0, 1, 0, 0)",
		"order: -2",
		"background-image: none, url(a.png)",
		"column-rule: 1px solid red", "gap: 1px 2px", "grid-gap: 3px", "grid-row-gap: 1px",
		"border-block: 1px solid", "border-inline-start: 2px dotted red",
		"margin-inline: 1px 2px", "padding-block: 3px",
	}
	for _, css := range valid {
		capture := capturedLogs(t)
		declarations := preprocessCSS(css)
		logs := capture()
		if len(declarations) == 0 || len(logs) != 0 {
			t.Errorf("%q: %d declarations, logs %q", css, len(declarations), logs)
		}
	}

	invalid := []string{
		"transform-origin: top top", "border-spacing: 1px 2px 3px", "border-spacing: -1px",
		"outline-color: 1px", "color: light-dark(red)",
		"min-width: none", "max-width: auto", "vertical-align: 1",
		"display: inline inline", "display: bar", "position: running(1)", "opacity: red",
		"z-index: 1.5", "appearance: bar",
		"content: counter()", "quotes: \"a\"", "quotes: 1 2",
		"bookmark-label: 1", "bookmark-level: 0", "bookmark-level: 1.5",
		"font-language-override: 1", "font-feature-settings: \"toolong\"",
		"page: 1", "bleed: red", "marks: crop crop", "marks: none crop",
		"orphans: 0", "orphans: 1.5", "column-gap: -1px",
		"text-decoration-thickness: red", "tab-size: 1.5", "display: contents",
		"hyphens: maybe", "hyphenate-character: 1", "hyphenate-limit-zone: auto",
		"hyphenate-limit-chars: 1 2 3 4", "hyphenate-limit-chars: a",
		"image-resolution: from-image", "image-resolution: 2dppx snap", "image-resolution: 1px",
		"anchor: none", "lang: attr(lang)",
		"transform: translate(1px, 2px, 3px)", "transform: rotate(1px)", "transform: none none",
		"order: 1.5",
	}
	for _, css := range invalid {
		capture := capturedLogs(t)
		declarations := preprocessCSS(css)
		logs := capture()
		if len(declarations) != 0 || len(logs) == 0 || !strings.Contains(logs[0], "Ignored") {
			t.Errorf("%q: %d declarations, logs %q, want it ignored", css, len(declarations), logs)
		}
	}
}

// capturedLogs starts capturing warnings and returns a function that stops
// and returns them.
func capturedLogs(t *testing.T) func() []string {
	t.Helper()
	capture := logging.StartCaptureLevel(slog.LevelWarn)
	return func() []string {
		capture.Close()
		return capture.Lines()
	}
}

func preprocessCSS(css string) []Declaration {
	return PreprocessDeclarations(nil, testBaseURL, syntax.ParseBlocksContents(css, false, false))
}
