package folder

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"sync"
	"sync/atomic"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
)

// Copies are the copies of a file from one place to another (here, a computer, either way)
// that Iridium runs, not the asker: one goes on when its asker goes away, and the same copy
// asked again while it runs joins it. Its zero value is ready.
type Copies struct {
	// Piece, when set (tests), is told how far a copy is after each piece it read.
	Piece func(done int64)

	mu   sync.Mutex
	jobs map[string]*Copy
}

// Copy is one copy running: its progress, then its result.
type Copy struct {
	done atomic.Int64
	size int64
	fin  chan struct{}
	res  api.CopyProgress
	err  error
}

// Progress is how far the copy is.
func (j *Copy) Progress() api.CopyProgress {
	return api.CopyProgress{Done: j.done.Load(), Size: j.size}
}

// Done is closed when the copy has ended; Result then says how.
func (j *Copy) Done() <-chan struct{} { return j.fin }

// Result is how the copy ended: its path, size and sha256, or the error.
func (j *Copy) Result() (api.CopyProgress, error) { return j.res, j.err }

type copyPrincipalKey struct{}

// WithPrincipal attaches the resolved initiator ID used to isolate background copies.
func WithPrincipal(ctx context.Context, who string) context.Context {
	if who == "" {
		return ctx
	}
	return context.WithValue(ctx, copyPrincipalKey{}, who)
}

func copyWho(ctx context.Context) string {
	if who, ok := ctx.Value(copyPrincipalKey{}).(string); ok && who != "" {
		return who
	}
	id, _ := gate.FromContext(ctx)
	return id.ID()
}

func computerOf(f Folder) string {
	if c, ok := f.(interface{ Computer() string }); ok {
		return c.Computer()
	}
	return ""
}

// Start copies the regular file src in from (st, its Stat) to the new file dst in to, or joins
// the same copy running. It goes on apart from ctx's end (ctx's values kept). The file is
// written beside dst and put there whole, never over a file (Folder.Write); where to takes a
// write up again (this computer: its part beside dst kept), a copy cut off, as by a restart,
// is taken up from where it ended while src is unchanged. A size past to's WriteMax is the
// caller's to refuse first.
func (c *Copies) Start(ctx context.Context, from Folder, src string, st api.DirEntry, to Folder, dst string) *Copy {
	k := sha256.Sum256(fmt.Appendf(nil, "%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%d\x00%d",
		copyWho(ctx), from.App(), computerOf(from), src, to.App(), computerOf(to), dst, st.Size, st.Mtime))
	key := hex.EncodeToString(k[:8])
	c.mu.Lock()
	if j := c.jobs[key]; j != nil {
		c.mu.Unlock()
		return j
	}
	if c.jobs == nil {
		c.jobs = map[string]*Copy{}
	}
	j := &Copy{size: st.Size, fin: make(chan struct{})}
	c.jobs[key] = j
	c.mu.Unlock()
	go func() {
		j.res, j.err = c.run(context.WithoutCancel(ctx), j, from, src, to, dst, key)
		c.mu.Lock()
		delete(c.jobs, key)
		c.mu.Unlock()
		close(j.fin)
	}()
	return j
}

// resumer is a Folder that takes a write cut off up again (this computer's: files.WriteResumable).
type resumer interface {
	resume(ctx context.Context, path, key string, src io.ReaderAt, size int64, perm fs.FileMode, done func(int64)) (string, error)
}

func (h host) resume(ctx context.Context, path, key string, src io.ReaderAt, size int64, perm fs.FileMode, done func(int64)) (string, error) {
	if h.browser {
		return "", errReadOnly
	}
	return h.fs.WriteResumable(ctx, path, key, src, size, perm, piece(size), done, h.scope...)
}

func (c *Copies) run(ctx context.Context, j *Copy, from Folder, src string, to Folder, dst, key string) (api.CopyProgress, error) {
	f, err := from.Open(ctx, src)
	if err != nil {
		return api.CopyProgress{}, err
	}
	defer f.Close()
	tell := func(n int64) {
		j.done.Store(n)
		if c.Piece != nil {
			c.Piece(n)
		}
	}
	size := j.size
	if r, ok := to.(resumer); ok {
		perm := fs.FileMode(0o644)
		if fi, err := f.Stat(); err == nil {
			perm = fi.Mode().Perm()
		}
		sum, err := r.resume(ctx, dst, key, f, size, perm, tell)
		if err != nil {
			return api.CopyProgress{}, err
		}
		return api.CopyProgress{Done: size, Size: size, Path: dst, Sha256: sum}, nil
	}
	in := &summed{r: f, h: sha256.New(), tell: tell}
	if err := to.Write(ctx, dst, in, size); err != nil {
		return api.CopyProgress{}, err
	}
	return api.CopyProgress{Done: in.n, Size: in.n, Path: dst, Sha256: hex.EncodeToString(in.h.Sum(nil))}, nil
}

// summed is a copy's source as it is read: its sha256 and how far it is.
type summed struct {
	r    io.Reader
	h    hash.Hash
	n    int64
	tell func(int64)
}

func (s *summed) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if n > 0 {
		s.h.Write(p[:n])
		s.n += int64(n)
		s.tell(s.n)
	}
	return n, err
}
