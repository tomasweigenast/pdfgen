// Command invoice fills an html/template with data and renders it to
// invoice.pdf: page margins, a running header, "Page N of M" in the footer
// and a table whose header repeats on every page it spans.
package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"log"
	"os"

	"github.com/tomasweigenast/pdfgen"
)

//go:embed invoice.html.tmpl
var invoiceHTML string

var invoiceTemplate = template.Must(template.New("invoice").Parse(invoiceHTML))

type Line struct {
	Item   string
	Qty    int
	Price  float64
	Amount float64
}

type Invoice struct {
	Number, Customer, Date string
	Lines                  []Line
	Total                  float64
}

func main() {
	f, err := os.Create("invoice.pdf")
	if err != nil {
		log.Fatal(err)
	}
	if err := run(f, sampleInvoice()); err != nil {
		f.Close()
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
	fmt.Println("wrote invoice.pdf")
}

// run renders the invoice and writes the PDF file to w.
func run(w io.Writer, inv Invoice) error {
	doc, err := render(inv)
	if err != nil {
		return err
	}
	return doc.WritePDF(w, pdfgen.Options{})
}

// render fills the template and lays out its pages.
func render(inv Invoice) (*pdfgen.Document, error) {
	var page bytes.Buffer
	if err := invoiceTemplate.Execute(&page, inv); err != nil {
		return nil, err
	}
	html, err := pdfgen.HTMLFromString(page.String())
	if err != nil {
		return nil, err
	}
	return html.Render(pdfgen.Options{})
}

// sampleInvoice returns an invoice long enough to span several pages.
func sampleInvoice() Invoice {
	inv := Invoice{Number: "2026-0042", Customer: "Example Corp.", Date: "2026-12-16"}
	for i := 1; i <= 80; i++ {
		l := Line{Item: fmt.Sprintf("Widget model %03d", i), Qty: i%7 + 1, Price: 9.5 + float64(i%5)}
		l.Amount = float64(l.Qty) * l.Price
		inv.Lines = append(inv.Lines, l)
		inv.Total += l.Amount
	}
	return inv
}
