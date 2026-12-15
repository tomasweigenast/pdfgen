package pdfgen

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"reflect"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/pdf"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// Attachment is a file to embed in the PDF file, to pass in
// Options.Attachments. Its source is read when the PDF file is written,
// each time it is written; a reader can only be read once.
//
// Of the source options, WithBaseURL and WithFetcher apply; without
// WithFetcher a URL is fetched with a new DefaultFetcher.
type Attachment struct {
	// Name is the file name shown for the attachment. Empty derives it from
	// the URL of the source.
	Name string
	// Description is a description of the attachment, empty for none.
	Description string
	// Created and Modified are the creation and modification dates of the
	// attachment. The constructors set them to the dates of the file for
	// AttachmentFromFile, and to the time the attachment is made otherwise.
	Created, Modified time.Time
	// Relationship is the relationship between the attachment and the PDF
	// file, such as RelationshipData or RelationshipSource. Empty takes the
	// next entry of Options.AttachmentRelationships, or
	// RelationshipUnspecified when there is none left.
	Relationship AttachmentRelationship

	open func(ctx context.Context) (*urls.Source, error)
}

// newAttachment makes an attachment dated now, whose source is opened by
// open with the configured fetcher or a new default one.
func newAttachment(c *sourceConfig, open func(ctx context.Context, f Fetcher, baseURL string) (*urls.Source, error)) *Attachment {
	now := time.Now()
	return &Attachment{
		Created:  now,
		Modified: now,
		open: func(ctx context.Context) (*urls.Source, error) {
			return open(ctx, c.fetcherOrDefault(), c.baseURL)
		},
	}
}

// AttachmentFromFile makes an attachment of a file, dated with the times
// its status last changed (its creation time on Windows) and its content
// was last modified. The error comes from reading these dates.
func AttachmentFromFile(path string, o ...SourceOption) (*Attachment, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("open attachment: %w", err)
	}
	a := newAttachment(newSourceConfig(o), func(_ context.Context, _ Fetcher, baseURL string) (*urls.Source, error) {
		return urls.OpenPath(path, baseURL)
	})
	a.Created, a.Modified = changeTime(info), info.ModTime()
	return a, nil
}

// AttachmentFromURL makes an attachment of the resource at url.
func AttachmentFromURL(url string, o ...SourceOption) *Attachment {
	return newAttachment(newSourceConfig(o), func(ctx context.Context, f Fetcher, baseURL string) (*urls.Source, error) {
		return urls.OpenURL(ctx, internalFetcher(f), url, baseURL)
	})
}

// AttachmentFromReader makes an attachment of what r holds. A reader with a
// Name method, such as an opened *os.File, gives its name as the URL of the
// attachment. The attachment reads r when the document is written, and does
// not close it.
func AttachmentFromReader(r io.Reader, o ...SourceOption) *Attachment {
	return newAttachment(newSourceConfig(o), func(_ context.Context, _ Fetcher, baseURL string) (*urls.Source, error) {
		return urls.FromReader(r, readerName(r), baseURL), nil
	})
}

// AttachmentFromString makes an attachment holding s.
func AttachmentFromString(s string, o ...SourceOption) *Attachment {
	return AttachmentFromBytes([]byte(s), o...)
}

// AttachmentFromBytes makes an attachment holding b.
func AttachmentFromBytes(b []byte, o ...SourceOption) *Attachment {
	return newAttachment(newSourceConfig(o), func(_ context.Context, _ Fetcher, baseURL string) (*urls.Source, error) {
		return urls.FromBytes(b, baseURL), nil
	})
}

// AttachmentGuess makes an attachment of the resource at s when it starts
// with a scheme, and of the file at path s otherwise. Unlike
// AttachmentFromFile, it dates the attachment with the time it is made.
func AttachmentGuess(s string, o ...SourceOption) *Attachment {
	return newAttachment(newSourceConfig(o), func(ctx context.Context, f Fetcher, baseURL string) (*urls.Source, error) {
		return urls.Guess(ctx, internalFetcher(f), s, baseURL)
	})
}

// source opens the source of the attachment with ctx; the caller closes its
// body.
func (a *Attachment) source(ctx context.Context) (*urls.Source, error) {
	if a.open == nil {
		return nil, errors.New("attachment without a source: make it with one of the Attachment functions")
	}
	return a.open(ctx)
}

// changeTime returns the time the status of a file last changed, or its
// creation time on Windows, where file systems record no status change
// time. It falls back to the modification time when the system gives
// neither.
func changeTime(info fs.FileInfo) time.Time {
	sys := reflect.ValueOf(info.Sys())
	if sys.Kind() != reflect.Pointer || sys.IsNil() || sys.Elem().Kind() != reflect.Struct {
		return info.ModTime()
	}
	st := sys.Elem()
	// syscall.Stat_t names the field Ctimespec on BSD systems and Ctim
	// elsewhere; syscall.Win32FileAttributeData has CreationTime.
	for _, name := range []string{"Ctimespec", "Ctim"} {
		if field := st.FieldByName(name); field.IsValid() && field.CanAddr() {
			if ts, ok := field.Addr().Interface().(interface{ Unix() (int64, int64) }); ok {
				return time.Unix(ts.Unix())
			}
		}
	}
	if field := st.FieldByName("CreationTime"); field.IsValid() && field.CanAddr() {
		if ft, ok := field.Addr().Interface().(interface{ Nanoseconds() int64 }); ok {
			return time.Unix(0, ft.Nanoseconds())
		}
	}
	return info.ModTime()
}

// attachmentsOf converts attachments for the PDF writer.
func attachmentsOf(ctx context.Context, list []*Attachment) []pdf.Attachment {
	if len(list) == 0 {
		return nil
	}
	out := make([]pdf.Attachment, len(list))
	for i, a := range list {
		out[i] = pdf.Attachment{
			Open:         func() (*urls.Source, error) { return a.source(ctx) },
			Name:         a.Name,
			Description:  a.Description,
			Created:      a.Created,
			Modified:     a.Modified,
			Relationship: string(a.Relationship),
		}
	}
	return out
}
