package layout

import (
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// leaderCopies counts the copies of the leader text "." in a laid-out
// document.
func leaderCopies(pages []*boxes.PageBox) int {
	n := 0
	for _, page := range pages {
		for d := range boxes.Descendants(page, false) {
			if text, ok := d.(*boxes.TextBox); ok && text.Text == "." {
				n++
			}
		}
	}
	return n
}

func TestLeaderInHugeLineIsTruncated(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	pages := paginate(t, `
		<style>
			p { width: calc(333px * 1e9); font: 10px/1 testfont; margin: 0 }
			p::after { content: leader('.') }
		</style>
		<p>a</p>`)
	if got := leaderCopies(pages); got != maxLeaderRepetitions {
		t.Errorf("leader copies = %d, want %d", got, maxLeaderRepetitions)
	}
	if !strings.Contains(strings.Join(logs.Warnings(), "\n"), "Leader truncated") {
		t.Errorf("no warning about the truncated leader: %q", logs.Warnings())
	}
}

func TestLeadersShareABudgetPerPass(t *testing.T) {
	testutil.CaptureLogs(t)
	limit := 1 << 18
	if raceEnabled {
		limit = 1 << 15
	}
	n := limit/maxLeaderRepetitions + 4
	pages, err := paginateWithin(t, time.Minute, `
		<style>
			p { width: calc(333px * 1e9); font: 10px/1 testfont; margin: 0 }
			p::after { content: leader('.') }
		</style>`+strings.Repeat("<p></p>", n), func(ctx *Context) { ctx.leaderCopiesLimit = limit })
	if err != nil {
		t.Fatalf("layout: %v", err)
	}
	if got := leaderCopies(pages); got != limit {
		t.Errorf("leader copies = %d, want %d", got, limit)
	}
}

func TestLeaderBehindWideContentSkipsAhead(t *testing.T) {
	noLogs(t)
	// The line is 1e9 px wide (just under the largest computed length), but
	// the leader only has the 100 px that the inline block leaves: filling
	// it must not walk the whole line.
	pages := paginate(t, `
		<style>
			@page { size: 1000px }
			p { width: 1000000000px; font: 10px/1 testfont; margin: 0 }
			span::before { content: leader('.') }
			b { display: inline-block; width: calc(1000000000px - 100px) }
		</style>
		<p><span></span><b></b></p>`)
	if got := leaderCopies(pages); got < 9 || got > 10 {
		t.Errorf("leader copies = %d, want 9 or 10", got)
	}
}

func TestLeaderInInfiniteLineIsDropped(t *testing.T) {
	testutil.CaptureLogs(t)
	pages := paginate(t, `
		<style>
			p { width: calc(1e308px * 10); font: 10px/1 testfont; margin: 0 }
			p::after { content: leader('.') }
		</style>
		<p>a</p>`)
	if got := leaderCopies(pages); got > maxLeaderRepetitions {
		t.Errorf("leader copies = %d, want at most %d", got, maxLeaderRepetitions)
	}
}
