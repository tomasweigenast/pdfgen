package main

import "testing"

// Underscores in a number are accepted only between digits, for integers and
// for floating-point values alike, like the scripting languages the options
// follow.
func TestUnderscoresInNumbers(t *testing.T) {
	for _, tt := range []struct {
		value string
		ok    bool
	}{
		{"1_0", true}, {"1_0.5_5", true}, {"1e1_0", true}, {" 1_000 ", true},
		{"1__0", false}, {"_1", false}, {"1_", false}, {"1_.5", false}, {"1._5", false}, {"1e_5", false},
		{"_", false}, {"-_1", false}, {"+1_0", true},
	} {
		if _, err := parseFloat(tt.value); (err == nil) != tt.ok {
			t.Errorf("parseFloat(%q): error %v, want ok = %v", tt.value, err, tt.ok)
		}
	}
	for _, tt := range []struct {
		value string
		ok    bool
	}{
		{"1_0", true}, {"1__0", false}, {"_1", false}, {"1_", false}, {"-_1", false}, {"+1_0", true}, {"--1", false},
	} {
		if _, err := parseInt(tt.value); (err == nil) != tt.ok {
			t.Errorf("parseInt(%q): error %v, want ok = %v", tt.value, err, tt.ok)
		}
	}
}

func TestZoomWithMisplacedUnderscoreIsAUsageError(t *testing.T) {
	for _, v := range []string{"1__5", "_2", "2_"} {
		if _, err := parseArgs([]string{"-z", v, "in", "out"}); err == nil {
			t.Errorf("-z %s was accepted", v)
		}
	}
}
