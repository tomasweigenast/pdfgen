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

// maxXMPSize is the size above which an XMP metadata file is rejected. An XMP
// packet is a few kilobytes, and the file is held in memory twice, as read
// and as part of the packet, so the limit bounds what a source that never
// ends can take.
const maxXMPSize = 64 << 20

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
	data, err := io.ReadAll(io.LimitReader(src.Body, maxXMPSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxXMPSize {
		return nil, fmt.Errorf("file is larger than %d bytes", maxXMPSize)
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
