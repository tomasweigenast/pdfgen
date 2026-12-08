package metadata

import (
	"reflect"
	"slices"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

func TestW3CDateToPDF(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"2011", "D:2011"},
		{"2011-04", "D:201104"},
		{"2011-04-21", "D:20110421"},
		{"2011-04-21T23:00Z", "D:20110421230000Z"},
		{"2011-04-21T23:00:05Z", "D:20110421230005Z"},
		{"2011-04-21T23:00:05.25Z", "D:20110421230005Z"},
		{"2013-07-21T23:46+01:00", "D:20130721234600+01'00"},
		{"2013-07-21T23:46:10-05:30", "D:20130721234610-05'30"},
		{" 2011-04-21 ", "D:20110421"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			got, ok := w3cDateToPDF(nil, &tt.in, "created")
			if !ok || got != tt.want {
				t.Errorf("w3cDateToPDF(nil, %q) = %q, %v; want %q", tt.in, got, ok, tt.want)
			}
		})
	}
}

func TestW3CDateToPDFRejectsInvalidDates(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	bad := "yesterday"
	if got, ok := w3cDateToPDF(nil, &bad, "created"); ok {
		t.Errorf("w3cDateToPDF(nil, %q) = %q, want failure", bad, got)
	}
	if got := logs.Warnings(); len(got) != 1 {
		t.Errorf("logged %q, want one warning", got)
	}
	if _, ok := w3cDateToPDF(nil, nil, "created"); ok {
		t.Error("a missing date is not a date")
	}
}

func TestCustomInfoKeepsDocumentOrderAndASCIIAlphanumerics(t *testing.T) {
	m := metadataOf(t, `<meta name=zeta content=1><meta name=a.b/céd0 content=2>`+
		`<meta name=é content=3><meta name=Alpha content=4><meta name=zeta content=5>`)
	info := writer.NewDict()
	SetCustomInfo(info, m)
	want := []writer.Name{"zeta", "abcd0", "alpha"}
	if got := info.Keys(); !slices.Equal(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
	if v, _ := info.Get("zeta"); !reflect.DeepEqual(v, writer.Text("1")) {
		t.Errorf("/zeta = %v, want the first content", v)
	}
}
