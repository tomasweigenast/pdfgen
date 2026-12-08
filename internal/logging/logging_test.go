package logging

import (
	"log/slog"
	"slices"
	"testing"
)

func TestCaptureRecordsWarningsAndRestores(t *testing.T) {
	c := StartCapture()
	Warnf(nil, "ignored %s", "declaration")
	Errorf(nil, "failed: %d", 3)
	Logger.Info("note")
	Logger.Debug("dropped")
	Progressf("step %d", 1)
	c.Close()

	if got, want := c.Warnings(), []string{"ignored declaration", "failed: 3"}; !slices.Equal(got, want) {
		t.Errorf("Warnings() = %q, want %q", got, want)
	}
	if got, want := c.Messages(), []string{"ignored declaration", "failed: 3", "note"}; !slices.Equal(got, want) {
		t.Errorf("Messages() = %q, want %q", got, want)
	}

	wantLines := []string{"WARNING: ignored declaration", "ERROR: failed: 3", "INFO: note"}
	if got := c.Lines(); !slices.Equal(got, wantLines) {
		t.Errorf("Lines() = %q, want %q", got, wantLines)
	}

	// Entries logged after Close must not reach the capture.
	Warnf(nil, "after close")
	if n := len(c.Records()); n != 3 {
		t.Errorf("records after close = %d, want 3", n)
	}
}

func TestCaptureSeesDerivedLoggers(t *testing.T) {
	c := StartCapture()
	defer c.Close()
	Logger.With("key", "value").WithGroup("g").Warn("derived")
	if got := c.Warnings(); !slices.Equal(got, []string{"derived"}) {
		t.Errorf("Warnings() = %q", got)
	}
}

func TestCaptureLevelCollectsDebugEntries(t *testing.T) {
	c := StartCaptureLevel(slog.LevelDebug)
	Debugf(nil, "details %d", 1)
	Warnf(nil, "careful")
	c.Close()

	want := []string{"DEBUG: details 1", "WARNING: careful"}
	if got := c.Lines(); !slices.Equal(got, want) {
		t.Errorf("Lines() = %q, want %q", got, want)
	}

	c = StartCapture()
	Debugf(nil, "dropped")
	c.Close()
	if got := c.Messages(); len(got) != 0 {
		t.Errorf("default capture kept debug entries: %q", got)
	}
}

func TestWarnfWritesOnTheGivenLoggerOnly(t *testing.T) {
	c := StartCapture()
	defer c.Close()
	own := &Capture{level: slog.LevelDebug}
	l := slog.New(&captureHandler{c: own})
	Warnf(l, "own %d", 1)
	Errorf(l, "own %d", 2)
	Debugf(l, "own %d", 3)
	if got := c.Messages(); len(got) != 0 {
		t.Errorf("Logger received %q", got)
	}
	want := []string{"WARNING: own 1", "ERROR: own 2", "DEBUG: own 3"}
	if got := own.Lines(); !slices.Equal(got, want) {
		t.Errorf("Lines() = %q, want %q", got, want)
	}
	if Or(nil) != Logger || Or(l) != l {
		t.Error("Or does not fall back to Logger only for nil")
	}
}
