package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

func TestUsageErrorsExitWithStatusTwo(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "in.html", page)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no arguments", nil, "the following arguments are required: input, output"},
		{"no output", []string{in}, "the following arguments are required: output"},
		{"too many arguments", []string{in, "a.pdf", "b.pdf"}, "unrecognized arguments: b.pdf"},
		{"unknown option", []string{"--no-such-option", in, "-"}, "unrecognized arguments: --no-such-option"},
		{"unknown short option", []string{"-x", in, "-"}, "unrecognized arguments: -x"},
		{"long option with one dash", []string{"-stylesheet", "a.css", in, "-"}, "unrecognized arguments: -"},
		{"malformed integer", []string{"-j", "abc", in, "-"}, "argument -j/--jpeg-quality: invalid int value: 'abc'"},
		{"decimal integer", []string{"--dpi=1.5", in, "-"}, "argument -D/--dpi: invalid int value: '1.5'"},
		{"malformed timeout", []string{"-t", "x", in, "-"}, "argument -t/--timeout: invalid int value: 'x'"},
		{"malformed zoom", []string{"-z", "big", in, "-"}, "argument -z/--zoom: invalid float value: 'big'"},
		{"zoom nan", []string{"-z", "nan", in, "-"}, "argument -z/--zoom: invalid float value: 'nan'"},
		{"zoom inf", []string{"-z", "inf", in, "-"}, "argument -z/--zoom: invalid float value: 'inf'"},
		{"zoom -infinity", []string{"--zoom=-infinity", in, "-"}, "argument -z/--zoom: invalid float value: '-infinity'"},
		{"zoom too large", []string{"-z", "1e300", in, "-"}, "argument -z/--zoom: value out of range: '1e300'"},
		{"zoom too small", []string{"-z", "1e-300", in, "-"}, "argument -z/--zoom: value out of range: '1e-300'"},
		{"negative zoom too small", []string{"--zoom=-1e-300", in, "-"}, "argument -z/--zoom: value out of range: '-1e-300'"},
		{"missing value", []string{in, "-", "-s"}, "argument -s/--stylesheet: expected one argument"},
		{"option as value", []string{"-s", "--pdf-forms", in, "-"}, "argument -s/--stylesheet: expected one argument"},
		{"terminator as value", []string{in, "-", "-s", "--"}, "argument -s/--stylesheet: expected one argument"},
		{"value for a switch", []string{"--pdf-forms=x", in, "-"}, "argument --pdf-forms: ignored explicit argument 'x'"},
		{"value for a short switch", []string{"-p=x", in, "-"}, "argument -p/--presentational-hints: ignored explicit argument 'x'"},
		{"unknown short option in a group", []string{"-pX", in, "-"}, "unrecognized arguments: -X"},
		{"invalid variant", []string{"--pdf-variant", "x", in, "-"},
			"argument --pdf-variant: invalid choice: 'x' (choose from 'pdf/a-1b', 'pdf/a-2b', 'pdf/a-3b', " +
				"'pdf/a-2u', 'pdf/a-3u', 'pdf/a-4u', 'pdf/a-1a', 'pdf/a-2a', 'pdf/a-3a', 'pdf/a-4e', 'pdf/a-4f', " +
				"'pdf/ua-1', 'pdf/ua-2', 'pdf/x-1a', 'pdf/x-3', 'pdf/x-4', 'pdf/x-5g', 'debug')"},
		{"value error before the missing arguments", []string{"-j", "x"}, "argument -j/--jpeg-quality: invalid int value: 'x'"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := runCmd(t, "", tt.args...)
			if res.exit != 2 {
				t.Errorf("exit status = %d, want 2", res.exit)
			}
			if !bytes.HasPrefix(res.stderr, []byte("usage: pdfgen [")) {
				t.Errorf("stderr does not start with the usage: %q", res.stderr)
			}
			if want := "\npdfgen: error: " + tt.want; !bytes.Contains(res.stderr, []byte(want)) {
				t.Errorf("stderr has no %q: %q", want, res.stderr)
			}
			if len(res.stdout) != 0 {
				t.Errorf("wrote %d bytes to standard output", len(res.stdout))
			}
		})
	}
}

