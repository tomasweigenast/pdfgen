package pdfgen

import (
	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/css/counters"
)

// CounterStyle holds the counter styles defined by @counter-style rules.
// The styles defined while rendering a document that shares it remain
// defined for the next renderings that share it; the predefined styles,
// such as decimal, are defined again at the start of each rendering. A
// zero Options gives each rendering its own.
//
// A CounterStyle is not synchronized: it must not be used by several
// renderings at the same time. Give each concurrent rendering its own, or
// none.
type CounterStyle struct {
	styles counters.Registry
}

// NewCounterStyle returns a CounterStyle without counter styles.
func NewCounterStyle() *CounterStyle { return &CounterStyle{styles: counters.Registry{}} }

// registry returns the counter styles to use for a rendering, with the
// predefined styles defined again.
func (c *CounterStyle) registry() counters.Registry {
	styles := counters.Registry{}
	if c != nil {
		if c.styles == nil {
			c.styles = counters.Registry{}
		}
		styles = c.styles
	}
	for name, style := range cascade.UACounterStyle() {
		styles[name] = style
	}
	return styles
}
