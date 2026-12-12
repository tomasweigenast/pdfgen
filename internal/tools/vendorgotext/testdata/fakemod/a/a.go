// Copyright 2026 The fake authors. Authorship header kept by the copy.

// Package a is part of the fake module.
package a

import (
	"strings"

	"example.com/source/b"
)

//go:generate go run ../tools

// Greeting returns a greeting.
func Greeting() string {
	return strings.ToUpper(b.Name())
}