func TestHelpAfterAMistakeIsStillAMistake(t *testing.T) {
	// The options are read in order: the help stops the reading, but only if
	// nothing before it was wrong.
	if res := runCmd(t, "", "-h", "-j", "x"); res.exit != 0 {
		t.Errorf("-h first: exit %d, stderr %q", res.exit, res.stderr)
	}
	if res := runCmd(t, "", "-j", "x", "-h"); res.exit != 2 {
		t.Errorf("-h last: exit %d, stderr %q", res.exit, res.stderr)
	}
}

func TestAmbiguousAbbreviationIsAnError(t *testing.T) {
	res := runCmd(t, "", "--pdf", "a.html", "o.pdf")
	want := "pdfgen: error: ambiguous option: --pdf could match --pdf-identifier, --pdf-variant, --pdf-version, --pdf-forms, --pdf-tags\n"
	if res.exit != 2 || !bytes.HasSuffix(res.stderr, []byte(want)) {
		t.Errorf("exit %d, stderr %q", res.exit, res.stderr)
	}
	res = runCmd(t, "", "--ver", "a.html", "o.pdf")
	want = "pdfgen: error: ambiguous option: --ver could match --version, --verbose\n"
	if res.exit != 2 || !bytes.HasSuffix(res.stderr, []byte(want)) {
		t.Errorf("exit %d, stderr %q", res.exit, res.stderr)
	}
	// The whole word is reported, with its value.
	res = runCmd(t, "", "--pdf=x", "a.html", "o.pdf")
	if res.exit != 2 || !bytes.Contains(res.stderr, []byte("ambiguous option: --pdf=x could match")) {
		t.Errorf("exit %d, stderr %q", res.exit, res.stderr)
	}
	// Ambiguity is found whatever the position of the word.
	res = runCmd(t, "", "-s", "x.css", "a.html", "o.pdf", "--pdf")
	if res.exit != 2 || !bytes.Contains(res.stderr, []byte("ambiguous option")) {
		t.Errorf("exit %d, stderr %q", res.exit, res.stderr)
	}
}

func TestUniqueAbbreviationIsAccepted(t *testing.T) {
	// --uncompressed is a prefix of one option only; --pdf-v is not (version
	// and variant) but --pdf-vers is.
	res := runCmd(t, page, "--uncompressed", "--pdf-vers=1.4", "-", "-")
	if res.exit != 0 {
		t.Fatalf("exit %d, stderr %q", res.exit, res.stderr)
	}
	if !bytes.Contains(res.stdout, []byte("%PDF-1.4")) || bytes.Contains(res.stdout, []byte("/FlateDecode")) {
		t.Errorf("the options were not applied: %.20q", res.stdout)
	}
	if res := runCmd(t, page, "--pdf-v", "-", "-"); res.exit != 2 {
		t.Errorf("--pdf-v: exit %d", res.exit)
	}
}

func TestAttachedShortOptionValue(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "size.css", `@page { size: 60px 30px; margin: 0 }`)
	tests := []struct {
		name string
		args []string
		box  []byte
	}{
		{"zoom value attached", []string{"-z2"}, mediaBox("120", "60")},
		{"zoom value after =", []string{"-z=2"}, mediaBox("120", "60")},
		{"stylesheet attached", []string{"-ssize.css"}, mediaBox("45", "22.5")},
		{"switch before an attached value", []string{"-pz2"}, mediaBox("120", "60")},
		{"grouped switches", []string{"-pv", "-z", "2"}, mediaBox("120", "60")},
		{"negative number as a value", []string{"-z", "-0"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(tt.args, "--uncompressed-pdf", "-", "-")
			doc := page
			if strings.Contains(tt.name, "stylesheet") {
				doc = "<div>" // the stylesheet sets the size of the page
			}
			res := runIn(t, dir, nil, doc, args...)
			if tt.box == nil {
				return
			}
			if res.exit != 0 {
				t.Fatalf("exit %d, stderr %q", res.exit, res.stderr)
			}
			if !bytes.Contains(res.stdout, tt.box) {
				t.Errorf("PDF has no %s", tt.box)
			}
		})
	}
	t.Run("JPEG quality", func(t *testing.T) {
		for _, a := range [][]string{{"-j10"}, {"-j=10"}, {"-j", "10"}, {"--jpeg-quality=10"}, {"--jpeg", "10"}, {"-j-5"}} {
			args := append(a, "-", "-")
			if res := runCmd(t, "<div>", args...); res.exit != 0 {
				t.Errorf("%v: exit %d, stderr %q", a, res.exit, res.stderr)
			}
		}
	})
}

