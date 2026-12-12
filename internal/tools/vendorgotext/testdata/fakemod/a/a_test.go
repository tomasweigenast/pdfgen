package a

import "testing"

func TestGreeting(t *testing.T) {
	if Greeting() != "WORLD" {
		t.Fatal(Greeting())
	}
}
