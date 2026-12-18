package satori

import (
	"strings"
	"testing"
)

// Another Iridium's file is given a reader here an internal: URL of its own, the node in its
// session and ref; read back (fileOf) as "<node>/<id>"; this one's files as they were.
func TestNodeFiles(t *testing.T) {
	t.Parallel()
	in := `hi<img src="internal:east/linklogin/files/ch1/abcd1234" title="a.png" node="east"/><img src="internal:here/me/files/s1/zz"/>`
	out := nodeFiles(in, "here", "me")
	want := `<img src="internal:here/me/files/east%2Fch1/east%2Fabcd1234" title="a.png" node="east"/>`
	if !strings.Contains(out, want) || !strings.Contains(out, `<img src="internal:here/me/files/s1/zz"/>`) {
		t.Fatalf("got %s", out)
	}
	if again := nodeFiles(out, "here", "me"); again != out {
		t.Fatalf("given twice: %s", again)
	}
	_, _, path, ok := parseInternal("internal:here/me/files/east%2Fch1/east%2Fabcd1234")
	id, ref, ok2 := fileOf(path)
	if !ok || !ok2 || id != "east/ch1" || ref != "east/abcd1234" {
		t.Fatalf("read back: %q %q %v %v", id, ref, ok, ok2)
	}
}
