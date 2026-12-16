// Command merge renders several HTML documents, each with its own page size,
// and combines their pages into one file, book.pdf.
package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"github.com/tomasweigenast/pdfgen"
)

// parts are three documents, each with its own page size, as they could
// come from separate templates.
var parts = []string{cover, figures(), notes}

const cover = `<style>
	@page { size: A4; margin: 0 }
	body { margin: 0; font-family: sans-serif }
	.cover { height: 297mm; padding: 90mm 25mm 0; box-sizing: border-box;
	         background: linear-gradient(160deg, #1f4e79, #2e75b6); color: white }
	h1 { font-size: 34pt; margin: 0 }
	p { font-size: 14pt; opacity: .85 }
</style>
<div class="cover">
	<h1>Annual report 2026</h1>
	<p>ACME Supplies · Sales by region and quarter</p>
</div>`

const notes = `<style>
	@page { size: A4; margin: 25mm 20mm }
	body { font-family: serif; font-size: 11pt; line-height: 1.5 }
	h2 { font-family: sans-serif; color: #1f4e79 }
</style>
<h2>Notes</h2>
<p>The figures on the previous pages are in thousands of euros and exclude
taxes. The cover, the landscape tables and these notes are three separate
HTML documents, rendered one by one and combined into a single PDF file
with <code>Document.Copy</code>, so each keeps its own page size and margins.</p>
<p>Regions with an increase above ten percent over the previous year are
shown in bold. The totals include the online store, which is not listed as a
region of its own.</p>`

// figures returns a landscape document with a wide table that spans two
// pages, repeating its header on the second one.
func figures() string {
	var b strings.Builder
	b.WriteString(`<style>
	@page { size: A4 landscape; margin: 15mm }
	body { font-family: sans-serif; font-size: 9pt }
	h2 { color: #1f4e79 }
	table { width: 100%; border-collapse: collapse }
	thead { display: table-header-group }
	th { background: #1f4e79; color: white }
	th, td { padding: 1.5mm 2.5mm; text-align: right }
	th:first-child, td:first-child { text-align: left }
	tbody tr:nth-child(even) { background: #eef3f8 }
	.up { font-weight: bold }
</style>
<h2>Sales by region</h2>
<table>
<thead><tr><th>Region</th><th>Q1 2025</th><th>Q2 2025</th><th>Q3 2025</th><th>Q4 2025</th>
<th>Q1 2026</th><th>Q2 2026</th><th>Q3 2026</th><th>Q4 2026</th><th>Change</th></tr></thead>
<tbody>`)
	for i := range 40 {
		class := ""
		change := float64(i%23) - 6
		if change > 10 {
			class = ` class="up"`
		}
		fmt.Fprintf(&b, "<tr%s><td>Region %02d</td>", class, i+1)
		for q := range 8 {
			fmt.Fprintf(&b, "<td>%d</td>", 120+(i*37+q*53)%480)
		}
		fmt.Fprintf(&b, "<td>%+.0f%%</td></tr>\n", change)
	}
	b.WriteString("</tbody></table>")
	return b.String()
}

func main() {
	f, err := os.Create("book.pdf")
	if err != nil {
		log.Fatal(err)
	}
	if err := run(f); err != nil {
		f.Close()
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
	fmt.Println("wrote book.pdf")
}

func run(w io.Writer) error {
	book, err := merge(parts)
	if err != nil {
		return err
	}
	return book.WritePDF(w, pdfgen.Options{})
}

// merge lays out every source and returns one document with all the pages.
func merge(sources []string) (*pdfgen.Document, error) {
	var docs []*pdfgen.Document
	var pages []*pdfgen.Page
	for _, source := range sources {
		html, err := pdfgen.HTMLFromString(source)
		if err != nil {
			return nil, err
		}
		doc, err := html.Render(pdfgen.Options{})
		if err != nil {
			return nil, err
		}
		docs = append(docs, doc)
		pages = append(pages, doc.Pages...)
	}
	// The result keeps the metadata of the first document.
	return docs[0].Copy(pages), nil
}
