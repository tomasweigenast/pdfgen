package computed

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

func TestIntrinsicSizesAreKeptAndTheirArgumentIsComputed(t *testing.T) {
	s := family(t, "font-size: 10px; width: fit-content(3em); min-width: max-content; max-width: min-content; height: fit-content; max-height: fit-content(50%)")[0]
	fit := props.Length{Keyword: "fit-content()", Dimension: props.Dimension{Value: 30, Unit: "px"}}
	if got := s.Width(); got != fit {
		t.Errorf("width = %+v, want %+v", got, fit)
	}
	if got := s.MinWidth(); got.Keyword != "max-content" {
		t.Errorf("min-width = %+v", got)
	}
	if got := s.MaxWidth(); got.Keyword != "min-content" {
		t.Errorf("max-width = %+v", got)
	}
	if got := s.Height(); got.Keyword != "fit-content" || !got.IsAutoSize() {
		t.Errorf("height = %+v", got)
	}
	if got := s.MaxHeight(); got.Keyword != "fit-content()" || got.FitContentArgument().Dimension.Unit != "%" {
		t.Errorf("max-height = %+v", got)
	}
}

func TestIntrinsicSizesOnLogicalProperties(t *testing.T) {
	s := family(t, "font-size: 10px; inline-size: fit-content(2em); block-size: min-content; min-inline-size: max-content; max-block-size: fit-content(50%)")[0]
	if got := s.InlineSize(); got.Keyword != "fit-content()" || got.Dimension != (props.Dimension{Value: 20, Unit: "px"}) {
		t.Errorf("inline-size = %+v", got)
	}
	if got := s.BlockSize(); got.Keyword != "min-content" {
		t.Errorf("block-size = %+v", got)
	}
	if got := s.MinInlineSize(); got.Keyword != "max-content" {
		t.Errorf("min-inline-size = %+v", got)
	}
	if got := s.MaxBlockSize(); got.Keyword != "fit-content()" || got.FitContentArgument().Dimension.Unit != "%" {
		t.Errorf("max-block-size = %+v", got)
	}
}

func TestIntrinsicSizeFitContentMathArgumentIsKept(t *testing.T) {
	s := family(t, "width: fit-content(calc(1em + 50%)); min-width: fit-content(calc(2px + 1em))")[0]
	if got := s.Width(); got.Keyword != "fit-content()" || got.Calc == nil {
		t.Errorf("width = %+v, want the keyword and a math argument", got)
	}
	// Without percentages the function is resolved to pixels.
	if got := s.MinWidth(); got.Keyword != "fit-content()" || got.Calc != nil || got.Dimension != (props.Dimension{Value: 18, Unit: "px"}) {
		t.Errorf("min-width = %+v, want the keyword and 18px", got)
	}
}