func TestGroupedShortOptionsApplyEveryOption(t *testing.T) {
	// -qp: quiet hides the warning, so a verbose-like group would not.
	const doc = `<style>@page { size: 50px; margin: 0 }</style><img src="missing.png">`
	dir := t.TempDir()
	if res := runCmd(t, doc, "-u", dir+"/", "-", "-"); len(res.stderr) == 0 {
		t.Fatal("the document does not warn")
	}
	res := runCmd(t, doc, "-qp", "-u", dir+"/", "-", "-")
	if res.exit != 0 || len(res.stderr) != 0 {
		t.Errorf("exit %d, stderr %q", res.exit, res.stderr)
	}
	// An option with a value ends the group.
	res = runCmd(t, doc, "-pu"+dir+"/", "-q", "-", "-")
	if res.exit != 0 || len(res.stderr) != 0 {
		t.Errorf("exit %d, stderr %q", res.exit, res.stderr)
	}
}

func TestHTTPHeaderWithoutColonIsAnError(t *testing.T) {
	res := runCmd(t, page, "--http-header", "foo", "-", "-")
	if res.exit != 1 {
		t.Errorf("exit status = %d, want 1", res.exit)
	}
	if want := "pdfgen: \":\" needed to separate HTTP header and value\n"; string(res.stderr) != want {
		t.Errorf("stderr = %q, want %q", res.stderr, want)
	}
	if len(res.stdout) != 0 {
		t.Errorf("wrote %d bytes to standard output", len(res.stdout))
	}
	// Every header is checked, not only the first.
	res = runCmd(t, page, "--http-header", "a:b", "--http-header", "foo", "-", "-")
	if res.exit != 1 {
		t.Errorf("second header: exit status = %d, want 1", res.exit)
	}
}

func TestStandardInputBaseURLIsTheCurrentDirectory(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "style.css", `@page { size: 60px 30px; margin: 0 }`)
	const doc = `<link rel="stylesheet" href="style.css">`
	res := mustRun(t, dir, doc, "--uncompressed-pdf", "-", "-")
	if len(res.stderr) != 0 || !bytes.Contains(res.stdout, mediaBox("45", "22.5")) {
		t.Errorf("the stylesheet of the current directory was not used: stderr %q", res.stderr)
	}
	// A file input resolves against the file, not the directory.
	sub := filepath.Join(dir, "sub")
	writeFile(t, sub, "in.html", doc)
	res = runIn(t, dir, nil, "", "--uncompressed-pdf", filepath.Join("sub", "in.html"), "-")
	if bytes.Contains(res.stdout, mediaBox("45", "22.5")) {
		t.Error("a file input used the current directory as its base")
	}
}

func TestEmptyBaseURLMeansNoBase(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "style.css", `@page { size: 60px 30px; margin: 0 }`)
	res := runIn(t, dir, nil, `<link rel="stylesheet" href="style.css">`, "--base-url=", "--uncompressed-pdf", "-", "-")
	if res.exit != 0 {
		t.Fatalf("exit %d, stderr %q", res.exit, res.stderr)
	}
	if bytes.Contains(res.stdout, mediaBox("45", "22.5")) {
		t.Error("the stylesheet was loaded without a base URL")
	}
	if lines := stderrLines(res); len(lines) != 1 || !strings.HasPrefix(lines[0], "ERROR: Relative URI reference without a base URI") {
		t.Errorf("stderr = %q", res.stderr)
	}
}

