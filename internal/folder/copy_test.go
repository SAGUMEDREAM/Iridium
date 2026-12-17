package folder_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/files"
	"github.com/kumoSleeping/iridium/internal/folder"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/pathsafe"
)

// A copy to this computer's folder or a computer's: it goes on with its asker gone before it
// began; the same asked while it runs is the same copy; the file arrives whole, its sha256 said;
// never over a file.
func TestCopies(t *testing.T) {
	t.Parallel()
	both(t, func(t *testing.T, to folder.Folder, dir string) {
		from := folder.Host(files.New(files.Options{State: t.TempDir()}))
		src := filepath.Join(t.TempDir(), "big.bin")
		data := bytes.Repeat([]byte("Iridium!"), 300_000)
		os.WriteFile(src, data, 0o640)
		st, err := from.Stat(t.Context(), src)
		if err != nil {
			t.Fatal(err)
		}
		gone, cancel := context.WithCancel(context.Background())
		cancel()
		release := make(chan struct{})
		var once sync.Once
		var c folder.Copies
		c.Piece = func(int64) { once.Do(func() { <-release }) }
		dst := filepath.Join(dir, "big.bin")
		j := c.Start(gone, from, src, st, to, dst)
		if again := c.Start(t.Context(), from, src, st, to, dst); again != j {
			t.Error("the same copy asked again: another")
		}
		close(release)
		<-j.Done()
		res, err := j.Result()
		sum := sha256.Sum256(data)
		if err != nil || res.Path != dst || res.Size != int64(len(data)) || res.Sha256 != hex.EncodeToString(sum[:]) {
			t.Fatalf("copied: %+v %v", res, err)
		}
		if b, _ := os.ReadFile(dst); !bytes.Equal(b, data) {
			t.Fatal("there: not the same")
		}
		j = c.Start(t.Context(), from, src, st, to, dst)
		<-j.Done()
		if _, err := j.Result(); err == nil {
			t.Error("copied over a file")
		}
	})
}

// A copy here cut off (its source failing midway) leaves its part; asked again, it is taken up
// from where the part ends, the source read from there alone, and the part goes.
func TestCopiesTakenUp(t *testing.T) {
	t.Parallel()
	to := folder.Host(files.New(files.Options{State: t.TempDir()}))
	dir := t.TempDir()
	data := bytes.Repeat([]byte("0123456789abcdef"), 1<<16)
	src := &flaky{Folder: to, data: data, failAt: 300_000, from: -1}
	st := api.DirEntry{Name: "a.bin", Type: "file", Size: int64(len(data)), Mtime: 1}
	dst := filepath.Join(dir, "a.bin")
	var c folder.Copies
	j := c.Start(t.Context(), src, "/far/a.bin", st, to, dst)
	<-j.Done()
	if _, err := j.Result(); err == nil {
		t.Fatal("a source failing: copied")
	}
	if _, err := os.Stat(dst); err == nil {
		t.Fatal("a file cut off at the place")
	}
	parts, _ := filepath.Glob(filepath.Join(dir, ".a.bin.*.part"))
	if len(parts) != 1 {
		t.Fatalf("parts: %v", parts)
	}
	if p, _ := os.Stat(parts[0]); p == nil || p.Size() != 300_000 {
		t.Fatalf("the part: %v", p)
	}
	src.failAt, src.from = -1, -1
	j = c.Start(t.Context(), src, "/far/a.bin", st, to, dst)
	<-j.Done()
	res, err := j.Result()
	sum := sha256.Sum256(data)
	if err != nil || res.Sha256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("taken up: %+v %v", res, err)
	}
	if src.from != 300_000 {
		t.Errorf("read again from %d", src.from)
	}
	if b, _ := os.ReadFile(dst); !bytes.Equal(b, data) {
		t.Error("taken up: not the same")
	}
	if p, _ := filepath.Glob(filepath.Join(dir, ".a.bin.*.part")); len(p) != 0 {
		t.Errorf("parts left: %v", p)
	}
}

// flaky is a place whose one file is data, its reads failing past failAt (-1: never); from, the
// least offset read (-1: none yet).
type flaky struct {
	folder.Folder
	mu           sync.Mutex
	data         []byte
	failAt, from int64
}

func (f *flaky) App() string { return "far" }

func (f *flaky) Open(context.Context, string) (folder.File, error) {
	return flakyFile{io.NewSectionReader(f, 0, int64(len(f.data)))}, nil
}

