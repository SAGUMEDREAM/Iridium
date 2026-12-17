package cuauto

import (
	"bytes"
	"image"
	"image/jpeg"

	"golang.org/x/image/draw"
)

// ensureMaxDimJPEG decodes JPEG bytes and downscales proportionally only if either
// dimension exceeds maxDim (e.g. 1024 for Jev). Returns original bytes if already within bounds.
func ensureMaxDimJPEG(data []byte, maxDim int) []byte {
	if len(data) == 0 || maxDim <= 0 {
		return data
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return data
	}
	if cfg.Width <= maxDim && cfg.Height <= maxDim {
		return data
	}
	src, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return data
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	var nw, nh int
	if w >= h {
		nw = maxDim
		nh = max(1, h*maxDim/w)
	} else {
		nh = maxDim
		nw = max(1, w*maxDim/h)
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: 88}); err != nil {
		return data
	}
	return out.Bytes()
}
