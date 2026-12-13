package computed

import (
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/logging"
)

func TestWritingModeIsInheritedFromTheRoot(t *testing.T) {
	s := family(t, "writing-mode: vertical-rl; text-orientation: upright", "", "")
	for i, style := range s {
		if got := style.WritingMode(); got != "vertical-rl" {
			t.Errorf("style %d: writing-mode = %v, want vertical-rl", i, got)
		}
		if got := style.VerticalFlow(); got != VerticalRL {
			t.Errorf("style %d: VerticalFlow = %v, want vertical-rl", i, got)
		}
		if got := style.TextOrientation(); got != "upright" {
			t.Errorf("style %d: text-orientation = %v, want upright", i, got)
		}
	}
	if got := family(t, "")[0].VerticalFlow(); got != HorizontalTB {
		t.Errorf("initial VerticalFlow = %v, want horizontal-tb", got)
	}
}

func TestWritingModeOfDescendantsIsIgnored(t *testing.T) {
	logs := logging.StartCapture()
	defer logs.Close()
	s := family(t, "writing-mode: vertical-lr", "writing-mode: horizontal-tb", "writing-mode: vertical-rl")
	for i, style := range s {
		if got := style.WritingMode(); got != "vertical-lr" {
			t.Errorf("style %d: writing-mode = %v, want vertical-lr", i, got)
		}
	}
	warnings := strings.Join(logs.Warnings(), "\n")
	for _, k := range []string{"horizontal-tb", "vertical-rl"} {
		if !strings.Contains(warnings, "Ignored writing-mode: "+k) {
			t.Errorf("no warning for writing-mode: %s in %q", k, warnings)
		}
	}

	// A horizontal root ignores a vertical descendant.
	logs2 := logging.StartCapture()
	defer logs2.Close()
	if got := family(t, "", "writing-mode: vertical-rl")[1].VerticalFlow(); got != HorizontalTB {
		t.Errorf("VerticalFlow under a horizontal root = %v", got)
	}
}

func TestHorizontalIslands(t *testing.T) {
	tests := []struct {
		css    string
		island bool
	}{
		{"display: block", false},
		{"display: inline", false},
		{"display: inline-block", false},
		{"display: list-item", false},
		{"display: table", true},
		{"display: inline-table", true},
		{"display: table-cell", true},
		{"display: flex", true},
		{"display: inline-grid", true},
		{"float: left", true},
		{"float: footnote", false},
		{"column-count: 2", true},
		{"column-width: 10em", true},
		{"position: running(header)", true},
		{"position: absolute", false},
	}
	for _, test := range tests {
		s := family(t, "writing-mode: vertical-rl", test.css, "")
		if got := s[1].VerticalFlow() == HorizontalTB; got != test.island {
			t.Errorf("%s: horizontal = %v, want %v", test.css, got, test.island)
		}
		// The content of a horizontal box is horizontal too.
		if got := s[2].VerticalFlow() == HorizontalTB; got != test.island {
			t.Errorf("%s: child horizontal = %v, want %v", test.css, got, test.island)
		}
	}
	// The root element is never laid out apart.
	if got := family(t, "writing-mode: vertical-rl; display: flex")[0].VerticalFlow(); got != VerticalRL {
		t.Errorf("flex root: VerticalFlow = %v", got)
	}
}

func TestPageStylesAreHorizontal(t *testing.T) {
	root := family(t, "writing-mode: vertical-rl")[0]
	page := NewStyle(root.Context(), root, root, declare("margin-top: 3px"), "", "")
	page.MarkPageContext()
	footnote := NewStyle(root.Context(), page, root, declare(""), "@footnote", "")
	margin := NewStyle(root.Context(), page, root, declare(""), "@top-left", "")
	if got := page.VerticalFlow(); got != HorizontalTB {
		t.Errorf("page: VerticalFlow = %v", got)
	}
	if got := margin.VerticalFlow(); got != HorizontalTB {
		t.Errorf("margin box: VerticalFlow = %v", got)
	}
	if got := footnote.VerticalFlow(); got != VerticalRL {
		t.Errorf("footnote area: VerticalFlow = %v", got)
	}
	root.Context().SetLayoutFrame(VerticalRL)
	defer root.Context().SetLayoutFrame(HorizontalTB)
	if got := page.MarginTop(); got != props.Px(3) {
		t.Errorf("page margin-top in the frame = %v, want 3px", got)
	}
}