func (f *flaky) ReadAt(p []byte, off int64) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.from < 0 || off < f.from {
		f.from = off
	}
	if f.failAt >= 0 && off+int64(len(p)) > f.failAt {
		n := copy(p, f.data[off:max(off, f.failAt)])
		return n, errors.New("cut off")
	}
	n := copy(p, f.data[off:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

type flakyFile struct{ *io.SectionReader }

func (flakyFile) Close() error               { return nil }
func (flakyFile) Stat() (fs.FileInfo, error) { return nil, errors.New("no info") }

type sinkFar struct {
	mu    sync.Mutex
	wrote map[string][]byte
}

func (s *sinkFar) FolderList(context.Context, string) (api.DirListing, error) {
	return api.DirListing{}, nil
}
func (s *sinkFar) FolderStat(context.Context, string) (api.DirEntry, error) {
	return api.DirEntry{}, fs.ErrNotExist
}
func (s *sinkFar) FolderRead(context.Context, string, int64, int64) ([]byte, error) {
	return nil, fs.ErrNotExist
}
func (s *sinkFar) FolderMkdir(context.Context, string) error { return nil }
func (s *sinkFar) FolderCommit(context.Context, string, string, []byte) error {
	return nil
}
func (s *sinkFar) FolderWrite(_ context.Context, path string, r io.Reader, _ int64) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.wrote[path] = b
	s.mu.Unlock()
	return nil
}

func TestCopiesDistinctComputersAndCallers(t *testing.T) {
	t.Parallel()
	from := folder.Host(files.New(files.Options{State: t.TempDir()}))
	src := filepath.Join(t.TempDir(), "payload.bin")
	data := []byte("distinct-computers-and-callers")
	if err := os.WriteFile(src, data, 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := from.Stat(t.Context(), src)
	if err != nil {
		t.Fatal(err)
	}
	alphaSink := &sinkFar{wrote: map[string][]byte{}}
	bravoSink := &sinkFar{wrote: map[string][]byte{}}
	alpha := folder.Node("peer", "alpha", alphaSink, nil)
	bravo := folder.Node("peer", "bravo", bravoSink, nil)

	release := make(chan struct{})
	var c folder.Copies
	c.Piece = func(int64) { <-release }
	ctxA := gate.NewContext(t.Context(), gate.Identity{App: "self", Login: "alice", Self: "self", Node: true})
	ctxB := gate.NewContext(t.Context(), gate.Identity{App: "self", Login: "bob", Self: "self", Node: true})

	jAlpha := c.Start(ctxA, from, src, st, alpha, "/same/out.bin")
	jBravo := c.Start(ctxA, from, src, st, bravo, "/same/out.bin")
	if jAlpha == jBravo {
		t.Fatal("two computers on one node merged into the same copy")
	}
	jBob := c.Start(ctxB, from, src, st, alpha, "/same/out.bin")
	if jBob == jAlpha {
		t.Fatal("two callers merged into the same copy")
	}
	close(release)
	for _, j := range []*folder.Copy{jAlpha, jBravo, jBob} {
		<-j.Done()
		if _, err := j.Result(); err != nil {
			t.Fatalf("copy failed: %v", err)
		}
	}
	if !bytes.Equal(alphaSink.wrote["/same/out.bin"], data) || !bytes.Equal(bravoSink.wrote["/same/out.bin"], data) {
		t.Fatalf("missing payload: alpha=%d bravo=%d", len(alphaSink.wrote["/same/out.bin"]), len(bravoSink.wrote["/same/out.bin"]))
	}
}

type cancelReader struct {
	data   []byte
	cancel context.CancelFunc
}

func (c *cancelReader) Read(p []byte) (int, error) {
	n := copy(p, c.data)
	c.data = c.data[n:]
	if len(c.data) == 0 {
		c.cancel()
		return n, io.EOF
	}
	return n, nil
}

func (c *cancelReader) ReadAt(p []byte, off int64) (int, error) {
	if off >= int64(len(c.data)) {
		c.cancel()
		return 0, io.EOF
	}
	n := copy(p, c.data[off:])
	if off+int64(n) >= int64(len(c.data)) {
		c.cancel()
		return n, io.EOF
	}
	return n, nil
}

func TestWriteCanceledBeforeCommit(t *testing.T) {
	t.Parallel()
	fsSvc := files.New(files.Options{State: t.TempDir()})
	h := folder.Host(fsSvc)
	dir := t.TempDir()
	data := bytes.Repeat([]byte("cancel-before-link"), 4096)

	ctx1, cancel1 := context.WithCancel(t.Context())
	dst1 := filepath.Join(dir, "write.bin")
	err := h.Write(ctx1, dst1, &cancelReader{data: slicesClone(data), cancel: cancel1}, int64(len(data)))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("host.Write err = %v, want context.Canceled", err)
	}
	if _, statErr := os.Stat(dst1); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("canceled host.Write committed file: %v", statErr)
	}

	ctx2, cancel2 := context.WithCancel(t.Context())
	dst2 := filepath.Join(dir, "resume.bin")
	_, err = fsSvc.WriteResumable(ctx2, dst2, "cancelkey", &cancelReader{data: slicesClone(data), cancel: cancel2}, int64(len(data)), 0o600, 1024, func(int64) {})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("WriteResumable err = %v, want context.Canceled", err)
	}
	if _, statErr := os.Stat(dst2); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("canceled WriteResumable committed file: %v", statErr)
	}
}

func slicesClone(b []byte) []byte { return append([]byte(nil), b...) }

func TestCopiesWithinScope(t *testing.T) {
	t.Parallel()
	fsSvc := files.New(files.Options{State: t.TempDir()})
	from := folder.Host(fsSvc)
	root := t.TempDir()
	allowed := filepath.Join(root, "allowed")
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(allowed, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(root, "src.txt")
	if err := os.WriteFile(src, []byte("scoped"), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := from.Stat(t.Context(), src)
	if err != nil {
		t.Fatal(err)
	}
	to := folder.Host(fsSvc).Within(allowed)
	dstOutside := filepath.Join(outside, "escaped.txt")
	var c folder.Copies
	j := c.Start(t.Context(), from, src, st, to, dstOutside)
	<-j.Done()
	if _, err := j.Result(); !errors.Is(err, pathsafe.ErrOutside) {
		t.Fatalf("copy outside Within scope err = %v, want ErrOutside", err)
	}
	if _, statErr := os.Stat(dstOutside); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("escaped file written: %v", statErr)
	}
}
