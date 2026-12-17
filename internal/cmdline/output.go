package cmdline

import "strings"

// Output keeps the first Max bytes while draining the rest of a pipe.
// Do not embed a buffer: io.Copy may use its ReadFrom and skip Write.
type Output struct {
	Max int
	buf strings.Builder
	cut bool
}

func (b *Output) Write(p []byte) (int, error) {
	n := min(len(p), b.Max-b.buf.Len())
	b.buf.Write(p[:n])
	if n < len(p) {
		b.cut = true
	}
	return len(p), nil
}

func (b *Output) Text() string {
	s := strings.ToValidUTF8(b.buf.String(), "")
	if b.cut {
		s += "\n…"
	}
	return s
}
