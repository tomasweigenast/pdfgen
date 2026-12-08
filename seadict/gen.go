//go:build ignore

// Command gen downloads the ICU word break dictionaries and writes the
// compressed word lists embedded by this package. Run it with
// "go generate ./seadict" after changing the tag.
//
// Each output file holds the sorted, de-duplicated words, front-coded (a
// byte with the number of bytes shared with the previous word, the rest of
// the word and a zero byte) and compressed with gzip, without a timestamp so
// that the output is reproducible.
package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
)

const tag = "release-79.1"

// sums are the SHA-256 of the files at the tag, so that a regeneration
// starts from the same bytes.
var sums = map[string]string{
	"thaidict":    "3166abde40c0f44ab91c28f5ce96d7d1472cb7882e1c0bda0a72f8f69dba4274",
	"laodict":     "3c876934a3fa81031d2333525eafaca6a7c9f842e3b98f18c38880420afb5d36",
	"khmerdict":   "87bee2d17cd5148aa36957eb05409eefc124de8ad519b81b789298ef3e60b5d9",
	"burmesedict": "61d8abc3d9102b2f9bf0c9f44db0d7ab89b18172d8cd26832e4c83174bd8673b",
}

var dictionaries = []struct{ source, output string }{
	{"thaidict", "thai"},
	{"laodict", "lao"},
	{"khmerdict", "khmer"},
	{"burmesedict", "burmese"},
}

func main() {
	for _, d := range dictionaries {
		url := fmt.Sprintf("https://raw.githubusercontent.com/unicode-org/icu/%s/icu4c/source/data/brkitr/dictionaries/%s.txt", tag, d.source)
		words, err := fetch(url, sums[d.source])
		if err != nil {
			log.Fatalf("%s: %v", d.source, err)
		}
		if err := write("data/"+d.output+".dict.gz", words); err != nil {
			log.Fatalf("%s: %v", d.output, err)
		}
		fmt.Printf("%s: %d words\n", d.output, len(words))
	}
}

func fetch(url, sum string) ([]string, error) {
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(body)); got != sum {
		return nil, fmt.Errorf("%s: SHA-256 is %s, want %s", url, got, sum)
	}
	var words []string
	sc := bufio.NewScanner(bytes.NewReader(body))
	first := true
	for sc.Scan() {
		line := sc.Text()
		if first {
			line = strings.TrimPrefix(line, "\xef\xbb\xbf")
			first = false
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		words = append(words, line)
	}
	slices.Sort(words)
	return slices.Compact(words), sc.Err()
}

func write(path string, words []string) error {
	var enc bytes.Buffer
	prev := ""
	for _, w := range words {
		k := 0
		for k < len(w) && k < len(prev) && k < 255 && w[k] == prev[k] {
			k++
		}
		enc.WriteByte(byte(k))
		enc.WriteString(w[k:])
		enc.WriteByte(0)
		prev = w
	}
	var out bytes.Buffer
	zw, err := gzip.NewWriterLevel(&out, gzip.BestCompression)
	if err != nil {
		return err
	}
	if _, err := zw.Write(enc.Bytes()); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, out.Bytes(), 0o644)
}
