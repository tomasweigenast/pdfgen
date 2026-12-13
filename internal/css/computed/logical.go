package computed

import (
	"strings"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

// logicalName returns the logical property that sets the physical property
// id, or "" when there is none (CSS Logical Properties 1 §4). The inline
// direction comes from direction, and the block flow direction from the
// writing mode: top to bottom in horizontal-tb, right to left in
// vertical-rl and left to right in vertical-lr, where the inline axis is
// vertical.
func logicalName(id props.PropID, direction string, mode WritingMode) string {
	if mode.Vertical() {
		return verticalLogicalName(id, direction, mode)
	}
	name := id.Name()

	prefix, rest := "", name
	for _, p := range []string{"max-", "min-"} {
		if strings.HasPrefix(name, p) {
			prefix, rest = p, name[len(p):]
		}
	}
	switch rest {
	case "width":
		return prefix + "inline-size"
	case "height":
		return prefix + "block-size"
	}
	if prefix != "" {
		return ""
	}

	switch name {
	case "border-top-left-radius":
		return "border-start-" + inlineSide("left", direction) + "-radius"
	case "border-top-right-radius":
		return "border-start-" + inlineSide("right", direction) + "-radius"
	case "border-bottom-left-radius":
		return "border-end-" + inlineSide("left", direction) + "-radius"
	case "border-bottom-right-radius":
		return "border-end-" + inlineSide("right", direction) + "-radius"
	}

	prefix, side, suffix := "inset", name, ""
	for _, p := range []string{"padding", "margin", "border"} {
		if strings.HasPrefix(name, p+"-") {
			prefix, side = p, name[len(p)+1:]
		}
	}
	if prefix == "border" {
		var ok bool
		side, suffix, ok = strings.Cut(side, "-")
		if !ok || (suffix != "width" && suffix != "style" && suffix != "color") {
			return ""
		}
		suffix = "-" + suffix
	}
	switch side {
	case "top":
		return prefix + "-block-start" + suffix
	case "bottom":
		return prefix + "-block-end" + suffix
	case "left", "right":
		return prefix + "-inline-" + inlineSide(side, direction) + suffix
	}
	return ""
}

// inlineSide returns whether the physical side is the start or the end of
// the inline direction.
func inlineSide(side, direction string) string {
	if (side == "left") == (direction != "rtl") {
		return "start"
	}
	return "end"
}

// verticalLogicalName is logicalName in a vertical writing mode, where top
// and bottom are inline sides, left and right block sides.
func verticalLogicalName(id props.PropID, direction string, mode WritingMode) string {
	name := id.Name()

	prefix, rest := "", name
	for _, p := range []string{"max-", "min-"} {
		if strings.HasPrefix(name, p) {
			prefix, rest = p, name[len(p):]
		}
	}
	switch rest {
	case "width":
		return prefix + "block-size"
	case "height":
		return prefix + "inline-size"
	}
	if prefix != "" {
		return ""
	}

	// The inline start is the top, unless the direction is rtl.
	inline := func(side string) string {
		if (side == "top") == (direction != "rtl") {
			return "start"
		}
		return "end"
	}
	block := func(side string) string {
		if (side == "right") == (mode == VerticalRL) {
			return "start"
		}
		return "end"
	}
	if v, rest, ok := strings.Cut(strings.TrimPrefix(name, "border-"), "-"); ok && strings.HasPrefix(name, "border-") {
		if h, ok := strings.CutSuffix(rest, "-radius"); ok && (v == "top" || v == "bottom") && (h == "left" || h == "right") {
			return "border-" + block(h) + "-" + inline(v) + "-radius"
		}
	}

	prefix, side, suffix := "inset", name, ""
	for _, p := range []string{"padding", "margin", "border"} {
		if strings.HasPrefix(name, p+"-") {
			prefix, side = p, name[len(p)+1:]
		}
	}
	if prefix == "border" {
		var ok bool
		side, suffix, ok = strings.Cut(side, "-")
		if !ok || (suffix != "width" && suffix != "style" && suffix != "color") {
			return ""
		}
		suffix = "-" + suffix
	}
	switch side {
	case "top", "bottom":
		return prefix + "-inline-" + inline(side) + suffix
	case "left", "right":
		return prefix + "-block-" + block(side) + suffix
	}
	return ""
}
