// Command embedded-assets renders an HTML page whose stylesheet and images
// are embedded in the binary with go:embed and served by a custom Fetcher,
// so the program needs no files next to it and makes no network requests.
package main

import (
	"context"
	"embed"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/tomasweigenast/pdfgen"
)

//go:embed assets
var assets embed.FS

// embedFetcher serves URLs of the form asset:name from an fs.FS and refuses
// every other URL.
type embedFetcher struct{ fs embed.FS }

func (f embedFetcher) Fetch(ctx context.Context, url string, headers http.Header) (*pdfgen.Response, error) {
	name, ok := strings.CutPrefix(url, "asset:")
	if !ok {
		return nil, fmt.Errorf("refusing %s", url)
	}
	file, err := f.fs.Open(path.Join("assets", name))
	if err != nil {
		// A FatalError stops the rendering; other errors skip the resource
		// with a warning.
		return nil, &pdfgen.FatalError{URL: url, Err: err}
	}
	// MIMEType takes the media type alone and Encoding the charset.
	mediaType, params, _ := mime.ParseMediaType(mime.TypeByExtension(path.Ext(name)))
	return &pdfgen.Response{
		URL:      url,
		Status:   200,
		MIMEType: mediaType,
		Encoding: params["charset"],
		Body:     file,
	}, nil
}

func init() {
	// Resolve relative references, such as style.css, against asset: URLs.
	pdfgen.RegisterHierarchicalScheme("asset")
}

func main() {
	f, err := os.Create("certificate.pdf")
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
	fmt.Println("wrote certificate.pdf")
}

func run(w io.Writer) error {
	page, err := assets.ReadFile("assets/index.html")
	if err != nil {
		return err
	}
	html, err := pdfgen.HTMLFromBytes(page,
		pdfgen.WithBaseURL("asset:index.html"),
		pdfgen.WithFetcher(embedFetcher{assets}))
	if err != nil {
		return err
	}
	return html.WritePDF(w, pdfgen.Options{})
}
