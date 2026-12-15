package desktop

import (
	"bytes"
	"io"
	"io/fs"
	"path"
	"strings"
	"sync"

	"github.com/andybalholm/brotli"
)

// mygo serves the desktop assets as seekable files. Each compressed asset is
// expanded once, only when a desktop window actually requests it.
type frontendFS struct {
	fs.FS
	cache sync.Map
}

func (f *frontendFS) Open(name string) (fs.File, error) {
	if !strings.HasPrefix(name, "assets/") || (path.Ext(name) != ".js" && path.Ext(name) != ".css") {
		return f.FS.Open(name)
	}
	if !fs.ValidPath(name) {
		return nil, fs.ErrInvalid
	}
	if v, ok := f.cache.Load(name); ok {
		return v.(*pageAsset).open(), nil
	}
	file, err := f.FS.Open(name + ".br")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(brotli.NewReader(file))
	if err != nil {
		return nil, err
	}
	a := &pageAsset{FileInfo: info, data: data}
	f.cache.Store(name, a)
	return a.open(), nil
}

type pageAsset struct {
	fs.FileInfo
	data []byte
}

func (a *pageAsset) Name() string    { return strings.TrimSuffix(a.FileInfo.Name(), ".br") }
func (a *pageAsset) Size() int64     { return int64(len(a.data)) }
func (a *pageAsset) open() *pageFile { return &pageFile{bytes.NewReader(a.data), a} }

type pageFile struct {
	*bytes.Reader
	asset *pageAsset
}

func (f *pageFile) Stat() (fs.FileInfo, error) { return f.asset, nil }
func (f *pageFile) Close() error               { return nil }
