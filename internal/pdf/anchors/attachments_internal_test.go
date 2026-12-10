package anchors

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

func TestAttachmentOverTheSizeLimitIsSkipped(t *testing.T) {
	old := maxAttachmentSize
	maxAttachmentSize = 8
	t.Cleanup(func() { maxAttachmentSize = old })
	c := logging.StartCapture()
	defer c.Close()

	open := func(data string) Attachment {
		return Attachment{Open: func() (*urls.Source, error) { return urls.FromBytes([]byte(data), ""), nil }}
	}
	got := EmbedFiles(writer.New(), &LinkedFiles{}, nil, []Attachment{open("12345678"), open("123456789")}, nil, nil, false)
	if len(got) != 1 {
		t.Errorf("embedded %d files, want 1", len(got))
	}
	if lines := c.Lines(); len(lines) != 1 || !strings.Contains(lines[0], "larger than") {
		t.Errorf("logs = %q, want one about the size", lines)
	}
}

func TestAttachmentsOverTheTotalLimitAreSkipped(t *testing.T) {
	old := maxTotalAttachmentSize
	maxTotalAttachmentSize = 10
	t.Cleanup(func() { maxTotalAttachmentSize = old })
	c := logging.StartCapture()
	defer c.Close()

	open := func(data string) Attachment {
		return Attachment{Open: func() (*urls.Source, error) { return urls.FromBytes([]byte(data), ""), nil }}
	}
	files := &LinkedFiles{}
	got := EmbedFiles(writer.New(), files, nil, []Attachment{open("123456"), open("12345"), open("1234")}, nil, nil, false)
	if len(got) != 2 || files.used != 10 {
		t.Errorf("embedded %d files with %d bytes, want 2 with 10", len(got), files.used)
	}
	if lines := c.Lines(); len(lines) != 1 {
		t.Errorf("logs = %q, want one", lines)
	}
}

func TestFileNameOfURLWithoutFileFallsBack(t *testing.T) {
	for _, u := range []string{"https://example.org/", "https://example.org", "data:,x", ""} {
		if got := fileName(Attachment{}, &urls.Source{BaseURL: u}); got != "attachment.bin" {
			t.Errorf("fileName(%q) = %q", u, got)
		}
	}
	if got := fileName(Attachment{}, &urls.Source{BaseURL: "https://example.org/a/b%20c.txt"}); got != "b c.txt" {
		t.Errorf("fileName = %q", got)
	}
}

func TestAttachmentWithoutSourceIsLogged(t *testing.T) {
	c := logging.StartCapture()
	defer c.Close()
	if got := EmbedFiles(writer.New(), &LinkedFiles{}, nil, []Attachment{{}}, nil, nil, false); len(got) != 0 {
		t.Errorf("embedded %d files", len(got))
	}
	if len(c.Lines()) != 1 {
		t.Errorf("logs = %q", c.Lines())
	}
}

// A reader that extracts an attachment may use its name as a path, so the
// name written for the file has no directories and no control characters,
// whatever the document or the options ask for.
func TestAttachmentNamesHaveNoPathsOrControlCharacters(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"report.pdf", "report.pdf"},
		{"../../etc/passwd", "passwd"},
		{`..\..\windows\system.ini`, "system.ini"},
		{`C:\Windows\a.txt`, "a.txt"},
		{`C:a.txt`, "a.txt"},
		{"/abs/path/file.txt", "file.txt"},
		{"a/b\\c/d.txt", "d.txt"},
		{"evil.txt\x00.pdf", "evil.txt.pdf"},
		{"line\r\nbreak\t.txt", "linebreak.txt"},
		{"\x01\x7f\u0085name\u2028.txt", "name.txt"},
		{"caf\u00e9 \U0001F600.txt", "caf\u00e9 \U0001F600.txt"},
		{"bad\xffutf8.txt", "bad\ufffdutf8.txt"},
		{"..", "attachment.bin"},
		{".", "attachment.bin"},
		{"dir/", "attachment.bin"},
		{"\x00\x01", "attachment.bin"},
		{"  ", "attachment.bin"},
		{"", "attachment.bin"},
	} {
		file := writer.New()
		a := Attachment{Name: tc.name, Open: func() (*urls.Source, error) { return urls.FromBytes([]byte("x"), ""), nil }}
		EmbedFiles(file, &LinkedFiles{}, nil, []Attachment{a}, nil, nil, false)

		var spec *writer.Dict
		for n := 1; ; n++ {
			o, ok := file.Object(writer.Ref{Num: n})
			if !ok {
				break
			}
			if d, ok := o.(*writer.Dict); ok {
				if _, isSpec := d.Get("EF"); isSpec {
					spec = d
				}
			}
		}
		if spec == nil {
			t.Fatalf("%q: no file specification", tc.name)
		}
		f, _ := spec.Get("F")
		uf, _ := spec.Get("UF")
		if got := string(f.(writer.String).Bytes()); got != tc.want {
			t.Errorf("/F of %q = %q, want %q", tc.name, got, tc.want)
		}
		if got := uf.(writer.String); !bytes.Equal(got.Bytes(), writer.Text(tc.want).Bytes()) {
			t.Errorf("/UF of %q = %x, want %x", tc.name, got.Bytes(), writer.Text(tc.want).Bytes())
		}
	}
}
