package main

import (
	"fmt"
	"strings"
)

const (
	textWidth  = 78 // the width that usage and help lines are wrapped at
	helpColumn = 24 // the column where the description of an option starts
)

// usageSpelling returns how an option appears in the usage, such as "-s STYLESHEET".
func (o *option) usageSpelling() string {
	name := "--" + o.long
	if o.short != "" {
		name = "-" + o.short
	}
	if o.kind.takesValue() {
		return name + " " + o.metavar
	}
	return name
}

// usageText returns the usage lines, wrapped like the help.
func usageText() string {
	var words []string
	var logging []string
	for _, o := range options {
		switch {
		case o.exclusive:
			logging = append(logging, o.usageSpelling())
		default:
			words = append(words, "["+o.usageSpelling()+"]")
		}
	}
	words = append(words, "["+strings.Join(logging, " | ")+"]")
	for _, p := range positionals {
		words = append(words, p.name)
	}

	const prefix = "usage: pdfgen "
	indent := strings.Repeat(" ", len(prefix))
	var b strings.Builder
	line := prefix
	for i, w := range words {
		switch {
		case i == 0:
		case len(line)+1+len(w) > textWidth:
			b.WriteString(strings.TrimRight(line, " "))
			b.WriteByte('\n')
			line = indent
		default:
			line += " "
		}
		line += w
	}
	b.WriteString(line)
	b.WriteByte('\n')
	return b.String()
}

// helpText returns the full help: the usage, then every option by group.
func helpText() string {
	var b strings.Builder
	b.WriteString(usageText())
	b.WriteString("\nRender an HTML document to PDF.\n\npositional arguments:\n")
	for _, p := range positionals {
		writeEntry(&b, p.name, p.help)
	}
	for _, g := range groupOrder {
		title := g
		if g == groupGeneral {
			title = "options"
		}
		fmt.Fprintf(&b, "\n%s:\n", title)
		for _, o := range options {
			if o.group != g {
				continue
			}
			var forms []string
			if o.short != "" {
				forms = append(forms, "-"+o.short)
			}
			forms = append(forms, "--"+o.long)
			if o.kind.takesValue() {
				forms[len(forms)-1] += " " + o.metavar
			}
			help := o.help
			if o.kind == kindChoice {
				help += ": " + strings.Join(o.choices, ", ")
			}
			if o.repeat {
				help += "; can be repeated"
			}
			writeEntry(&b, strings.Join(forms, ", "), help)
		}
	}
	return b.String()
}

// writeEntry writes a left column and its wrapped description. A left column
// too long for the margin has the description on the next line.
func writeEntry(b *strings.Builder, left, help string) {
	lines := wrap(help, textWidth-helpColumn)
	head := "  " + left
	if len(head)+2 > helpColumn {
		b.WriteString(head)
		b.WriteByte('\n')
		head = ""
	}
	for _, l := range lines {
		fmt.Fprintf(b, "%-*s%s\n", helpColumn, head, l)
		head = ""
	}
}

// wrap breaks text into lines of at most width characters, where it can.
func wrap(text string, width int) []string {
	var lines []string
	line := ""
	for _, w := range strings.Fields(text) {
		if line != "" && len(line)+1+len(w) > width {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += w
	}
	return append(lines, line)
}
