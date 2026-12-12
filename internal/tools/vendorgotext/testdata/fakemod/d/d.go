// Copyright 2026 The fake authors. Authorship header kept by the copy.

// Package d imports the module root.
package d

import (
	"example.com/source"
	sub "example.com/source/a"
)

// Use returns the module identity.
func Use() string { return source.Version + sub.Greeting() }
