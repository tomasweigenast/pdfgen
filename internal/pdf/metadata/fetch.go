package metadata

import (
	"context"
	"fmt"
	"io"

	"golang.org/x/text/encoding/htmlindex"

	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// FetchXMP reads the XMP metadata files at locations, paths or URLs, with
// fetcher, and returns their contents in UTF-8. Any error stops the
// reading and is returned.
func FetchXMP(fetcher urls.Fetcher, locations []string) ([][]byte, error) {
	var out [][]byte
	for _, location := range locations {
		data, err := fetchXMP(fetcher, location)
		if err != nil {
			return nil, fmt.Errorf("read XMP metadata %q: %w", location, err)
		}
		out = append(out, data)
	}
	return out, nil
}

func fetchXMP(fetcher urls.Fetcher, location string) ([]byte, error) {
	var src *urls.Source
	var err error
	if urls.IsAbsolute(location) {
		src, err = urls.OpenURL(context.Background(), fetcher, location, "")
	} else {
		src, err = urls.OpenPath(location, "")
	}
	if err != nil {
		return nil, err
	}
	defer src.Body.Close()
	data, err := io.ReadAll(src.Body)
	if err != nil {
		return nil, err
	}
	if src.ProtocolEncoding == "" {
		return data, nil
	}
	enc, err := htmlindex.Get(src.ProtocolEncoding)
	if err != nil {
		return nil, fmt.Errorf("unknown charset %q", src.ProtocolEncoding)
	}
	return enc.NewDecoder().Bytes(data)
}