// In vertical writing modes, top and bottom are inline sides and left and
// right block sides (CSS Logical Properties 1 §4).
func TestLogicalPropertiesInVerticalWritingModes(t *testing.T) {
	css := "margin-block-start: 1px; margin-block-end: 2px; margin-inline-start: 3px; margin-inline-end: 4px;" +
		"inline-size: 5px; block-size: 6px; min-inline-size: 7px; max-block-size: 8px;" +
		"border-start-end-radius: 9px; padding-inline-start: 10px; border-block-start-width: 11px; border-block-start-style: solid"
	tests := []struct {
		mode, direction                     string
		top, right, bottom, left            props.Length
		width, height, minHeight, maxWidth  props.Length
		paddingTop, paddingBottom, radiusTR props.Length
		borderRight, borderLeft             props.Pixels
	}{
		{"vertical-rl", "ltr", props.Px(3), props.Px(1), props.Px(4), props.Px(2), props.Px(6), props.Px(5), props.Px(7), props.Px(8), props.Px(10), props.Px(0), props.Px(0), 11, 0},
		{"vertical-lr", "ltr", props.Px(3), props.Px(2), props.Px(4), props.Px(1), props.Px(6), props.Px(5), props.Px(7), props.Px(8), props.Px(10), props.Px(0), props.Px(0), 0, 11},
		{"vertical-rl", "rtl", props.Px(4), props.Px(1), props.Px(3), props.Px(2), props.Px(6), props.Px(5), props.Px(7), props.Px(8), props.Px(0), props.Px(10), props.Px(9), 11, 0},
	}
	for _, test := range tests {
		name := test.mode + " " + test.direction
		s := family(t, "writing-mode: "+test.mode+"; direction: "+test.direction, css)[1]
		for _, c := range []struct {
			name      string
			got, want props.Length
		}{
			{"margin-top", s.MarginTop(), test.top},
			{"margin-right", s.MarginRight(), test.right},
			{"margin-bottom", s.MarginBottom(), test.bottom},
			{"margin-left", s.MarginLeft(), test.left},
			{"width", s.Width(), test.width},
			{"height", s.Height(), test.height},
			{"min-height", s.MinHeight(), test.minHeight},
			{"max-width", s.MaxWidth(), test.maxWidth},
			{"padding-top", s.PaddingTop(), test.paddingTop},
			{"padding-bottom", s.PaddingBottom(), test.paddingBottom},
			{"border-top-right-radius", s.BorderTopRightRadius().X, test.radiusTR},
		} {
			if c.got != c.want {
				t.Errorf("%s: %s = %v, want %v", name, c.name, c.got, c.want)
			}
		}
		if got := s.BorderRightWidth(); got != test.borderRight {
			t.Errorf("%s: border-right-width = %v, want %v", name, got, test.borderRight)
		}
		if got := s.BorderLeftWidth(); got != test.borderLeft {
			t.Errorf("%s: border-left-width = %v, want %v", name, got, test.borderLeft)
		}
	}
}

