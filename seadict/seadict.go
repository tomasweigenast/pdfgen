package seadict

import (
	"bytes"
	"compress/gzip"
	"embed"
	"errors"
	"fmt"
	"io"

	"github.com/tomasweigenast/pdfgen/internal/text/wordbreak"
)

//go:generate go run gen.go

//go:embed data/thai.dict.gz data/lao.dict.gz data/khmer.dict.gz data/burmese.dict.gz
var files embed.FS

// maxDecoded bounds what a dictionary may expand to.
const maxDecoded = 16 << 20

func init() {
	for _, d := range []struct {
		script wordbreak.Script
		file   string
	}{
		{wordbreak.Thai, "data/thai.dict.gz"},
		{wordbreak.Lao, "data/lao.dict.gz"},
		{wordbreak.Khmer, "data/khmer.dict.gz"},
		{wordbreak.Burmese, "data/burmese.dict.gz"},
	} {
		wordbreak.Register(d.script, func() (*wordbreak.Dictionary, error) { return load(d.file) })
	}
}

// load decodes an embedded word list.
func load(name string) (*wordbreak.Dictionary, error) {
	raw, err := files.ReadFile(name)
	if err != nil {
		return nil, err
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	data, err := io.ReadAll(io.LimitReader(zr, maxDecoded+1))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if len(data) > maxDecoded {
		return nil, fmt.Errorf("%s: more than %d bytes", name, maxDecoded)
	}
	words, err := decode(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return wordbreak.NewDictionary(words), nil
}

// decode reads a front-coded word list: for each word, a byte with the
// number of bytes shared with the previous word, the remaining bytes and a
// zero byte.
func decode(data []byte) ([]string, error) {
	var words []string
	var prev []byte
	for len(data) > 0 {
		shared := int(data[0])
		end := bytes.IndexByte(data[1:], 0)
		if end < 0 || shared > len(prev) {
			return nil, errors.New("corrupt word list")
		}
		word := append(append(make([]byte, 0, shared+end), prev[:shared]...), data[1:1+end]...)
		words = append(words, string(word))
		prev = word
		data = data[end+2:]
	}
	return words, nil
}
