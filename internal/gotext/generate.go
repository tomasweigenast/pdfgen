// Package gotext holds pdfgen's copy of the go-text/typesetting packages it
// uses (https://github.com/go-text/typesetting), with their import paths
// moved under this directory.
//
// The packages are generated: manifest.json pins the source module (version,
// full commit and go.sum hash) and lists the packages, license files and
// patches; patches/NNNN-description.patch are unified diffs against the
// generated files, applied in the listed order. VENDOR.md records the result.
// To change the copy, edit the manifest or add a patch and run
//
//	go generate ./internal/gotext
//
// CI fails when the installed copy differs from a fresh generation
// (go run ./internal/tools/vendorgotext -dir internal/gotext -check).
package gotext

//go:generate go run github.com/tomasweigenast/pdfgen/internal/tools/vendorgotext -dir .
