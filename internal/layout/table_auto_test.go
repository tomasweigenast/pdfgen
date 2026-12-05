package layout

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

func TestTableWidthsOfWrapperWithoutTableFailsLayout(t *testing.T) {
	ctx := &Context{}
	wrapper := boxes.New(boxes.KindBlock, "div", nil, nil, nil)
	tableWidthsOf(ctx, wrapper)
	if ctx.err == nil {
		t.Error("layout did not fail for a table wrapper without a table")
	}
}
