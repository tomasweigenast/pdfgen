package perfgolden

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/css/targets"
	"github.com/tomasweigenast/pdfgen/internal/harfbuzz"
	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/images"
	"github.com/tomasweigenast/pdfgen/internal/layout"
	"github.com/tomasweigenast/pdfgen/internal/svg"
	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// The golden files depend on the text shaper, and on the fonts of the
// machine, which differ between operating systems. They are named after the
// operating system and the shaper that made them.
var mode = func() string {
	shaper := "nocgo"
	if harfbuzz.Available() {
		shaper = "cgo"
	}
	return runtime.GOOS + "-" + shaper
}()

// variants are the styles added to every document after its own. The first
// one adds nothing, the other two force the paths of line breaking that
// justified, hyphenated text and plain, unhyphenated text take.
var variants = []struct{ name, css string }{
	{"orig", ""},
	{"justify", `* { text-align: justify !important; hyphens: auto !important }`},
	{"plain", `* { text-align: left !important; hyphens: none !important }`},
}

// document is a file of the corpus. heavy documents are skipped in short
// mode.
type document struct {
	name, path string
	heavy      bool
}

var corpus = []document{
	{"bench-images", "../../testdata/bench/images.html", false},
	{"bench-layout", "../../testdata/bench/layout.html", false},
	{"bench-pages", "../../testdata/bench/pages.html", true},
	{"bench-svg", "../../testdata/bench/svg.html", false},
	{"bench-table", "../../testdata/bench/table.html", false},
	{"bench-text", "../../testdata/bench/text.html", false},
	{"sample-book", "../../testdata/samples/book/book.html", false},
	{"sample-letter", "../../testdata/samples/letter/letter.html", false},
	{"sample-report", "../../testdata/samples/report/report.html", false},
	{"edges", "../../testdata/text-pipeline/edges.html", false},
	{"bidi", "../../testdata/perfgolden/docs/bidi.html", false},
	{"cjk", "../../testdata/perfgolden/docs/cjk.html", false},
	{"columns", "../../testdata/perfgolden/docs/columns.html", false},
	{"flex", "../../testdata/perfgolden/docs/flex.html", false},
	{"floats", "../../testdata/perfgolden/docs/floats.html", false},
	{"grid", "../../testdata/perfgolden/docs/grid.html", false},
	{"hyphens", "../../testdata/perfgolden/docs/hyphens.html", false},
	{"justify", "../../testdata/perfgolden/docs/justify.html", false},
	{"svg", "../../testdata/perfgolden/docs/svg.html", false},
	{"tables", "../../testdata/perfgolden/docs/tables.html", false},
}

func TestGolden(t *testing.T) {
	update := os.Getenv("PERFGOLDEN_UPDATE") != ""
	fontConfig := pdfgen.NewFontConfiguration()
	internalFonts := fonts.NewFontConfiguration()

	if !checkFonts(t, update, internalFonts) {
		return
	}
	for _, doc := range corpus {
		if doc.heavy && testing.Short() {
			continue
		}
		for _, v := range variants {
			t.Run(doc.name+"/"+v.name, func(t *testing.T) {
				got := render(t, doc.path, v.css, fontConfig, internalFonts)
				file := filepath.Join("..", "..", "testdata", "perfgolden", mode, doc.name+"."+v.name+".golden.gz")
				if update {
					if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := writeGolden(file, got); err != nil {
						t.Fatal(err)
					}
					return
				}
				want, err := readGolden(file)
				if os.IsNotExist(err) {
					t.Skipf("no golden file for %s: generate it with PERFGOLDEN_UPDATE=1", mode)
				}
				if err != nil {
					t.Fatal(err)
				}
				if got != want {
					t.Errorf("%s differs from %s:\n%s", doc.name+"."+v.name, file, firstDiff(want, got))
				}
			})
		}
	}
}

// probeDocuments are rendered to find which fonts the machine gives to the
// generic families and to the scripts of the corpus.
var probeDocuments = []string{
	"../../testdata/perfgolden/docs/cjk.html",
	"../../testdata/perfgolden/docs/bidi.html",
	"../../testdata/perfgolden/docs/justify.html",
}

