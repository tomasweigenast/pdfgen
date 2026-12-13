package validation

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
)

func TestTextShadowParsesColorAndLengthsInAnyOrder(t *testing.T) {
	named := func(name string) props.Color {
		c, _ := syntax.ParseColorString(name)
		return props.Color{Color: c}
	}
	shadow := func(x, y, blur props.Length, color props.Color) props.TextShadow {
		return props.TextShadow{X: x, Y: y, Blur: blur, Color: color}
	}
	z := px(0)
	tests := []struct {
		rule string
		want props.TextShadows
	}{
		{"none", props.TextShadows{}},
		{"NONE", props.TextShadows{}},
		{"1px 2px", props.TextShadows{shadow(px(1), px(2), z, currentColor)}},
		{"0 0", props.TextShadows{shadow(num(0), num(0), z, currentColor)}},
		{"1px 2px 0", props.TextShadows{shadow(px(1), px(2), num(0), currentColor)}},
		{"1PX 2PX", props.TextShadows{shadow(px(1), px(2), px(0), currentColor)}},
		{"-1px -2em 3px", props.TextShadows{shadow(px(-1), dim(-2, "em"), px(3), currentColor)}},
		{"red 1px 2px", props.TextShadows{shadow(px(1), px(2), z, named("red"))}},
		{"1px 2px red", props.TextShadows{shadow(px(1), px(2), z, named("red"))}},
		{"1px 2px #010203", props.TextShadows{shadow(px(1), px(2), z, named("#010203"))}},
		{"1px 2px 3px rgba(0, 0, 255, 0.5)", props.TextShadows{shadow(px(1), px(2), px(3), named("rgba(0, 0, 255, 0.5)"))}},
		{"1px 2px red, blue 3px 4px 5px", props.TextShadows{
			shadow(px(1), px(2), z, named("red")), shadow(px(3), px(4), px(5), named("blue"))}},
		{"currentcolor 1px 1px", props.TextShadows{shadow(px(1), px(1), z, currentColor)}},
		{"calc(1px + 1px) calc(2px * 2) red", props.TextShadows{shadow(px(2), px(4), z, named("red"))}},
	}
	for _, tt := range tests {
		assertValue(t, "text-shadow: "+tt.rule, tt.want)
	}
}

func TestTextShadowInvalidDeclarationsAreIgnored(t *testing.T) {
	for _, rule := range []string{
		"1px", "red", "1px 2px 3px 4px", "1px red 2px", "red 1px 2px blue", "1px 2px -3px",
		"1px 2px inset", "inset 1px 2px", "1px 2px,", ",1px 2px", "1px 2px,,3px 4px",
		"1px 2px, none", "none, none", "1px 2%", "auto 1px", "1px 2px 3",
		"1px 2px calc(50% + 1px)", "1px 2px calc(-1px)",
		"1px 2px calc(1px * 1px)", "1px 2px calc(1s)", "1px 2px 1px red blue",
		"1px 2px / 3px", "1px 2px red, blue",
	} {
		assertInvalid(t, "text-shadow: "+rule)
	}
}
