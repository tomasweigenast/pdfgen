package pdfgen_test

import (
	"strings"
	"testing"
	"time"
)

// Vertical documents keep the bounds of horizontal ones: long lines, many
// pages, deeply nested boxes and many boxes laid out as images.
func TestHostileVerticalDocumentsRender(t *testing.T) {
	for name, source := range map[string]string{
		"long line": `<html style="writing-mode: vertical-rl">` + strings.Repeat("漢字かな", 20000),
		"pages": `<html style="writing-mode: vertical-lr"><style>@page { size: 60px 40px; margin: 0 }</style>` +
			strings.Repeat("<p>漢字 abc</p>", 3000),
		"nested": `<html style="writing-mode: vertical-rl">` + strings.Repeat("<div style='padding: 1px'>", 500) + "漢",
		"islands": `<html style="writing-mode: vertical-rl">` +
			strings.Repeat("<table><tr><td>a<span style='display: inline-flex'>b</span></table><span style='float: left'>c</span>", 2000),
		"nested islands": `<html style="writing-mode: vertical-rl">` +
			strings.Repeat("<div style='display: flex'><table><tr><td>", 90) + "x",
	} {
		t.Run(name, func(t *testing.T) {
			renderBounded(t, source, 1<<30, 2*time.Minute)
		})
	}
}
