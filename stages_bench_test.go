package pdfgen

import (
	"context"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/css/targets"
	"github.com/tomasweigenast/pdfgen/internal/draw"
	"github.com/tomasweigenast/pdfgen/internal/images"
	"github.com/tomasweigenast/pdfgen/internal/layout"
	"github.com/tomasweigenast/pdfgen/internal/pdf"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/svg"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// stages runs the steps of Render one at a time, with the default options.
type stages struct {
	h        *HTML
	fonts    *FontConfiguration
	styleFor *cascade.StyleFor
	builder  *boxes.Builder
	root     boxes.Box
	pages    []*boxes.PageBox
}

func newStages(b *testing.B, name string, fonts *FontConfiguration) *stages {
	b.Helper()
	h, err := HTMLFromFile(testutil.ModuleRoot(b) + "/testdata/bench/" + name + ".html")
	if err != nil {
		b.Fatal(err)
	}
	return &stages{h: h, fonts: fonts}
}

func (s *stages) cascade(b *testing.B) {
	env := &cascade.Environment{MediaType: s.h.mediaType, Fetcher: internalFetcher(s.h.fetcher), FontConfig: s.fonts.config}
	collector := targets.NewCollector()
	styleFor, err := cascade.ComputeAll(s.h.doc, cascade.Options{Environment: env, Targets: collector})
	if err != nil {
		b.Fatal(err)
	}
	getImage := images.NewGetter(context.Background(), internalFetcher(s.h.fetcher), nil, images.Options{FontConfig: s.fonts.config})
	s.styleFor = styleFor
	s.builder = &boxes.Builder{
		StyleFor:  styleFor,
		GetImage:  getImage,
		InlineSVG: svg.NewInlineLoader(context.Background(), internalFetcher(s.h.fetcher), getImage, s.fonts.config, nil, nil),
		Targets:   collector,
	}
}

func (s *stages) build(b *testing.B) {
	root, err := s.builder.Build(s.h.doc)
	if err != nil {
		b.Fatal(err)
	}
	s.root = root
}

func (s *stages) layout(b *testing.B) {
	pages, err := layout.LayoutDocument(s.h.doc, s.root, layout.NewContext(s.builder), 0)
	if err != nil {
		b.Fatal(err)
	}
	s.pages = pages
}

func (s *stages) draw() {
	res := stream.NewResources(nil)
	for _, page := range s.pages {
		st := stream.New(res, stream.Options{PageRectangle: [4]float64{0, 0, page.MarginWidth(), page.MarginHeight()}})
		draw.DrawPage(st, page)
	}
}

// BenchmarkStages measures each step of the rendering and writing of the
// benchmark documents. The steps before the one measured run with the timer
// stopped, as each step changes what the previous ones made.
func BenchmarkStages(b *testing.B) {
	fonts := NewFontConfiguration()
	for _, name := range []string{"text", "table", "layout", "images", "svg", "pages"} {
		b.Run(name+"/cascade", func(b *testing.B) {
			s := newStages(b, name, fonts)
			b.ReportAllocs()
			for b.Loop() {
				s.cascade(b)
			}
		})
		b.Run(name+"/build", func(b *testing.B) {
			s := newStages(b, name, fonts)
			b.ReportAllocs()
			for b.Loop() {
				b.StopTimer()
				s.cascade(b)
				b.StartTimer()
				s.build(b)
			}
		})
		b.Run(name+"/layout", func(b *testing.B) {
			s := newStages(b, name, fonts)
			b.ReportAllocs()
			for b.Loop() {
				b.StopTimer()
				s.cascade(b)
				s.build(b)
				b.StartTimer()
				s.layout(b)
			}
		})
		b.Run(name+"/draw", func(b *testing.B) {
			s := newStages(b, name, fonts)
			s.cascade(b)
			s.build(b)
			s.layout(b)
			b.ReportAllocs()
			for b.Loop() {
				s.draw()
			}
		})
		b.Run(name+"/generate", func(b *testing.B) {
			s := newStages(b, name, fonts)
			s.cascade(b)
			s.build(b)
			s.layout(b)
			doc := pdf.NewDocument(s.pages, s.h.doc.Metadata(nil))
			b.ReportAllocs()
			for b.Loop() {
				if err := doc.WritePDF(discard{}, pdf.Options{}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }
