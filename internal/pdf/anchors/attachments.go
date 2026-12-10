package anchors

import (
	"context"
	"crypto/md5"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/matrix"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// Attachment is a file to embed in the PDF file.
type Attachment struct {
	// Open opens the content of the file; the caller closes its body. The
	// base URL of the source names the file when Name is empty.
	Open func() (*urls.Source, error)
	// Name is the file name of the attachment.
	Name string
	// Description describes the attachment.
	Description string
	// Created and Modified are the dates of the file.
	Created, Modified time.Time
	// Relationship is the relationship with the PDF file; empty takes the
	// next of the relationships given with the attachments.
	Relationship string
	// Spec is the file specification written for the attachment; it is
	// set by EmbedFiles and LinkedFiles.Attachments, and zero until then.
	Spec writer.Ref
}

// LinkedFiles remembers the files embedded for the attachment links of a
// document, so that a link split into several areas, or repeated on other
// pages, embeds its file once.
//
// It also counts the bytes of every file embedded with it, linked or not, to
// keep the memory held by a document bounded.
type LinkedFiles struct {
	// Logger receives the errors about the files of the writing; nil means
	// logging.Logger.
	Logger *slog.Logger

	specs map[string]*embedded
	used  int
}

// embedded is the file specification of an attachment, nil when the file
// could not be read.
type embedded struct {
	ref writer.Ref
}

// Attachments returns the files embedded for attachment links so far, each
// with an "Unspecified" relationship.
func (l *LinkedFiles) Attachments() []Attachment {
	var out []Attachment
	for _, spec := range l.specs {
		if spec != nil {
			out = append(out, Attachment{Relationship: "Unspecified", Spec: spec.ref})
		}
	}
	slices.SortFunc(out, func(a, b Attachment) int { return a.Spec.Num - b.Spec.Num })
	return out
}

// AssociateFiles records the relationship of each file with the PDF file,
// in the /AFRelationship of its file specification, and lists the
// specifications in the /AF array of the catalog (ISO 32000-2 §14.13), as
// PDF/A-3 requires. Files without a specification are ignored.
func AssociateFiles(file *writer.PDF, files []Attachment) {
	var list writer.Array
	for _, a := range files {
		spec, ok := file.Object(a.Spec)
		dict, isDict := spec.(*writer.Dict)
		if !ok || !isDict {
			continue
		}
		relationship := a.Relationship
		if relationship == "" {
			relationship = "Unspecified"
		}
		dict.Set("AFRelationship", writer.Name(relationship))
		list = append(list, a.Spec)
	}
	if len(list) == 0 {
		return
	}
	existing, _ := file.Catalog().Get("AF")
	old, _ := existing.(writer.Array)
	file.Catalog().Set("AF", append(old, list...))
}

// AddAnnotations adds to page a file attachment annotation for each link of
// kind attachment, embedding the linked file, fetched with fetcher, the
// first time files sees it. m maps CSS pixels of the page to PDF user space.
func AddAnnotations(file *writer.PDF, page *writer.Dict, links []Link, m matrix.Matrix,
	files *LinkedFiles, fetcher urls.Fetcher, compress bool) {
	for _, link := range links {
		if !link.Attachment {
			continue
		}
		spec, seen := files.specs[link.Target]
		if !seen {
			a := Attachment{
				Open: func() (*urls.Source, error) {
					return urls.OpenURL(context.Background(), fetcher, link.Target, "")
				},
				Created:  time.Now(),
				Modified: time.Now(),
			}
			if link.Box != nil {
				if el := link.Box.Base().Element; el != nil {
					a.Name = el.Get("download")
				}
			}
			if files.specs == nil {
				files.specs = map[string]*embedded{}
			}
			ref, _, ok := embedFile(file, files, a, compress)
			spec = nil
			if ok {
				spec = &embedded{ref: ref}
			}
			files.specs[link.Target] = spec
		}
		if spec == nil {
			continue
		}
		x1, y1 := m.TransformPoint(link.Rect[0], link.Rect[1])
		x2, y2 := m.TransformPoint(link.Rect[2], link.Rect[3])
		rect := writer.Array{writer.Real(x1), writer.Real(y1), writer.Real(x2), writer.Real(y2)}
		appearance := file.Add(&writer.Stream{Dict: writer.NewDict(
			"Type", writer.Name("XObject"),
			"Subtype", writer.Name("Form"),
			"BBox", rect,
		)})
		annot := file.Add(writer.NewDict(
			"Type", writer.Name("Annot"),
			"Rect", rect,
			"Subtype", writer.Name("FileAttachment"),
			"T", writer.Literal(nil),
			"FS", spec.ref,
			"AP", writer.NewDict("N", appearance),
			"AS", writer.Name("N"),
		))
		annots, _ := page.Get("Annots")
		list, _ := annots.(writer.Array)
		page.Set("Annots", append(list, annot))
	}
}

// EmbedFiles embeds the attachments of the document, linked by the head of
// the HTML source, followed by those of the options, in the EmbeddedFiles
// name tree of the catalog (ISO 32000-1 §7.11.4). The option attachments
// without a relationship take the next of relationships, then
// "Unspecified". It returns the attachments that could be embedded, with
// their relationship and file specification, which the PDF/A variants
// record with AssociateFiles.
func EmbedFiles(file *writer.PDF, files *LinkedFiles, linked []html.Attachment, attachments []Attachment,
	relationships []string, fetcher urls.Fetcher, compress bool) []Attachment {
	all := make([]Attachment, 0, len(linked)+len(attachments))
	for _, l := range linked {
		l := l
		now := time.Now()
		all = append(all, Attachment{
			Open: func() (*urls.Source, error) {
				return urls.OpenURL(context.Background(), fetcher, l.URL, "")
			},
			Description:  l.Description,
			Created:      now,
			Modified:     now,
			Relationship: "Unspecified",
		})
	}
	for _, a := range attachments {
		if a.Relationship == "" {
			a.Relationship = "Unspecified"
			if len(relationships) > 0 {
				a.Relationship, relationships = relationships[0], relationships[1:]
			}
		}
		all = append(all, a)
	}

	type entry struct {
		name string
		ref  writer.Ref
	}
	var entries []entry
	embeddedFiles := all[:0:0]
	for _, a := range all {
		ref, name, ok := embedFile(file, files, a, compress)
		if !ok {
			continue
		}
		a.Spec = ref
		embeddedFiles = append(embeddedFiles, a)
		entries = append(entries, entry{name, ref})
	}
	if len(entries) > 0 {
		// Name trees are sorted by key, and the key is the /F string.
		slices.SortStableFunc(entries, func(a, b entry) int { return strings.Compare(a.name, b.name) })
		names := make(writer.Array, 0, 2*len(entries))
		for _, e := range entries {
			names = append(names, writer.Literal([]byte(e.name)), e.ref)
		}
		tree := file.Add(writer.NewDict("Names", names))
		existing, _ := file.Catalog().Get("Names")
		dict, ok := existing.(*writer.Dict)
		if !ok {
			dict = writer.NewDict()
			file.Catalog().Set("Names", dict)
		}
		dict.Set("EmbeddedFiles", tree)
	}
	return embeddedFiles
}

// maxAttachmentSize is the size above which an attachment is not embedded.
// A file is held in memory, and again when compressed, so the limit bounds
// the memory a source can take.
var maxAttachmentSize = 256 << 20

// maxTotalAttachmentSize is the size of all the embedded files of a
// document together above which no more files are embedded.
var maxTotalAttachmentSize = 1 << 30

// embedFile writes the file specification of a, with the stream of the
// file, and returns its reference and file name. ok is false, after
// logging the reason, when the file cannot be read.
func embedFile(file *writer.PDF, files *LinkedFiles, a Attachment, compress bool) (ref writer.Ref, name string, ok bool) {
	if a.Open == nil {
		logging.Errorf(files.Logger, "Failed to load attachment: no source")
		return writer.Ref{}, "", false
	}
	src, err := a.Open()
	if err != nil {
		logging.Errorf(files.Logger, "Failed to load attachment: %v", err)
		return writer.Ref{}, "", false
	}
	limit := min(maxAttachmentSize, maxTotalAttachmentSize-files.used)
	data, err := io.ReadAll(io.LimitReader(src.Body, int64(limit)+1))
	src.Body.Close()
	if err == nil && len(data) > limit {
		err = fmt.Errorf("attachment is larger than the %d bytes left for the attachments", limit)
	}
	if err == nil {
		files.used += len(data)
	}
	if err != nil {
		logging.Errorf(files.Logger, "Failed to load attachment: %v", err)
		return writer.Ref{}, "", false
	}
	sum := md5.Sum(data)

	name = fileName(a, src)
	mimeType := src.MIMEType
	if mimeType == "" {
		mimeType = guessMIMEType(name)
	}
	stream := file.Add(&writer.Stream{
		Dict: writer.NewDict(
			"Type", writer.Name("EmbeddedFile"),
			"Subtype", writer.Name(mimeType),
			"Params", writer.NewDict(
				"CheckSum", writer.Hex(sum[:]),
				"Size", len(data),
				"CreationDate", writer.Literal([]byte(a.Created.UTC().Format("D:20060102150405Z"))),
				"ModDate", writer.Literal([]byte(a.Modified.UTC().Format("D:20060102150405Z"))),
			),
		),
		Data: data,
	})
	ref = file.Add(writer.NewDict(
		"Type", writer.Name("Filespec"),
		"F", writer.Literal([]byte(name)),
		"UF", writer.Text(name),
		"EF", writer.NewDict("F", stream),
		"Desc", writer.Text(a.Description),
	))
	return ref, name, true
}

// fileName returns the name of the attachment: the given one, the last
// segment of the path of its URL, or "attachment.bin". Whatever its origin,
// the name is cleaned by safeFileName.
func fileName(a Attachment, src *urls.Source) string {
	name := a.Name
	if name == "" && src.BaseURL != "" && !strings.HasPrefix(src.BaseURL, "data:") {
		if u, err := url.Parse(src.BaseURL); err == nil && u.Path != "" {
			if base := path.Base(u.Path); base != "/" && base != "." {
				name = base
			}
		}
	}
	return safeFileName(name)
}

// fallbackFileName names the attachments that have no usable name.
const fallbackFileName = "attachment.bin"

// safeFileName returns the last segment of name, taking both "/" and "\" as
// separators, without a drive letter, control characters or invalid UTF-8,
// which are the ways a file name can reach outside the directory a reader
// extracts the file to (ISO 32000-1 §7.11.2 leaves the interpretation of the
// string to the reader). It returns "attachment.bin" when nothing usable is
// left.
func safeFileName(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	if len(name) >= 2 && name[1] == ':' && ('a' <= name[0]|0x20 && name[0]|0x20 <= 'z') {
		name = name[2:]
	}
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return -1
		}
		return r
	}, strings.ToValidUTF8(name, "\ufffd")))
	if name == "" || name == "." || name == ".." {
		return fallbackFileName
	}
	return name
}

// mimeTypes holds the types the standard library of the platform may not
// know, so that the type of a name is the same everywhere.
var mimeTypes = map[string]string{
	".txt": "text/plain", ".csv": "text/csv", ".xml": "text/xml", ".md": "text/markdown",
	".json": "application/json", ".pdf": "application/pdf", ".zip": "application/zip",
	".css": "text/css", ".js": "text/javascript", ".htm": "text/html", ".html": "text/html",
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif",
	".svg": "image/svg+xml", ".webp": "image/webp", ".bmp": "image/bmp",
	".tar": "application/x-tar", ".gz": "application/gzip", ".rtf": "application/rtf",
	".doc": "application/msword", ".xls": "application/vnd.ms-excel",
	".ppt": "application/vnd.ms-powerpoint", ".mp3": "audio/mpeg", ".mp4": "video/mp4",
}

func guessMIMEType(name string) string {
	ext := strings.ToLower(path.Ext(name))
	if t, ok := mimeTypes[ext]; ok {
		return t
	}
	if t := mime.TypeByExtension(ext); t != "" {
		t, _, _ = strings.Cut(t, ";")
		return t
	}
	return "application/octet-stream"
}
