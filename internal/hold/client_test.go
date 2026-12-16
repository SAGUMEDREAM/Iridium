package hold

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// The same holder accepts another line after the daemon has let go of its
// writer, both with a FIFO and with Windows named pipes.
func TestInputIdleReopen(t *testing.T) {
	dir := t.TempDir()
	reader, err := OpenInput(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	in := NewInput(dir)
	defer in.Close()
	for _, msg := range []string{"first", "again"} {
		if err := in.WriteLine([]byte(msg)); err != nil {
			t.Fatal(err)
		}
		line := make([]byte, len(msg)+1)
		if _, err := io.ReadFull(reader, line); err != nil || string(line) != msg+"\n" {
			t.Fatalf("received %q, %v", line, err)
		}
		in.CloseIdle()
		if in.f != nil {
			t.Fatal("idle writer still open")
		}
	}
}

// A reader can let go of the file halfway through a line. A replacement reader
// knows only the saved line boundary and must deliver the same complete lines.
func TestTailIdleResume(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileOutLog)
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	tail := NewTail(path, 0, 5)
	defer tail.Close()
	appendAndRead := func(text string) []Line {
		t.Helper()
		if _, err := out.WriteString(text); err != nil {
			t.Fatal(err)
		}
		lines, err := tail.Read()
		if err != nil {
			t.Fatal(err)
		}
		if err := tail.Close(); err != nil {
			t.Fatal(err)
		}
		if more, err := tail.Read(); err != nil || len(more) != 0 || tail.f != nil {
			t.Fatalf("idle poll reopened or reread the log: %v, %v", more, err)
		}
		return lines
	}
	if lines := appendAndRead("old\n图"); len(lines) != 1 || string(lines[0].Data) != "old" {
		t.Fatalf("first page: %v", lines)
	}
	saved := tail.Offset()
	if saved != 4 {
		t.Fatalf("saved %d, want the start of the partial line at 4", saved)
	}
	got := appendAndRead("x\ntoolong")
	got = append(got, appendAndRead("!\nok\n")...)
	want := []Line{{Off: 4, Len: 4, Data: []byte("图x")}, {Off: 9, Len: 8}, {Off: 18, Len: 2, Data: []byte("ok")}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("after idle: %+v, want %+v", got, want)
	}
	restarted := NewTail(path, saved, 5)
	defer restarted.Close()
	again, err := restarted.Read()
	if err != nil || !reflect.DeepEqual(again, want) || restarted.Offset() != tail.Offset() {
		t.Fatalf("after restart: %+v at %d, %v", again, restarted.Offset(), err)
	}
}

// A line longer than the pipe holds, its reader late (an agent busy starting): written whole, the
// next line after it, not cut at the pipe's room (macOS's FIFOs are not polled; 2026-12-16).
func TestInputLongLineSlowReader(t *testing.T) {
	dir := t.TempDir()
	reader, err := OpenInput(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	in := NewInput(dir)
	defer in.Close()
	long := bytes.Repeat([]byte("x"), 300<<10)
	done := make(chan error, 1)
	go func() {
		err := in.WriteLine(long)
		if err == nil {
			err = in.WriteLine([]byte("next"))
		}
		done <- err
	}()
	time.Sleep(200 * time.Millisecond)
	r := bufio.NewReader(reader)
	got, err := r.ReadBytes('\n')
	if err != nil || len(got) != len(long)+1 {
		t.Fatalf("the long line: %d bytes, %v", len(got), err)
	}
	if next, err := r.ReadBytes('\n'); err != nil || string(next) != "next\n" {
		t.Fatalf("the next line: %q, %v", next, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
