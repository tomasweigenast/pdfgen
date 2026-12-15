package pdfgen_test

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/build"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

var updateAPI = flag.Bool("update-api", false, "rewrite the golden files of the exported API")

// The exported API of every public package is written, from its type
// information, to a golden file under testdata/api. A change to what users can
// depend on shows up as a change to these files. Run
//
//	go test -run TestExportedAPI -update-api .
//
// to rewrite them after an intended change.
//
// The text is built from go/types, not from the output of go doc, so that it
// does not depend on the formatting of a Go version. Types that a package
// re-exports as aliases of internal types are listed with their fields and
// methods, since those are part of what users call.
func TestExportedAPI(t *testing.T) {
	if testing.Short() {
		t.Skip("type-checks the packages from source")
	}
	packages := []string{
		"github.com/tomasweigenast/pdfgen",
		"github.com/tomasweigenast/pdfgen/pdfwriter",
		"github.com/tomasweigenast/pdfgen/seadict",
	}
	for _, path := range packages {
		t.Run(path, func(t *testing.T) {
			got := exportedAPI(t, path)
			golden := filepath.Join("testdata", "api", strings.ReplaceAll(strings.TrimPrefix(path, "github.com/tomasweigenast/"), "/", "_")+".golden")
			if *updateAPI {
				if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("%v: run go test -run TestExportedAPI -update-api .", err)
			}
			// A checkout with core.autocrlf has CRLF line ends.
			want = bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))
			if string(want) != got {
				t.Errorf("the exported API of %s changed:\n%s\nIf this is intended, run go test -run TestExportedAPI -update-api .", path, lineDiff(string(want), got))
			}
		})
	}
}

// exportedAPI describes the exported identifiers of the package at path.
func exportedAPI(t *testing.T, path string) string {
	t.Helper()
	dir := strings.TrimPrefix(strings.TrimPrefix(path, "github.com/tomasweigenast/pdfgen"), "/")
	if dir == "" {
		dir = "."
	}
	fset := token.NewFileSet()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, e := range entries {
		name := e.Name()
		// Files that the build ignores, such as generators, are not API.
		if ok, _ := build.Default.MatchFile(dir, name); !ok || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil)}
	pkg, err := conf.Check(path, fset, files, nil)
	if err != nil {
		t.Fatal(err)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "package %s // %s\n", pkg.Name(), path)
	qualifier := func(p *types.Package) string {
		if p == pkg {
			return ""
		}
		// The path, not the name: several packages are called writer.
		return strings.TrimPrefix(p.Path(), "github.com/tomasweigenast/pdfgen/")
	}
	scope := pkg.Scope()
	for _, name := range scope.Names() {
		obj := scope.Lookup(name)
		if !obj.Exported() {
			continue
		}
		switch obj := obj.(type) {
		case *types.Const:
			fmt.Fprintf(&b, "\nconst %s %s = %s\n", name, types.TypeString(obj.Type(), qualifier), constant.Val(obj.Val()))
		case *types.Var:
			fmt.Fprintf(&b, "\nvar %s %s\n", name, types.TypeString(obj.Type(), qualifier))
		case *types.Func:
			fmt.Fprintf(&b, "\nfunc %s%s\n", name, signature(obj.Type().(*types.Signature), qualifier))
		case *types.TypeName:
			describeType(&b, obj, qualifier)
		}
	}
	return b.String()
}

// signature returns the parameters and results of sig, without "func".
func signature(sig *types.Signature, q types.Qualifier) string {
	return strings.TrimPrefix(types.TypeString(sig, q), "func")
}

func describeType(b *strings.Builder, obj *types.TypeName, q types.Qualifier) {
	name := obj.Name()
	typ := obj.Type()
	if obj.IsAlias() {
		fmt.Fprintf(b, "\ntype %s = %s\n", name, types.TypeString(types.Unalias(typ), q))
	} else {
		fmt.Fprintf(b, "\ntype %s %s\n", name, kindOf(typ.Underlying(), q))
	}
	if _, isInterface := typ.Underlying().(*types.Interface); !isInterface && types.Comparable(typ) {
		// Comparable types work as map keys and with ==; a field that makes
		// them incomparable is a breaking change.
		b.WriteString("  comparable\n")
	}
	switch u := typ.Underlying().(type) {
	case *types.Struct:
		for i := range u.NumFields() {
			f := u.Field(i)
			if !f.Exported() {
				continue
			}
			embedded := ""
			if f.Embedded() {
				embedded = " (embedded)"
			}
			fmt.Fprintf(b, "  field %s %s%s\n", f.Name(), types.TypeString(f.Type(), q), embedded)
		}
	case *types.Interface:
		sealed := false
		for i := range u.NumMethods() {
			if m := u.Method(i); m.Exported() {
				fmt.Fprintf(b, "  method %s%s\n", m.Name(), signature(m.Type().(*types.Signature), q))
			} else {
				sealed = true
			}
		}
		if sealed {
			// Only this package can implement it: adding a method is
			// not breaking, but removing the unexported one is.
			b.WriteString("  sealed (has unexported methods)\n")
		}
	}
	// Methods, with a pointer receiver where the method needs one.
	if _, isInterface := typ.Underlying().(*types.Interface); isInterface {
		return
	}
	if named, ok := types.Unalias(typ).(*types.Named); ok {
		typ = named
	}
	var lines []string
	set := types.NewMethodSet(types.NewPointer(typ))
	valueSet := types.NewMethodSet(typ)
	for i := range set.Len() {
		sel := set.At(i)
		m := sel.Obj().(*types.Func)
		if !m.Exported() {
			continue
		}
		recv := "*"
		if valueSet.Lookup(m.Pkg(), m.Name()) != nil {
			recv = ""
		}
		lines = append(lines, fmt.Sprintf("  method (%s%s) %s%s\n", recv, name, m.Name(), signature(m.Type().(*types.Signature), q)))
	}
	sort.Strings(lines)
	for _, l := range lines {
		b.WriteString(l)
	}
}

// kindOf describes the underlying type of a defined type in a line.
func kindOf(u types.Type, q types.Qualifier) string {
	switch u := u.(type) {
	case *types.Struct:
		return "struct"
	case *types.Interface:
		return "interface"
	default:
		return types.TypeString(u, q)
	}
}

// lineDiff lists the lines that only one of the texts has.
func lineDiff(want, got string) string {
	count := map[string]int{}
	for _, l := range strings.Split(want, "\n") {
		count[l]++
	}
	for _, l := range strings.Split(got, "\n") {
		count[l]--
	}
	var out []string
	for _, l := range strings.Split(want, "\n") {
		if count[l] > 0 {
			out = append(out, "- "+l)
			count[l]--
		}
	}
	for _, l := range strings.Split(got, "\n") {
		if count[l] < 0 {
			out = append(out, "+ "+l)
			count[l]++
		}
	}
	return strings.Join(out, "\n")
}
