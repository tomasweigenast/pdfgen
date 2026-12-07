package tags

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

func TestSetPageEntries(t *testing.T) {
	page := writer.NewDict("Type", writer.Name("Page"))
	SetPageEntries(page, 3)
	if got, _ := page.Get("Tabs"); got != writer.Name("S") {
		t.Errorf("Tabs = %v, want /S", got)
	}
	if got, _ := page.Get("StructParents"); got != writer.Int(3) {
		t.Errorf("StructParents = %v, want 3", got)
	}
}
