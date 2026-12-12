package fonts

import (
	"math"

	"github.com/tomasweigenast/pdfgen/internal/gotext/font"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype"
	"github.com/tomasweigenast/pdfgen/internal/gotext/font/opentype/tables"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

var (
	italTag = opentype.MustNewTag("ital")
	slntTag = opentype.MustNewTag("slnt")
)

// VariationsFor returns the variation coordinates for a variable face: wght
// from the font weight, opsz from the font size in px (truncated to the
// 1/1024 px grid), ital or slnt from the font style, then the
// font-variation-settings, the last value of an axis winning. The result is
// empty for a static font.
func (f *Face) VariationsFor(weight int, style string, size float64, settings props.FontSettings) []font.Variation {
	if !f.IsVariable() {
		return nil
	}
	if weight == 0 {
		weight = 400
	}
	italic, slanted := f.styleAxes(style)
	values := map[font.Tag]float32{}
	var order []font.Tag
	set := func(tag font.Tag, v float32) {
		if _, ok := values[tag]; !ok {
			order = append(order, tag)
		}
		values[tag] = v
	}
	for _, a := range f.axes {
		switch a.Tag.String() {
		case "wght":
			set(a.Tag, float32(weight))
		case "opsz":
			set(a.Tag, float32(FromUnits(ToUnits(size))))
		case "ital":
			if italic {
				set(a.Tag, 1)
			}
		case "slnt":
			if slanted {
				set(a.Tag, slantedEnd(a))
			}
		}
	}
	if !settings.Normal {
		for _, item := range settings.Items {
			if len(item.Tag) != 4 {
				continue
			}
			set(opentype.MustNewTag(item.Tag), float32(item.Value))
		}
	}
	out := make([]font.Variation, len(order))
	for i, tag := range order {
		out[i] = font.Variation{Tag: tag, Value: values[tag]}
	}
	return out
}

// styleAxes reports whether the style sets the ital axis and whether it
// sets the slnt axis. Italic is ital=1 and oblique a slnt angle (CSS Fonts
// 4, the font-style property; OpenType registered axis tags); a font that
// has only one of the two axes uses it for both styles.
func (f *Face) styleAxes(style string) (italic, slanted bool) {
	if style != "italic" && style != "oblique" {
		return false, false
	}
	var hasItal, hasSlnt bool
	for _, a := range f.axes {
		hasItal = hasItal || a.Tag == italTag
		hasSlnt = hasSlnt || a.Tag == slntTag
	}
	if style == "italic" {
		return hasItal, !hasItal && hasSlnt
	}
	return !hasSlnt && hasItal, hasSlnt
}

// slantedEnd is the slnt value of a slanted style: the end of the axis
// range away from upright. slnt is counter-clockwise, so a font that slants
// to the right has a negative minimum and a zero maximum.
func slantedEnd(a Axis) float32 {
	if a.Max == 0 {
		return a.Min
	}
	return a.Max
}

// readAvar returns the segment maps of the avar table, one per axis, or nil
// when the font has none or it cannot be read.
func readAvar(ld *opentype.Loader) []tables.SegmentMaps {
	table, err := ld.RawTable(opentype.MustNewTag("avar"))
	if err != nil {
		return nil
	}
	avar, _, err := tables.ParseAvar(table)
	if err != nil {
		return nil
	}
	return avar.AxisSegmentMaps
}

// normalizedCoords converts design coordinates to normalized ones the way
// HarfBuzz does: each axis is normalized to [-1, 1] (OpenType fvar), rounded
// to 16.16 fixed point, mapped through avar in that precision, then rounded
// to 2.14. Rounding to 2.14 in one step can give one unit less or more,
// which moves the glyph advances.
func normalizedCoords(axes []Axis, avar []tables.SegmentMaps, vars []font.Variation) []tables.Coord {
	coords := make([]int32, len(axes))
	for i, a := range axes {
		v := a.Default
		for _, variation := range vars {
			if variation.Tag == a.Tag {
				v = variation.Value
			}
		}
		coords[i] = int32(math.Round(float64(normalizeAxisValue(a, v) * 65536)))
	}
	for i := range min(len(coords), len(avar)) {
		mapped := mapSegments(avar[i].AxisValueMaps, float32(coords[i])/65536)
		coords[i] = int32(math.Round(float64(mapped * 65536)))
	}
	out := make([]tables.Coord, len(coords))
	for i, c := range coords {
		out[i] = tables.Coord((c + 2) >> 2)
	}
	return out
}

// normalizeAxisValue maps a design value to [-1, 1], with the default at
// 0, in float32 as HarfBuzz does.
func normalizeAxisValue(a Axis, v float32) float32 {
	lo, def, hi := min(a.Min, a.Default), a.Default, max(a.Max, a.Default)
	v = min(max(v, lo), hi)
	switch {
	case v == def:
		return 0
	case v < def:
		return (v - def) / (def - lo)
	default:
		return (v - def) / (hi - def)
	}
}

// mapSegments applies an avar segment map to a normalized value, with the
// recovery rules HarfBuzz applies to maps that are not well formed.
func mapSegments(m []tables.AxisValueMap, value float32) float32 {
	from := func(i int) float32 { return float32(m[i].FromCoordinate) / 16384 }
	to := func(i int) float32 { return float32(m[i].ToCoordinate) / 16384 }
	switch len(m) {
	case 0:
		return value
	case 1:
		return value - from(0) + to(0)
	}
	start, end := 0, len(m)
	if from(start) == -1 && to(start) == -1 && from(start+1) == -1 {
		start++
	}
	if from(end-1) == 1 && to(end-1) == 1 && from(end-2) == 1 {
		end--
	}

	i := start
	for i < end && value != from(i) {
		i++
	}
	if i < end {
		j := i
		for j+1 < end && value == from(j+1) {
			j++
		}
		switch {
		case i == j:
			return to(i)
		case i+2 == j:
			return to(i + 1)
		case value < 0:
			return to(j)
		case value > 0:
			return to(i)
		case float32(math.Abs(float64(to(i)))) < float32(math.Abs(float64(to(j)))):
			return to(i)
		default:
			return to(j)
		}
	}

	i = start
	for i < end && !(value < from(i)) {
		i++
	}
	if i == start {
		return value - from(start) + to(start)
	}
	if i == end {
		return value - from(end-1) + to(end-1)
	}
	return to(i-1) + (to(i)-to(i-1))*(value-from(i-1))/(from(i)-from(i-1))
}