// checkFonts compares the fonts of the machine with those the golden files
// were made with, since the text of every document depends on them. It
// writes them when updating. It reports whether the comparison should go on:
// with other fonts the golden files cannot apply, which skips the test,
// unless PERFGOLDEN_STRICT is set, which makes it fail.
func checkFonts(t *testing.T, update bool, internalFonts *fonts.FontConfiguration) bool {
	t.Helper()
	faces := map[string]bool{}
	for _, path := range probeDocuments {
		var out strings.Builder
		dumpLines(t, &out, path, "", internalFonts)
		for _, field := range strings.Fields(out.String()) {
			if face, ok := strings.CutPrefix(field, "f="); ok {
				faces[face] = true
			}
		}
	}
	list := make([]string, 0, len(faces))
	for face := range faces {
		list = append(list, face)
	}
	sort.Strings(list)
	got := strings.Join(list, "\n") + "\n"
	file := filepath.Join("..", "..", "testdata", "perfgolden", mode, "fonts.txt")
	if update {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return true
	}
	want, err := os.ReadFile(file)
	if err == nil && string(want) == got {
		return true
	}
	msg := fmt.Sprintf("the fonts of this machine are not those of the golden files for %s (%s): regenerate them with PERFGOLDEN_UPDATE=1", mode, file)
	if os.Getenv("PERFGOLDEN_STRICT") != "" {
		t.Error(msg)
	} else {
		t.Skip(msg + ", or set PERFGOLDEN_STRICT=1 to fail")
	}
	return false
}

// writeGolden stores a golden text compressed, which keeps the files of the
// large documents small. The compression is deterministic.
func writeGolden(file, text string) error {
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return err
	}
	if _, err := zw.Write([]byte(text)); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	if old, err := os.ReadFile(file); err == nil && bytes.Equal(old, buf.Bytes()) {
		return nil
	}
	return os.WriteFile(file, buf.Bytes(), 0o644)
}

func readGolden(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return "", err
	}
	b, err := io.ReadAll(zr)
	return string(b), err
}

// TestDeterministic checks that the oracle itself is stable: the same input
// gives the same bytes and the same dump.
func TestDeterministic(t *testing.T) {
	fontConfig := pdfgen.NewFontConfiguration()
	internalFonts := fonts.NewFontConfiguration()
	path := "../../testdata/perfgolden/docs/justify.html"
	a := render(t, path, variants[1].css, fontConfig, internalFonts)
	b := render(t, path, variants[1].css, fontConfig, internalFonts)
	if a != b {
		t.Fatalf("two renderings differ:\n%s", firstDiff(a, b))
	}
}

// render returns the golden text of a document: the hash of its PDF file and
// the dump of its lines.
func render(t *testing.T, path, extraCSS string, fontConfig *pdfgen.FontConfiguration, internalFonts *fonts.FontConfiguration) string {
	t.Helper()
	var out strings.Builder
	fmt.Fprintf(&out, "pdf sha256 %s\n", pdfHash(t, path, extraCSS, fontConfig))
	dumpLines(t, &out, path, extraCSS, internalFonts)
	return out.String()
}

// stagedDirs are the directories, relative to the repository, the documents
// of the corpus read from.
var stagedDirs = []string{
	"testdata/bench",
	"testdata/samples",
	"testdata/text-pipeline",
	"testdata/perfgolden/docs",
	"internal/harfbuzz/testdata",
}

var (
	stageOnce sync.Once
	stageRoot string
	stageErr  error
)

// staged returns the path of a document of the corpus in a copy of its
// directories at a fixed place. The URLs of the fonts and images of a
// document reach the face identifiers and the PDF file, so rendering where
// the repository is checked out would make the golden files depend on that
// path.
func staged(t *testing.T, path string) string {
	t.Helper()
	stageOnce.Do(func() {
		stageRoot = filepath.Join(os.TempDir(), "pdfgen-perfgolden")
		repo := filepath.Join("..", "..")
		for _, dir := range stagedDirs {
			stageErr = filepath.WalkDir(filepath.Join(repo, dir), func(p string, d os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				rel, err := filepath.Rel(repo, p)
				if err != nil {
					return err
				}
				dst := filepath.Join(stageRoot, rel)
				if d.IsDir() {
					return os.MkdirAll(dst, 0o755)
				}
				data, err := os.ReadFile(p)
				if err != nil {
					return err
				}
				if old, err := os.ReadFile(dst); err == nil && bytes.Equal(old, data) {
					return nil
				}
				tmp, err := os.CreateTemp(filepath.Dir(dst), ".stage-*")
				if err != nil {
					return err
				}
				_, err = tmp.Write(data)
				if cerr := tmp.Close(); err == nil {
					err = cerr
				}
				if err != nil {
					os.Remove(tmp.Name())
					return err
				}
				return os.Rename(tmp.Name(), dst)
			})
			if stageErr != nil {
				return
			}
		}
	})
	if stageErr != nil {
		t.Fatal(stageErr)
	}
	rel, err := filepath.Rel(filepath.Join("..", ".."), path)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(stageRoot, filepath.FromSlash(rel))
}