func TestCacheFolderIsCleaned(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "in.html", `<style>@page { size: 20px }</style><img src="data:image/gif;base64,R0lGODlhAQABAIAAAAUEBAAAACwAAAAAAQABAAACAkQBADs=">`)
	keep := writeFile(t, dir, "keep.txt", "mine")
	for _, folder := range []string{dir, filepath.Join(dir, "new", "cache")} {
		mustRun(t, dir, "", "-c", folder, "in.html", "out.pdf")
		if _, err := os.Stat(keep); err != nil {
			t.Errorf("-c %s removed a file that is not the cache's: %v", folder, err)
		}
		entries, err := os.ReadDir(folder)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			t.Fatal(err)
		}
		for _, e := range entries {
			if folder != dir {
				t.Errorf("the cache left %s in %s", e.Name(), folder)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "new")); err == nil {
		if _, err := os.Stat(filepath.Join(dir, "new", "cache")); err == nil {
			t.Error("the cache folder, created by the command, was left behind")
		}
	}
}

func TestVerboseDebugAndQuietAreExclusive(t *testing.T) {
	flags := [][2]string{{"-v", "--verbose"}, {"-d", "--debug"}, {"-q", "--quiet"}}
	for i, first := range flags {
		for j, second := range flags {
			if i == j {
				continue
			}
			name := first[0] + " " + second[0]
			t.Run(name, func(t *testing.T) {
				res := runCmd(t, page, first[0], second[1], "-", "-")
				want := fmt.Sprintf("pdfgen: error: argument %s/%s: not allowed with argument %s/%s\n",
					second[0], second[1], first[0], first[1])
				if res.exit != 2 || !bytes.HasSuffix(res.stderr, []byte(want)) {
					t.Errorf("exit %d, stderr %q", res.exit, res.stderr)
				}
			})
		}
		if res := runCmd(t, page, first[0], first[1], "-", "-"); res.exit != 0 {
			t.Errorf("%s given twice: exit %d, stderr %q", first[0], res.exit, res.stderr)
		}
	}
}

func TestHelpListsEveryOption(t *testing.T) {
	res := runCmd(t, "", "-h")
	if res.exit != 0 {
		t.Fatalf("exit %d", res.exit)
	}
	help := string(res.stdout)
	for _, group := range []string{"rendering options:", "HTML options:", "URL fetcher options:", "command-line logging options:"} {
		if !strings.Contains(help, "\n"+group+"\n") {
			t.Errorf("the help has no group %q", group)
		}
	}
	every := []string{
		"-h, --help", "-i, --info", "--version",
		"-s, --stylesheet", "-a, --attachment", "--attachment-relationship", "--pdf-identifier",
		"--pdf-variant", "--pdf-version", "--pdf-forms", "--pdf-tags", "--uncompressed-pdf",
		"--xmp-metadata", "--custom-metadata", "--output-intent", "-p, --presentational-hints",
		"--optimize-images", "-j, --jpeg-quality", "-D, --dpi", "--full-fonts", "--hinting",
		"-c, --cache-folder", "-z, --zoom",
		"-e, --encoding", "-m, --media-type", "-u, --base-url",
		"-t, --timeout", "--allowed-protocols", "--no-http-redirects", "--block-private-networks", "--fail-on-http-errors", "--http-header",
		"-v, --verbose", "-d, --debug", "-q, --quiet",
		"input", "output",
	}
	for _, flag := range every {
		if !strings.Contains(help, flag) {
			t.Errorf("the help does not list %s", flag)
		}
	}
	for _, variant := range []string{"pdf/a-1b", "pdf/ua-2", "pdf/x-5g", "debug"} {
		if !strings.Contains(help, variant) {
			t.Errorf("the help does not list the variant %s", variant)
		}
	}
	for _, line := range strings.Split(help, "\n") {
		if len(line) > 78 {
			t.Errorf("help line of %d characters: %q", len(line), line)
		}
	}
	// The usage line shows every option too.
	usage := help[:strings.Index(help, "\n\n")]
	for _, flag := range []string{"[-h]", "[--pdf-forms]", "[-j QUALITY]", "[-v | -d | -q]", "input output"} {
		if !strings.Contains(strings.Join(strings.Fields(usage), " "), flag) {
			t.Errorf("the usage does not show %s", flag)
		}
	}
}

