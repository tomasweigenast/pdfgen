package layout

import (
	"runtime"
	"testing"
	"weak"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

// Flex containers lay their items out several times to measure them, and
// each nested level multiplies those layouts. The resume point of every line
// was kept in a table of the context until the end of the page, which kept
// alive every line laid out only to be measured: nested inline flex columns
// held hundreds of megabytes of dropped lines, and the live heap grew with
// the number of layouts instead of with the size of the document.
func TestContextDoesNotKeepLinesAlive(t *testing.T) {
	ctx := &Context{}
	line := &boxes.LineBox{}
	resume := ResumeAt{0: nil}
	ctx.setLineResumeAt(line, resume)
	if got := ctx.lineResumeAt(line); got == nil {
		t.Fatal("the resume point of the line is lost")
	}
	dropped := weak.Make(line)
	line = nil
	runtime.GC()
	if dropped.Value() != nil {
		t.Error("the context keeps a dropped line alive")
	}
	runtime.KeepAlive(ctx)
}
