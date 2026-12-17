package codemode

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"strings"

	"github.com/dop251/goja"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/kumoSleeping/iridium/internal/passthrough"
)

// Handles are JS objects owned by one program. The bytes stay in Go;
// passing a screenshot straight through preserves its original encoding.
type picture struct {
	src        image.Image
	mime, data string
}

func (p *program) reserve(w, h int) {
	p.check(p.ctx.Err())
	if w <= 0 || h <= 0 || w > 32768 || h > 32768 || w*h > 24_000_000 || p.pixels+w*h > 48_000_000 {
		panic(p.vm.NewTypeError("invalid or excessive image dimensions: %dx%d", w, h))
	}
	p.pixels += w * h
}

func (p *program) picture(res passthrough.Result) *goja.Object {
	_, data, _ := strings.Cut(res.Image, ",")
	b, err := base64.StdEncoding.DecodeString(data)
	p.check(err)
	cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
	p.check(err)
	p.reserve(cfg.Width, cfg.Height)
	src, _, err := image.Decode(bytes.NewReader(b))
	p.check(err)
	return p.handle(&picture{src: src, mime: "image/" + format, data: data})
}

// Materialize the original bytes only for scripts that pass the capture
// to a local command. A direct image() or crop() never touches disk.
func (p *program) tempImage(img *picture) string {
	p.check(p.ctx.Err())
	f, err := os.CreateTemp("", "ir-cu-*."+strings.TrimPrefix(img.mime, "image/"))
	p.check(err)
	p.tempFiles = append(p.tempFiles, f.Name())
	_, err = io.Copy(f, base64.NewDecoder(base64.StdEncoding, strings.NewReader(img.data)))
	closeErr := f.Close()
	p.check(err)
	p.check(closeErr)
	return f.Name()
}

func (p *program) handle(img *picture) *goja.Object {
	obj := p.vm.NewObject()
	obj.Set("width", img.src.Bounds().Dx())
	obj.Set("height", img.src.Bounds().Dy())
	obj.Set("mimeType", img.mime)
	p.images[obj] = img
	return obj
}

func (p *program) resolve(v goja.Value) *picture {
	if _, ok := v.(goja.String); ok {
		v = p.read(v.String(), nil)
	}
	if obj, ok := v.(*goja.Object); ok {
		if img := p.images[obj]; img != nil {
			return img
		}
		if h, ok := obj.Get("image").(*goja.Object); ok && p.images[h] != nil {
			return p.images[h]
		}
	}
	panic(p.vm.NewTypeError("expected an image handle or image path"))
}

func (p *program) info(v goja.Value) map[string]any {
	img := p.resolve(v)
	return map[string]any{"width": img.src.Bounds().Dx(), "height": img.src.Bounds().Dy(), "mimeType": img.mime}
}

func (p *program) crop(v goja.Value, x, y, w, h int) *goja.Object {
	src := p.resolve(v).src
	b := src.Bounds()
	if x < 0 || y < 0 || w <= 0 || h <= 0 || x > b.Dx()-w || y > b.Dy()-h {
		panic(p.vm.NewTypeError("crop outside %dx%d image", b.Dx(), b.Dy()))
	}
	p.reserve(w, h)
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), src, b.Min.Add(image.Pt(x, y)), draw.Src)
	return p.handle(&picture{src: dst, mime: "image/png"})
}

func (p *program) resize(v goja.Value, w, h int) *goja.Object {
	src := p.resolve(v).src
	b := src.Bounds()
	if w == 0 && h > 0 && b.Dy() > 0 {
		w = max(1, int(math.Round(float64(b.Dx())*float64(h)/float64(b.Dy()))))
	} else if h == 0 && w > 0 && b.Dx() > 0 {
		h = max(1, int(math.Round(float64(b.Dy())*float64(w)/float64(b.Dx()))))
	}
	p.reserve(w, h)
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	return p.handle(&picture{src: dst, mime: "image/png"})
}

func (p *program) diff(a, b goja.Value) *goja.Object {
	left, right := p.resolve(a).src, p.resolve(b).src
	bounds := left.Bounds()
	if bounds != right.Bounds() {
		panic(p.vm.NewTypeError("diff needs equally sized images"))
	}
	p.reserve(bounds.Dx(), bounds.Dy())
	dst := image.NewRGBA(bounds)
	delta := func(x, y uint32) uint8 { return uint8((max(x, y) - min(x, y)) >> 8) }
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		p.check(p.ctx.Err())
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, _ := left.At(x, y).RGBA()
			u, v, w, _ := right.At(x, y).RGBA()
			dst.SetRGBA(x, y, color.RGBA{delta(r, u), delta(g, v), delta(b, w), 255})
		}
	}
	return p.handle(&picture{src: dst, mime: "image/png"})
}

func (p *program) emitImage(v goja.Value) {
	if p.emitted >= 4 {
		panic(p.vm.NewTypeError("at most four images per call"))
	}
	img := p.resolve(v)
	if img.data == "" {
		var b bytes.Buffer
		p.check(png.Encode(&b, img.src))
		img.data = base64.StdEncoding.EncodeToString(b.Bytes())
	}
	if p.imageBytes+len(img.data) > 12<<20 {
		panic(p.vm.NewTypeError("combined encoded images exceed 12 MiB; crop or resize first"))
	}
	p.imageBytes += len(img.data)
	p.emitted++
	p.result.Content = append(p.result.Content, passthrough.Block{Type: "image", MIME: img.mime, Data: img.data})
}