// pdfHash renders the document with the public API and hashes the file.
func pdfHash(t *testing.T, path, extraCSS string, fontConfig *pdfgen.FontConfiguration) string {
	t.Helper()
	h, err := pdfgen.HTMLFromFile(staged(t, path))
	if err != nil {
		t.Fatal(err)
	}
	opts := pdfgen.Options{
		PDFIdentifier: []byte("perfgolden-oracle"),
		FontConfig:    fontConfig,
	}
	if extraCSS != "" {
		opts.Stylesheets = []*pdfgen.CSS{pdfgen.CSSFromString(extraCSS)}
	}
	doc, err := h.Render(opts)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := doc.WritePDF(&buf, opts); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	if attachmentDates.Match(data) {
		data = attachmentDates.ReplaceAll(data, []byte("${1}/CreationDate (D:00000000000000Z)/ModDate (D:00000000000000Z)"))
		data = contentID.ReplaceAll(data, []byte("${1}00000000000000000000000000000000${2}"))
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// attachmentDates matches the dates of an embedded file. Documents that link
// to an attachment get the date of the writing, which would make the hash
// change every time, so the oracle hides it, together with contentID, the
// second element of the file identifier, which is derived from the content
// and so from the dates.
var contentID = regexp.MustCompile(`(/ID \[\([^)]*\) \()[0-9a-f]{32}(\)\])`)

var attachmentDates = regexp.MustCompile(`(/Size \d+)/CreationDate \(D:\d{14}Z\)/ModDate \(D:\d{14}Z\)`)

// layoutPages lays out the document with the internal packages, following
// the steps of the public rendering, and returns its page boxes.
func layoutPages(t *testing.T, path, extraCSS string, fontConfig *fonts.FontConfiguration) []*boxes.PageBox {
	t.Helper()
	abs, err := filepath.Abs(staged(t, path))
	if err != nil {
		t.Fatal(err)
	}
	baseURL := urls.PathToURL(abs)
	src, err := os.Open(abs)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	doc, err := html.Parse(io.Reader(src), "", baseURL)
	if err != nil {
		t.Fatal(err)
	}
	shaper, err := linebreak.ResolveShaper(linebreak.ShaperAuto)
	if err != nil {
		t.Fatal(err)
	}
	fetcher := urls.NewDefaultFetcher()
	env := &cascade.Environment{
		MediaType:     pdfgen.DefaultMediaType,
		Fetcher:       fetcher,
		FontConfig:    fontConfig,
		ColorProfiles: &cascade.ColorProfiles{},
	}
	collector := targets.NewCollector()
	cascadeOpts := cascade.Options{Environment: env, Targets: collector}
	if extraCSS != "" {
		cascadeOpts.UserStylesheets = []*cascade.Stylesheet{cascade.ParseStylesheet(extraCSS, "", env)}
	}
	styleFor, err := cascade.ComputeAll(doc, cascadeOpts)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	getImage := images.NewGetter(ctx, fetcher, nil, images.Options{FontConfig: fontConfig, Shaper: shaper})
	builder := &boxes.Builder{
		StyleFor:     styleFor,
		GetImage:     getImage,
		InlineSVG:    svg.NewInlineLoader(ctx, fetcher, getImage, fontConfig, shaper, nil),
		Targets:      collector,
		CounterStyle: env.CounterStyle,
		Shaper:       shaper,
	}
	root, err := builder.Build(doc)
	if err != nil {
		t.Fatal(err)
	}
	layoutCtx := layout.NewContext(builder)
	layoutCtx.Cancel = ctx
	pages, err := layout.LayoutDocument(doc, root, layoutCtx, 0)
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

// dumpLines writes, for every page and every line box, the text boxes of the
// line with their position, width, text and glyph IDs.
func dumpLines(t *testing.T, out *strings.Builder, path, extraCSS string, fontConfig *fonts.FontConfiguration) {
	t.Helper()
	pages := layoutPages(t, path, extraCSS, fontConfig)
	for i, page := range pages {
		fmt.Fprintf(out, "== page %d %s x %s\n", i+1, num(page.Base().Width.Or(0)), num(page.Base().Height.Or(0)))
		d := &dumper{out: out}
		d.walk(page)
	}
}

type dumper struct {
	out  *strings.Builder
	line int
}

func (d *dumper) walk(b boxes.Box) {
	switch b := b.(type) {
	case *boxes.LineBox:
		d.line++
		f := b.Base()
		fmt.Fprintf(d.out, "L%d x=%s y=%s w=%s h=%s\n", d.line, num(f.PositionX), num(f.PositionY), num(f.Width.Or(0)), num(f.Height.Or(0)))
	case *boxes.TextBox:
		d.text(b)
		return
	}
	if p, ok := b.(boxes.Parent); ok {
		for _, child := range p.ParentBase().Children {
			d.walk(child)
		}
	}
}

func (d *dumper) text(b *boxes.TextBox) {
	f := b.Base()
	fmt.Fprintf(d.out, "  T x=%s y=%s w=%s j=%s %q", num(f.PositionX), num(f.PositionY), num(f.Width.Or(0)),
		num(b.JustificationSpacing), b.Text)
	if b.Layout == nil {
		d.out.WriteString(" nolayout\n")
		return
	}
	line := b.Layout.FirstLine()
	if line == nil {
		d.out.WriteString(" noline\n")
		return
	}
	// Consecutive runs of one face, size and direction are written as one.
	for i := 0; i < len(line.Runs); {
		run := line.Runs[i]
		face := ""
		if run.Face != nil {
			sum := sha256.Sum256([]byte(run.Face.ID))
			face = hex.EncodeToString(sum[:3])
		}
		var ids []string
		adv := crc32.NewIEEE()
		for ; i < len(line.Runs); i++ {
			next := line.Runs[i]
			if next.Face != run.Face || next.Size != run.Size || next.Level != run.Level {
				break
			}
			for _, g := range next.Glyphs {
				id := strconv.FormatUint(uint64(g.ID), 10)
				if g.Empty {
					id = "_" + id
				}
				ids = append(ids, id)
				fmt.Fprintf(adv, "%d,%d,%d,%d;", g.XAdvance, g.YAdvance, g.XOffset, g.YOffset)
			}
		}
		fmt.Fprintf(d.out, " | f=%s s=%s lv=%d adv=%08x g=%s", face, num(run.Size), run.Level, adv.Sum32(), strings.Join(ids, ","))
	}
	d.out.WriteByte('\n')
}

// num formats a length with a fixed precision, so that the dump does not
// depend on the printing of floating-point numbers.
func num(v float64) string {
	s := strconv.FormatFloat(v, 'f', 4, 64)
	if s == "-0.0000" {
		return "0.0000"
	}
	return s
}

// firstDiff describes how got differs from want: whether the hash of the PDF
// file changed and the first line of the dump that did.
func firstDiff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	var msg strings.Builder
	if w[0] != g[0] {
		fmt.Fprintf(&msg, "the PDF file changed:\n  want: %s\n  got:  %s\n", w[0], g[0])
	}
	page := ""
	for i := 1; i < max(len(w), len(g)); i++ {
		var a, b string
		if i < len(w) {
			a = w[i]
		}
		if i < len(g) {
			b = g[i]
		}
		if strings.HasPrefix(a, "== page") {
			page = a
		}
		if a == b {
			continue
		}
		// The line box that the text box belongs to.
		lineBox := ""
		for j := min(i, len(g)-1); j >= 0; j-- {
			if strings.HasPrefix(g[j], "L") {
				lineBox = g[j]
				break
			}
		}
		fmt.Fprintf(&msg, "first difference in the lines, at line %d of the golden file (%s, %s):\n  want: %s\n  got:  %s\n(%d lines wanted, %d got)",
			i+1, page, lineBox, a, b, len(w), len(g))
		return msg.String()
	}
	msg.WriteString("the lines are the same")
	return msg.String()
}