func TestInfoPrintsTheSystemAndTheBuild(t *testing.T) {
	res := runCmd(t, "", "--info")
	if res.exit != 0 || len(res.stderr) != 0 {
		t.Fatalf("exit %d, stderr %q", res.exit, res.stderr)
	}
	out := string(res.stdout)
	for _, prefix := range []string{"System: ", "Machine: ", "\n\npdfgen version: ", "\nGo version: go", "\nCommit: "} {
		if !strings.Contains("\n"+out, prefix) {
			t.Errorf("--info has no %q: %q", prefix, out)
		}
	}
	// Short form, and it stops the reading like --version does.
	short := runCmd(t, "", "-i")
	if short.exit != 0 || string(short.stdout) != out {
		t.Errorf("-i: exit %d, stdout %q", short.exit, short.stdout)
	}
	if res := runCmd(t, "", "--inf", "--version"); !strings.HasPrefix(string(res.stdout), "System: ") {
		t.Errorf("--inf did not print the information first: %q", res.stdout)
	}
}

func TestDebugMessagesNameTheirSource(t *testing.T) {
	res := runCmd(t, `<style>@page { size: 50px }</style><img src="missing.png">`, "--debug", "-u", t.TempDir()+"/", "-", "-")
	if res.exit != 0 {
		t.Fatalf("exit %d, stderr %q", res.exit, res.stderr)
	}
	lines := stderrLines(res)
	if len(lines) == 0 {
		t.Fatal("no messages")
	}
	var sawWarning, sawProgress bool
	for _, l := range lines {
		// LEVEL: pdfgen file.go:42 (function): message
		var level, name, where, rest string
		if _, err := fmt.Sscanf(l, "%s %s %s", &level, &name, &where); err != nil {
			t.Errorf("malformed line %q", l)
			continue
		}
		fn := strings.Index(l, "): ")
		if !strings.HasPrefix(name, "pdfgen") || !strings.Contains(where, ".go:") || !strings.Contains(l, " (") || fn < 0 {
			t.Errorf("line without a source: %q", l)
			continue
		}
		if strings.Contains(where, "logging.go") {
			t.Errorf("the source is the logging helper: %q", l)
		}
		rest = l[fn+3:]
		sawWarning = sawWarning || level == "ERROR:" && strings.Contains(rest, "Failed to load image")
		sawProgress = sawProgress || level == "INFO:" && name == "pdfgen.progress" && strings.HasPrefix(rest, "Step 1")
	}
	if !sawWarning || !sawProgress {
		t.Errorf("warning seen: %v, progress seen: %v in\n%s", sawWarning, sawProgress, res.stderr)
	}
}

func TestVerboseShowsProgressAndQuietHidesEverything(t *testing.T) {
	const doc = `<style>@page { size: 50px }</style><img src="missing.png">`
	dir := t.TempDir() + "/"
	res := runCmd(t, doc, "-v", "-u", dir, "-", "-")
	for _, l := range stderrLines(res) {
		if !strings.HasPrefix(l, "ERROR: ") && !strings.HasPrefix(l, "INFO: ") {
			t.Errorf("verbose line %q", l)
		}
	}
	if !strings.Contains(string(res.stderr), "INFO: Step 1") {
		t.Errorf("verbose stderr = %q", res.stderr)
	}
	res = runCmd(t, doc, "-q", "-u", dir, "-", "-")
	if len(res.stderr) != 0 {
		t.Errorf("quiet stderr = %q", res.stderr)
	}
	res = runCmd(t, doc, "-u", dir, "-", "-")
	if lines := stderrLines(res); len(lines) != 1 || !strings.HasPrefix(lines[0], "ERROR: Failed to load image") {
		t.Errorf("default stderr = %q", res.stderr)
	}
}

