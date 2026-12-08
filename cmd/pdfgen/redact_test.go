package main

import (
	"bytes"
	"strings"
	"testing"
)

// The passwords of URLs must not reach the terminal, whichever message
// carries them: warnings of the rendering, debug output, or the final error.
func TestURLPasswordsAreHiddenInMessages(t *testing.T) {
	const secret = "s3cr3t-pw"
	dir := t.TempDir()
	in := writeFile(t, dir, "in.html", `<link rel=stylesheet href="http://user:`+secret+`@127.0.0.1:1/a.css">
<img src="http://user:`+secret+`@127.0.0.1:1/a.png">`)
	for _, flags := range [][]string{nil, {"-v"}, {"-d"}} {
		t.Run(strings.Join(flags, ""), func(t *testing.T) {
			args := append(append([]string{}, flags...), in, "-")
			code, _, stderr := inProcess(t, "", args...)
			if code != 0 {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			if !bytes.Contains(stderr, []byte("127.0.0.1:1/a.png")) {
				t.Errorf("the messages do not name the image: %q", stderr)
			}
			if bytes.Contains(stderr, []byte(secret)) {
				t.Errorf("a password is in the messages:\n%s", stderr)
			}
		})
	}
	t.Run("error", func(t *testing.T) {
		for _, args := range [][]string{
			{"http://user:" + secret + "@127.0.0.1:1/a.html", "-"},
			{"-s", "http://user:" + secret + "@127.0.0.1:1/a.css", in, "-"},
			{"-a", "http://user:" + secret + "@127.0.0.1:1/a.txt", in, "-"},
			{"--bogus-option=http://user:" + secret + "@example.com", in, "-"},
		} {
			_, _, stderr := inProcess(t, "", args...)
			if len(stderr) == 0 || bytes.Contains(stderr, []byte(secret)) {
				t.Errorf("%q: stderr %q", args, stderr)
			}
		}
	})
}

func TestRedactor(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"plain text\n", "plain text\n"},
		{"load http://u:pw@host/x failed\n", "load http://u:***@host/x failed\n"},
		{"'https://user:p%40ss:w@host:8080/a?b=c@d'\n", "'https://user:***@host:8080/a?b=c@d'\n"},
		{"http://user@host/ and a@b.example\n", "http://user@host/ and a@b.example\n"},
		{"ftp://:pw@host\n", "ftp://:***@host\n"},
		{"two http://a:b@h and https://c:d@i\n", "two http://a:***@h and https://c:***@i\n"},
		{"no newline http://a:b@h", "no newline http://a:***@h"},
	} {
		var out bytes.Buffer
		r := newRedactor(&out)
		// Write in odd pieces: a URL may be split between two writes.
		for i := 0; i < len(tt.in); i += 3 {
			if _, err := r.Write([]byte(tt.in[i:min(i+3, len(tt.in))])); err != nil {
				t.Fatal(err)
			}
		}
		if err := r.Flush(); err != nil {
			t.Fatal(err)
		}
		if out.String() != tt.want {
			t.Errorf("redact %q = %q, want %q", tt.in, out.String(), tt.want)
		}
	}
}
