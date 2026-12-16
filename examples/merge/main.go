// Command merge renders several HTML documents, each with its own page size,
// and combines their pages into one file, book.pdf.
package main

import (
	"fmt"
	"io"
	"log"
	"os"

	"github.com/tomasweigenast/pdfgen"
)

var parts = []string{
	`<style>@page { size: A4 } h1 { margin-top: 40% ; text-align: center }</style>
	 <h1>Annual report</h1>`,
	`<style>@page { size: A4 landscape; margin: 15mm }</style>
	 <h2>Figures</h2><p>A wide table fits better on a landscape page.</p>
	 <h2 style="break-before: page">More figures</h2>`,
	`<style>@page { size: A4; margin: 20mm }</style>
	 <h2>Notes</h2><p>Back to portrait.</p>`,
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
