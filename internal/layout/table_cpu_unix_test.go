//go:build unix

package layout_test

import (
	"fmt"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

// cpuTime returns the processor time that the process has used.
func cpuTime(t testing.TB) time.Duration {
	t.Helper()
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		t.Skipf("no processor time: %v", err)
	}
	return time.Duration(usage.Utime.Nano() + usage.Stime.Nano())
}

// Every cell that spans columns is looked at once for every column and row
// when the percentages of the columns are worked out, so the cost grew with
// the product of the distinct spans, the columns and the rows. This 75 kB
// document with 700 spans, 1000 columns and 2500 rows used more than 10 s.
func TestTableManySpansIsNotCubic(t *testing.T) {
	if raceEnabled || testing.Short() {
		t.Skip("the limit is for a build without the race detector")
	}
	var b strings.Builder
	b.WriteString("<table>")
	for span := 2; span <= 700; span++ {
		fmt.Fprintf(&b, "<tr><td colspan=%d>x</td></tr>", span)
	}
	for range 2000 {
		b.WriteString("<tr><td>y</td></tr>")
	}
	b.WriteString("</table>")
	source := b.String()

	start := cpuTime(t)
	boxtest.RenderPages(t, source)
	if used := cpuTime(t) - start; used > 4*time.Second {
		t.Errorf("layout used %v of processor time, want less than 4s", used)
	}
}