func TestAllowedProtocolsAreAStrippedLowerCaseSet(t *testing.T) {
	cfg, err := parseArgs([]string{"--allowed-protocols", " Http , FILE,,", "in", "out"})
	if err != nil {
		t.Fatal(err)
	}
	f, err := newFetcher(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"http", "file", ""}; !slices.Equal(f.AllowedProtocols, want) {
		t.Errorf("AllowedProtocols = %q, want %q", f.AllowedProtocols, want)
	}
	cfg, _ = parseArgs([]string{"--allowed-protocols=", "in", "out"})
	if f, _ = newFetcher(cfg); len(f.AllowedProtocols) != 1 || f.AllowedProtocols[0] != "" {
		t.Errorf("an empty list allows %q", f.AllowedProtocols)
	}
	cfg, _ = parseArgs([]string{"in", "out"})
	if f, _ = newFetcher(cfg); f.AllowedProtocols != nil {
		t.Errorf("no option restricts the protocols: %q", f.AllowedProtocols)
	}
}

func TestEmptyBaseURLOfAFileResolvesAgainstTheCurrentDirectory(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "sub/in.html", `<link rel="stylesheet" href="size.css">`)
	writeFile(t, dir, "sub/size.css", `@page { size: 60px 30px; margin: 0 }`)
	writeFile(t, dir, "size.css", `@page { size: 80px 40px; margin: 0 }`)
	res := mustRun(t, dir, "", "--base-url=", "--uncompressed-pdf", filepath.Join("sub", "in.html"), "-")
	if !bytes.Contains(res.stdout, mediaBox("60", "30")) || len(res.stderr) != 0 {
		t.Errorf("the stylesheet of the current directory was not used: stderr %q", res.stderr)
	}
}

// The limit is checked with a small page; Q-200 tracks the pages that are too
// large for any zoom.
func TestZoomAtTheLimitIsAccepted(t *testing.T) {
	res := runCmd(t, page, "-z", "10000", "--uncompressed-pdf", "-", "-")
	if res.exit != 0 || !bytes.Contains(res.stdout, mediaBox("600000", "300000")) {
		t.Errorf("exit %d, stderr %q", res.exit, res.stderr)
	}
}

func TestNoTimeLeftFailsHTTPRequests(t *testing.T) {
	root := testutil.HTTPServer(t)
	for _, n := range []string{"0", "-1"} {
		res := runCmd(t, "", "--allow-private-networks", "-t", n, root+"/gzip", "-")
		if res.exit != 1 || !bytes.HasPrefix(res.stderr, []byte("pdfgen: ")) ||
			!bytes.Contains(res.stderr, []byte("timeout")) && !bytes.Contains(res.stderr, []byte("deadline")) {
			t.Errorf("-t %s: exit %d, stderr %q", n, res.exit, res.stderr)
		}
	}
	// Huge limits must not overflow into a negative or arbitrary one.
	for _, n := range []string{"30", "10000000000", "20000000000", "9223372036854775807"} {
		if res := runCmd(t, "", "--allow-private-networks", "-t", n, root+"/gzip", "-"); res.exit != 0 {
			t.Errorf("-t %s: exit %d, stderr %q", n, res.exit, res.stderr)
		}
	}
	// Local files do not use the time limit.
	if res := runCmd(t, page, "-t", "0", "-", "-"); res.exit != 0 {
		t.Errorf("-t 0 with a local input: exit %d, stderr %q", res.exit, res.stderr)
	}
}

func TestPrivateNetworksOption(t *testing.T) {
	for args, want := range map[string]bool{
		"in out": false, "--block-private-networks in out": false, "--allow-private-networks in out": true,
	} {
		cfg, err := parseArgs(strings.Fields(args))
		if err != nil {
			t.Fatal(err)
		}
		f, err := newFetcher(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if f.AllowPrivateNetworks != want {
			t.Errorf("%s: AllowPrivateNetworks = %v", args, f.AllowPrivateNetworks)
		}
	}
}