// The logical offsets map to the physical ones like the margins: top and
// bottom are inline sides, left and right block sides (CSS Logical
// Properties 1 §4.3).
func TestLogicalInsetsInVerticalWritingModes(t *testing.T) {
	for _, test := range []struct {
		mode, direction          string
		top, right, bottom, left props.Length
	}{
		{"vertical-rl", "ltr", props.Px(3), props.Px(1), props.Px(4), props.Px(2)},
		{"vertical-lr", "ltr", props.Px(3), props.Px(2), props.Px(4), props.Px(1)},
		{"vertical-rl", "rtl", props.Px(4), props.Px(1), props.Px(3), props.Px(2)},
		{"vertical-lr", "rtl", props.Px(4), props.Px(2), props.Px(3), props.Px(1)},
	} {
		name := test.mode + " " + test.direction
		s := family(t, "writing-mode: "+test.mode+"; direction: "+test.direction,
			"inset-inline-start: 3px; inset-block-start: 1px; inset-inline-end: 4px; inset-block-end: 2px")[1]
		for _, c := range []struct {
			name      string
			got, want props.Length
		}{
			{"top", s.Top(), test.top},
			{"right", s.Right(), test.right},
			{"bottom", s.Bottom(), test.bottom},
			{"left", s.Left(), test.left},
		} {
			if c.got != c.want {
				t.Errorf("%s: %s = %v, want %v", name, c.name, c.got, c.want)
			}
		}
	}
}

// A logical corner names the physical corner on the block and inline sides
// it starts or ends on, with the block side first (CSS Logical Properties 1
// §4.6).
func TestLogicalCornersInVerticalWritingModes(t *testing.T) {
	for _, test := range []struct {
		mode, direction                            string
		topRight, topLeft, bottomRight, bottomLeft props.Length
	}{
		{"vertical-rl", "ltr", props.Px(1), props.Px(3), props.Px(2), props.Px(4)},
		{"vertical-rl", "rtl", props.Px(2), props.Px(4), props.Px(1), props.Px(3)},
		{"vertical-lr", "ltr", props.Px(3), props.Px(1), props.Px(4), props.Px(2)},
		{"vertical-lr", "rtl", props.Px(4), props.Px(2), props.Px(3), props.Px(1)},
	} {
		name := test.mode + " " + test.direction
		s := family(t, "writing-mode: "+test.mode+"; direction: "+test.direction,
			"border-start-start-radius: 1px; border-start-end-radius: 2px;"+
				"border-end-start-radius: 3px; border-end-end-radius: 4px")[1]
		for _, c := range []struct {
			name      string
			got, want props.Length
		}{
			{"border-top-right-radius", s.BorderTopRightRadius().X, test.topRight},
			{"border-top-left-radius", s.BorderTopLeftRadius().X, test.topLeft},
			{"border-bottom-right-radius", s.BorderBottomRightRadius().X, test.bottomRight},
			{"border-bottom-left-radius", s.BorderBottomLeftRadius().X, test.bottomLeft},
		} {
			if c.got != c.want {
				t.Errorf("%s: %s = %v, want %v", name, c.name, c.got, c.want)
			}
		}
	}
}

