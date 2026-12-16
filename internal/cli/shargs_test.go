package cli

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// withStdinLine: a heredoc (a file or a pipe) is the command line or the text typed, quotes and
// all, when the arguments give none; else, or with stdin /dev/null, the arguments as they are.
func TestWithStdinLine(t *testing.T) {
	const line = `echo 'it'"'"'s' "$HOME" | head -1; ls ~/x/{a,b}`
	file := func(text string) *os.File {
		p := filepath.Join(t.TempDir(), "in")
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	pipe := func(text string) *os.File {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		go func() { w.WriteString(text); w.Close() }()
		t.Cleanup(func() { r.Close() })
		return r
	}
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()

	for _, tc := range []struct {
		args []string
		in   *os.File
		want []string
	}{
		{[]string{"sh", "host@n"}, file(line + "\n"), []string{"sh", "host@n", "--", line}},
		{[]string{"sh", "host@n", "--pin"}, pipe(line + "\n"), []string{"sh", "host@n", "--pin", "--", line}},
		{[]string{"sh", "--wait", "5", "/@ir/host@n/~/x"}, pipe("a\nb\n"), []string{"sh", "--wait", "5", "/@ir/host@n/~/x", "--", "a\nb"}},
		{[]string{"sh", "t-1449"}, file("y\n"), []string{"sh", "t-1449", "--", "y"}},
		{[]string{"cmd", "pc@n", "--wait", "9"}, file("dir\r\n"), []string{"cmd", "pc@n", "--wait", "9", "--", "dir"}},
		{[]string{"ps", "pc@n"}, pipe("Get-Date"), []string{"ps", "pc@n", "--", "Get-Date"}},
		// Not read: a line given, a mode, the list, help, another command, /dev/null, nothing in it.
		{[]string{"sh", "host@n", "--", "ls"}, file("x"), []string{"sh", "host@n", "--", "ls"}},
		{[]string{"sh", "host@n", "ls"}, file("x"), []string{"sh", "host@n", "ls"}},
		{[]string{"sh", "t-1449", "--full"}, file("x"), []string{"sh", "t-1449", "--full"}},
		{[]string{"sh", "t-1449", "--keys", "enter"}, file("x"), []string{"sh", "t-1449", "--keys", "enter"}},
		{[]string{"sh", "--mine"}, file("x"), []string{"sh", "--mine"}},
		{[]string{"sh"}, file("x"), []string{"sh"}},
		{[]string{"sh", "--help"}, file("x"), []string{"sh", "--help"}},
		{[]string{"cmd", "pc@n", "dir"}, file("x"), []string{"cmd", "pc@n", "dir"}},
		{[]string{"api", "GET", "internal/apps"}, file("x"), []string{"api", "GET", "internal/apps"}},
		{[]string{"sh", "host@n"}, null, []string{"sh", "host@n"}},
		{[]string{"sh", "host@n"}, file(" \n"), []string{"sh", "host@n"}},
	} {
		if got := withStdinLine(tc.args, tc.in); !slices.Equal(got, tc.want) {
			t.Errorf("%q: got %q, want %q", tc.args, got, tc.want)
		}
	}
}
