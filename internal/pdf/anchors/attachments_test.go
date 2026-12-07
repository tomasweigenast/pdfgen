package anchors_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/pdf/anchors"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

func stringAttachment(data, relationship string) anchors.Attachment {
	return anchors.Attachment{
		Open: func() (*urls.Source, error) {
			return urls.FromBytes([]byte(data), ""), nil
		},
		Relationship: relationship,
	}
}

func TestEmbedFilesGivesRelationshipsInOrder(t *testing.T) {
	linked := []html.Attachment{{URL: "data:,linked"}}
	attachments := []anchors.Attachment{
		stringAttachment("one", ""),
		stringAttachment("given", "Source"),
		stringAttachment("two", ""),
		stringAttachment("three", ""),
	}
	got := anchors.EmbedFiles(writer.New(), &anchors.LinkedFiles{}, linked, attachments, []string{"Data", "Alternative"}, nil, false)
	var relationships []string
	for _, a := range got {
		relationships = append(relationships, a.Relationship)
	}
	want := "Unspecified,Data,Source,Alternative,Unspecified"
	if s := strings.Join(relationships, ","); s != want {
		t.Errorf("relationships = %s, want %s", s, want)
	}
}

func TestEmbedFilesOrdersTheNameTreeByDocumentThenOptions(t *testing.T) {
	file := writer.New()
	linked := []html.Attachment{{URL: "data:,from head"}}
	a := stringAttachment("from options", "")
	a.Name = "options.txt"
	anchors.EmbedFiles(file, &anchors.LinkedFiles{}, linked, []anchors.Attachment{a}, nil, nil, false)
	var out bytes.Buffer
	if err := file.Write(&out, writer.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	if head, opt := strings.Index(s, "attachment.bin"), strings.Index(s, "options.txt"); head < 0 || opt < head {
		t.Errorf("name tree order: head at %d, options at %d", head, opt)
	}
}

func TestEmbedFilesOfNothingChangesNothing(t *testing.T) {
	file := writer.New()
	if got := anchors.EmbedFiles(file, &anchors.LinkedFiles{}, nil, nil, []string{"Data"}, nil, false); len(got) != 0 {
		t.Errorf("embedded %d files", len(got))
	}
	if _, ok := file.Catalog().Get("Names"); ok {
		t.Error("catalog has names")
	}
}

func TestAssociateFilesListsSpecificationsInTheCatalog(t *testing.T) {
	file := writer.New()
	got := anchors.EmbedFiles(file, &anchors.LinkedFiles{}, nil, []anchors.Attachment{
		stringAttachment("one", "Data"), stringAttachment("two", ""),
	}, nil, nil, false)
	anchors.AssociateFiles(file, got)
	var out bytes.Buffer
	if err := file.Write(&out, writer.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	for _, want := range []string{"/AFRelationship /Data", "/AFRelationship /Unspecified", "/AF ["} {
		if !strings.Contains(s, want) {
			t.Errorf("PDF has no %q", want)
		}
	}
}

func TestAssociateFilesWithoutFilesChangesNothing(t *testing.T) {
	file := writer.New()
	anchors.AssociateFiles(file, nil)
	if _, ok := file.Catalog().Get("AF"); ok {
		t.Error("catalog has /AF")
	}
}