// While the frame of a vertical document is in use, the getters of the
// physical properties give the side of the page under the side of the
// frame.
func TestLayoutFrameTurnsPhysicalGetters(t *testing.T) {
	css := "margin: 1px 2px 3px 4px; padding: 5px 6px 7px 8px; width: 9px; height: 10px; min-width: 11px;" +
		"max-height: 12px; top: 13px; left: 14px; overflow-x: hidden;" +
		"border-style: solid; border-width: 1px 2px 3px 4px; border-right-color: red"
	for _, test := range []struct {
		mode                                 WritingMode
		marginTop, marginLeft, paddingBottom props.Length
		width, height, minHeight, maxWidth   props.Length
		top, left                            props.Length
		borderTop, borderRight, borderBottom props.Pixels
		overflowX, overflowY                 props.Keyword
		topColorRed                          bool
	}{
		{mode: VerticalRL, marginTop: props.Px(2), marginLeft: props.Px(1), paddingBottom: props.Px(8),
			width: props.Px(10), height: props.Px(9), minHeight: props.Px(11), maxWidth: props.Px(12),
			top: props.LengthKeyword("auto"), left: props.Px(13), borderTop: 2, borderRight: 3, borderBottom: 4,
			overflowX: "auto", overflowY: "hidden", topColorRed: true},
		{mode: VerticalLR, marginTop: props.Px(4), marginLeft: props.Px(1), paddingBottom: props.Px(6),
			width: props.Px(10), height: props.Px(9), minHeight: props.Px(11), maxWidth: props.Px(12),
			top: props.Px(14), left: props.Px(13), borderTop: 4, borderRight: 3, borderBottom: 2,
			overflowX: "auto", overflowY: "hidden"},
	} {
		writingMode := "vertical-rl"
		if test.mode == VerticalLR {
			writingMode = "vertical-lr"
		}
		s := family(t, "writing-mode: "+writingMode, css)
		ctx := s[0].Context()
		ctx.SetLayoutFrame(test.mode)
		style := s[1]
		checks := []struct {
			name      string
			got, want any
		}{
			{"margin-top", style.MarginTop(), test.marginTop},
			{"margin-left", style.MarginLeft(), test.marginLeft},
			{"padding-bottom", style.PaddingBottom(), test.paddingBottom},
			{"width", style.Width(), test.width},
			{"height", style.Height(), test.height},
			{"min-height", style.MinHeight(), test.minHeight},
			{"max-width", style.MaxWidth(), test.maxWidth},
			{"top", style.Top(), test.top},
			{"left", style.Left(), test.left},
			{"border-top-width", style.BorderTopWidth(), test.borderTop},
			{"border-right-width", style.BorderRightWidth(), test.borderRight},
			{"border-bottom-width", style.BorderBottomWidth(), test.borderBottom},
			{"overflow-x", style.OverflowX(), test.overflowX},
			{"overflow-y", style.OverflowY(), test.overflowY},
			{"frame value of width", style.FrameValue(props.PropWidth), test.width},
			{"InFrame", style.InFrame(), true},
		}
		for _, c := range checks {
			if c.got != c.want {
				t.Errorf("%v: %s = %v, want %v", writingMode, c.name, c.got, c.want)
			}
		}
		if red := !style.BorderTopColor().IsCurrentColor(); red != test.topColorRed {
			t.Errorf("%v: border-top-color red = %v", writingMode, red)
		}
		// Get, which computes values, stays physical.
		if got := style.Get(props.PropMarginTop); got != props.Px(1) {
			t.Errorf("%v: Get(margin-top) = %v, want 1px", writingMode, got)
		}

		ctx.SetLayoutFrame(HorizontalTB)
		if got := style.MarginTop(); got != props.Px(1) {
			t.Errorf("%v: margin-top out of the frame = %v, want 1px", writingMode, got)
		}
		if style.InFrame() {
			t.Errorf("%v: InFrame out of the frame", writingMode)
		}
	}
}

func TestLayoutFrameLeavesHorizontalStylesAlone(t *testing.T) {
	s := family(t, "writing-mode: vertical-rl", "display: table; margin-top: 1px")
	ctx := s[0].Context()
	ctx.SetLayoutFrame(VerticalRL)
	defer ctx.SetLayoutFrame(HorizontalTB)
	if got := s[1].MarginTop(); got != props.Px(1) {
		t.Errorf("margin-top of a table = %v, want 1px", got)
	}
	if s[1].InFrame() {
		t.Error("a table is in the frame")
	}
}

func TestLineBreakStyleOfVerticalText(t *testing.T) {
	s := family(t, "writing-mode: vertical-lr; text-orientation: upright", "", "display: flex")
	if got := s[1].LineBreakStyle(); got.WritingMode != "vertical-lr" || got.TextOrientation != "upright" {
		t.Errorf("vertical text: writing mode %q, orientation %q", got.WritingMode, got.TextOrientation)
	}
	if got := s[2].LineBreakStyle(); got.WritingMode != "" || got.TextOrientation != "" {
		t.Errorf("flex container: writing mode %q, orientation %q", got.WritingMode, got.TextOrientation)
	}
	// Vertical lines have a central baseline.
	if lineHeight, baseline := s[1].Strut(); baseline != lineHeight/2 {
		t.Errorf("strut baseline = %v, want half of %v", baseline, lineHeight)
	}
}
