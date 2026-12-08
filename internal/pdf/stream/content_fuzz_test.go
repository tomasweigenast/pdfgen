package stream

import (
	"io"
	"log/slog"
	"math"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/matrix"
	"github.com/tomasweigenast/pdfgen/internal/pdf/fonts"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// fuzzImage is an image whose identifier comes from the input.
type fuzzImage struct{ id string }

func (i fuzzImage) ID() string { return i.id }

func (i fuzzImage) Embed(_ *slog.Logger, pdf *writer.PDF, interpolate bool, _ float64) (writer.Ref, error) {
	return pdf.Add(&writer.Stream{Dict: writer.NewDict("Subtype", writer.Name("Image"), "Interpolate", interpolate), Data: []byte{0}}), nil
}

var fuzzNumbers = []float64{
	0, 1, -1, 0.5, -0.25, 1e-7, 12.345678, 100000, -1e9, 1e18, 1e300, 255, 0.999999, 3.4e38,
	math.NaN(), math.Inf(1), math.Inf(-1), math.Copysign(0, -1),
}

var fuzzColorSpaces = []string{
	syntax.SRGB, syntax.HSL, syntax.HWB, syntax.Lab, syntax.LCH, syntax.XYZD50, syntax.XYZD65,
	syntax.Oklab, syntax.Oklch, syntax.DeviceCMYK, "bogus",
}

// program reads the operations to draw from the bytes of the input.
type program struct {
	b   []byte
	pos int
}

func (p *program) more() bool { return p.pos < len(p.b) }

func (p *program) next() int {
	if p.pos >= len(p.b) {
		return 0
	}
	p.pos++
	return int(p.b[p.pos-1])
}

func (p *program) num() float64 { return fuzzNumbers[p.next()%len(fuzzNumbers)] }

func (p *program) nums(n int) []float64 {
	v := make([]float64, n)
	for i := range v {
		v[i] = p.num()
	}
	return v
}

// FuzzContentOperators draws an arbitrary sequence of operations, with names,
// strings and numbers from the input, and reads every stream it made back with
// an independent content stream reader: each operator must be known, take the
// operands it was given, and no value may escape its token. The stream must
// also never restore a graphics state it did not save.
func FuzzContentOperators(f *testing.F) {
	f.Add([]byte{0, 2, 1, 1, 1, 1, 1, 1, 3, 5, 6, 9, 4}, "Name", "text")
	f.Add([]byte{1, 1, 1}, "", "")
	f.Add([]byte{20, 21, 22, 23, 24, 25, 26, 27, 28}, "A B/C(D)<E>%F#G", "\r\n)(\\")
	f.Add([]byte{11, 3, 8, 14, 14, 15, 12, 13, 19, 18, 17, 16, 10, 9, 7}, " Q q BT ET ", "\xff\x00")
	f.Add([]byte{6, 12, 7, 12, 6, 14, 6, 15, 6, 16, 2, 14, 14, 14, 14, 14, 14}, "x", "y")
	f.Fuzz(func(t *testing.T, ops []byte, name, text string) {
		if len(ops) > 2000 {
			return
		}
		res := NewResources(writer.Ref{Num: 9})
		root := New(res, Options{
			PageRectangle: [4]float64{0, 0, 100, 100},
			ColorProfiles: map[string]bool{"--" + name: true},
			Compress:      len(ops)%2 == 0,
			Tags:          &Tags{},
		})
		streams := []*Stream{root}
		type nest struct{ text, marks bool }
		state := map[*Stream]*nest{root: {}}
		add := func(s *Stream) *Stream {
			streams = append(streams, s)
			state[s] = &nest{}
			return s
		}

		p := &program{b: ops}
		for steps := 0; p.more() && steps < 500; steps++ {
			s := streams[p.next()%len(streams)]
			st := state[s]
			switch p.next() % 40 {
			case 0:
				s.PushState()
			case 1, 2:
				s.PopState()
			case 3:
				n := p.nums(6)
				s.Transform(n[0], n[1], n[2], n[3], n[4], n[5])
			case 4:
				if !st.text {
					s.BeginText()
					st.text = true
				}
			case 5:
				if st.text {
					s.EndText()
					st.text = false
				}
			case 6:
				s.SetFontSize(name, p.num())
			case 7:
				space := fuzzColorSpaces[p.next()%len(fuzzColorSpaces)]
				n := 3
				if space == syntax.DeviceCMYK {
					n = 4
				}
				s.SetColor(syntax.NewColor(space, p.nums(n), p.num()), p.next()%2 == 0)
			case 8:
				s.SetColor(syntax.NewColor("--"+name, p.nums(p.next()%4+1), p.num()), p.next()%2 == 0)
			case 9:
				fill := p.next()%2 == 0
				s.SetAlpha(p.num(), p.next()%2 == 0, &fill)
			case 10:
				s.SetBlendMode(name)
			case 11:
				s.SetState(writer.NewDict(writer.Name(name), p.num()))
			case 12:
				n := p.nums(4)
				add(s.AddGroup(n[0], n[1], n[2], n[3]))
			case 13:
				n := p.nums(6)
				add(s.AddPattern(n[0], n[1], n[2], n[3], n[4], n[5], matrix.New(n[0], n[1], n[2], n[3], n[4], n[5])))
			case 14:
				fn := InterpolationFunction([]float64{0, 1}, p.nums(3), p.nums(3), p.num())
				sh := s.AddShading(p.next()%3+1, p.nums(2), p.nums(4), p.next()%2 == 0, fn, name)
				s.PaintShading(sh)
			case 15:
				s.DrawXObject(s.AddImage(fuzzImage{name}, p.next()%2 == 0, p.num()))
			case 16:
				n := p.nums(6)
				s.MoveTo(n[0], n[1])
				s.LineTo(n[2], n[3])
				s.CurveTo(n[0], n[1], n[2], n[3], n[4], n[5])
				s.CurveStartTo(n[0], n[1], n[2], n[3])
				s.CurveEndTo(n[0], n[1], n[2], n[3])
				s.Rectangle(n[0], n[1], n[2], n[3])
				s.ClosePath()
				s.Fill(p.next()%2 == 0)
				s.Clip(p.next()%2 == 0)
				s.EndPath()
			case 17:
				s.SetDash(p.nums(p.next()%4), p.num())
			case 18:
				s.ShowTextString(text)
				s.ShowTextNextLine(text)
				s.ShowTextSpaced(p.num(), p.num(), text)
			case 19:
				s.ShowText(fonts.TJ([]fonts.TJElement{
					{CID: uint16(p.next()), Before: p.num(), Adjust: p.num()},
					{CID: uint16(p.next() << 8), Before: p.num(), Adjust: p.num()},
				}))
			case 20:
				var props *writer.Dict
				if p.next()%2 == 0 {
					props = writer.NewDict("MCID", p.next(), writer.Name(name), writer.Text(text))
				}
				s.BeginMarkedContent(name, props)
				st.marks = true
			case 21:
				if st.marks {
					s.EndMarkedContent()
					st.marks = false
				}
			case 22:
				var props *writer.Dict
				if p.next()%2 == 0 {
					props = writer.NewDict(writer.Name(name), writer.Text(text))
				}
				s.MarkedPoint(name, props)
			case 23:
				raw := []byte(text)
				s.InlineImage(p.next()%100, p.next()%100, [...]string{"RGB", "Gray", "CMYK"}[p.next()%3], 8, raw)
			case 24:
				s.SetColorSpecial(name, p.next()%2 == 0, p.nums(p.next()%5)...)
			case 25:
				s.SetRenderingIntent(name)
			case 26:
				s.SetGraphicsState(name)
			case 27:
				s.SetColorSpace(name, p.next()%2 == 0)
			case 28:
				s.Marked(new(int), name, func() { s.Rectangle(0, 0, 1, 1) })
			case 29:
				s.Artifact(func() { s.Rectangle(0, 0, 1, 1) })
			case 30:
				s.SetLineWidth(p.num())
				s.SetLineCap(p.next())
				s.SetLineJoin(p.next())
				s.SetMiterLimit(p.num())
				s.SetFlatness(p.num())
			case 31:
				s.SetCharSpacing(p.num())
				s.SetWordSpacing(p.num())
				s.SetHorizontalScaling(p.num())
				s.SetLeading(p.num())
				s.SetTextRendering(p.next())
				s.SetTextRise(p.num())
			case 32:
				n := p.nums(6)
				s.MoveTextTo(n[0], n[1])
				s.MoveTextSetLeading(n[2], n[3])
				s.SetTextMatrix(n[0], n[1], n[2], n[3], n[4], n[5])
				s.NextLine()
			case 33:
				s.SetColorGray(p.num(), p.next()%2 == 0)
				s.SetColorRGB(p.num(), p.num(), p.num(), p.next()%2 == 0)
				s.SetColorCMYK(p.num(), p.num(), p.num(), p.num(), p.next()%2 == 0)
				s.SetColorComponents(p.next()%2 == 0, p.nums(p.next()%4+1)...)
			case 34:
				n := p.nums(4)
				s.SetBBox(n[0], n[1], n[2], n[3])
			case 35:
				group := s.SetAlphaState(p.num(), p.num(), p.num(), p.num(), name)
				add(group)
			}
		}

		for i, s := range streams {
			ops, err := readContent(s.Bytes())
			if err != nil {
				t.Fatalf("stream %d is not a valid content stream: %v\n%q", i, err, s.Bytes())
			}
			depth := 0
			for _, o := range ops {
				switch o.op {
				case "q":
					depth++
				case "Q":
					depth--
					if depth < 0 {
						t.Fatalf("stream %d restores a state it did not save\n%q", i, s.Bytes())
					}
				}
			}
		}

		// The resources of the streams must assemble and write.
		pdf := writer.New()
		ref := pdf.Reserve()
		if err := res.Embed(pdf, ref); err != nil {
			t.Fatalf("Embed: %v", err)
		}
		pdf.Add(root.Object())
		for _, compress := range []bool{false, true} {
			if err := pdf.Write(io.Discard, writer.WriteOptions{Compress: compress}); err != nil {
				t.Fatalf("Write: %v", err)
			}
		}
	})
}
