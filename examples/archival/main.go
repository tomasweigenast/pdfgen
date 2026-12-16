// Command archival writes invoice.pdf as an archival PDF/A-3b file with
// tagged content for assistive technologies and the invoice data attached
// as JSON, the way electronic invoice formats carry it.
package main

import (
	"fmt"
	"io"
	"log"
	"os"

	"github.com/tomasweigenast/pdfgen"
)

const page = `<!DOCTYPE html>
<html lang="en">
<title>Invoice 2026-0042</title>
<style>@page { size: A4; margin: 20mm } body { font-family: serif }</style>
<h1>Invoice 2026-0042</h1>
<p>Total due: <strong>1,250.00 EUR</strong>. The machine-readable data is
attached to this file as invoice.json.</p>`

const data = `{"number": "2026-0042", "total": 1250.00, "currency": "EUR"}`

func main() {
	f, err := os.Create("invoice.pdf")
	if err != nil {
		log.Fatal(err)
	}
	if err := run(f, options()); err != nil {
		f.Close()
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
	fmt.Println("wrote invoice.pdf")
}

// run renders the page and writes it to w.
func run(w io.Writer, opts pdfgen.Options) error {
	html, err := pdfgen.HTMLFromString(page)
	if err != nil {
		return err
	}
	return html.WritePDF(w, opts)
}

// options asks for PDF/A-3b, tags and the attached data.
func options() pdfgen.Options {
	attachment := pdfgen.AttachmentFromString(data)
	attachment.Name = "invoice.json"
	attachment.Description = "Invoice data"
	attachment.Relationship = pdfgen.RelationshipData

	return pdfgen.Options{
		PDFVariant:  pdfgen.PDFA3B, // also sets the PDF version and an sRGB output intent
		PDFTags:     true,          // structure tree for screen readers
		Attachments: []*pdfgen.Attachment{attachment},
	}
}
