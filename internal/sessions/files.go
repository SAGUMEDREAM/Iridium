package sessions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/folder"
)

// MaxFolderRead is the most one file piece call transfers (4 MiB).
const MaxFolderRead = 4 << 20

// A file of a session another Iridium runs, either way, in pieces over the connection
// (folder.Pieced): as large as a file there or here may be. An Iridium from before FileRead and
// UploadPart answers ErrOlder.

// ReadFile is file ref of session id's record wherever it runs: what it is, and its bytes, each
// piece asked there as it is read (FileRead, its calls under ctx).
func ReadFile(ctx context.Context, s Sessions, id, ref string) (api.FileRef, *io.SectionReader, error) {
	f, _, err := s.FileRead(ctx, id, ref, 0, 0)
	if err != nil {
		return api.FileRef{}, nil, err
	}
	read := folder.NewPieced(func(offset, length int64) ([]byte, error) {
		_, b, err := s.FileRead(ctx, id, ref, offset, length)
		return b, err
	})
	return f, io.NewSectionReader(read, 0, f.Size), nil
}

// PutFile puts the next size bytes of r, a file named name, into session id's uploads where it
// runs (UploadPart, a piece a call): what it is there.
func PutFile(ctx context.Context, s Sessions, id, name string, r io.Reader, size int64) (api.FileRef, error) {
	buf := make([]byte, max(0, min(size, MaxFolderRead)))
	h := sha256.New()
	var upload string
	for offset := int64(0); ; {
		n, err := io.ReadFull(r, buf[:min(int64(len(buf)), size-offset)])
		if err != nil {
			return api.FileRef{}, err
		}
		h.Write(buf[:n])
		var sum string
		if offset+int64(n) == size {
			sum = hex.EncodeToString(h.Sum(nil))
		}
		u, err := s.UploadPart(ctx, id, upload, name, size, offset, buf[:n], sum)
		if err != nil {
			return api.FileRef{}, err
		}
		upload, offset = u.ID, offset+int64(n)
		if sum != "" {
			if u.File == nil {
				return api.FileRef{}, fmt.Errorf("upload %s: no file", u.ID)
			}
			return *u.File, nil
		}
	}
}
