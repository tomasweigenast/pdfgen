package linebreak

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/harfbuzz"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/text/shape"
)

func TestResolveShaperExplicit(t *testing.T) {
	t.Setenv(shaperEnv, "")
	got, err := ResolveShaper(ShaperGoText)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.(shape.GoText); !ok {
		t.Errorf("gotext = %T, want shape.GoText", got)
	}
	got, err = ResolveShaper(ShaperHarfBuzz)
	if harfbuzz.Available() {
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := got.(shape.HarfBuzz); !ok {
			t.Errorf("harfbuzz = %T, want shape.HarfBuzz", got)
		}
	} else if err == nil {
		t.Error("harfbuzz without cgo: want an error")
	}
}

func TestResolveShaperAuto(t *testing.T) {
	t.Setenv(shaperEnv, "")
	got, err := ResolveShaper(ShaperAuto)
	if err != nil {
		t.Fatal(err)
	}
	_, isHB := got.(shape.HarfBuzz)
	if isHB != harfbuzz.Available() {
		t.Errorf("auto = %T with harfbuzz.Available() = %v", got, harfbuzz.Available())
	}
}

func TestResolveShaperEnvSwitch(t *testing.T) {
	t.Setenv(shaperEnv, "gotext")
	got, _ := ResolveShaper(ShaperAuto)
	if _, ok := got.(shape.GoText); !ok {
		t.Errorf("auto with %s=gotext = %T", shaperEnv, got)
	}
	// An explicit choice wins over the switch.
	if harfbuzz.Available() {
		got, _ := ResolveShaper(ShaperHarfBuzz)
		if _, ok := got.(shape.HarfBuzz); !ok {
			t.Errorf("harfbuzz with %s=gotext = %T", shaperEnv, got)
		}
	}
	// A switch value that makes no sense, or asks for HarfBuzz without cgo,
	// leaves the automatic choice.
	t.Setenv(shaperEnv, "nonsense")
	if _, err := ResolveShaper(ShaperAuto); err != nil {
		t.Errorf("auto with a bad switch: %v", err)
	}
}

func TestResolveShaperUnknown(t *testing.T) {
	for _, name := range []string{"HarfBuzz", "hb", " gotext", "auto"} {
		if _, err := ResolveShaper(name); err == nil {
			t.Errorf("ResolveShaper(%q): want an error", name)
		}
	}
}

func TestNewContextShaperUsesChoice(t *testing.T) {
	ctx := NewContextShaper(fonts.NewFontConfiguration(), shape.GoText{})
	if ctx.Shaper == nil {
		t.Fatal("no shaper")
	}
}
