package anchors

import (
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
