// Package c is only needed by the tests.
package c

import "example.com/source/a"

// Value returns a value.
func Value() string { return a.Greeting() }
