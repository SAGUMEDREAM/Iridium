package icu

import (
	"bytes"
	"image"
	"image/jpeg"
)

const (
	deltaTileSize     = 32   // Aligned to JPEG 8x8/16x16 MCU boundaries.
	deltaSampleStride = 2    // Check every 2nd pixel in X/Y for <0.5ms scan speed.
	deltaColorThresh  = 24   // |dR|+|dG|+|dB| threshold to ignore subpixel noise.
	deltaTileMinHits  = 2    // Minimum changed samples inside a tile to mark it dirty.
	deltaMaxAreaRatio = 0.45 // Above 45% changed area, send a single full keyframe instead.
	deltaMaxPatches   = 8    // Collapse or fall back to keyframe when fragmented into too many patches.
)

// DeltaPatch is one JPEG-encoded dirty rectangle within a live preview frame.
type DeltaPatch struct {
	X    int
	Y    int
	W    int
	H    int
	Data []byte
}

// DeltaFrame is the output of EncodeDeltaFrame.
type DeltaFrame struct {
	Changed    bool
	Full       bool
	W          int
	H          int
	MIME       string
	Patches    []DeltaPatch
	TotalBytes int
}

// EncodePreviewRGBA scales src down to maxWidth using fast bilinear filtering
// for low-latency live preview streaming.
func EncodePreviewRGBA(src image.Image, maxWidth int) *image.RGBA {
	return ResizeMaxWidthFast(src, maxWidth)
}

// EncodeDeltaFrame compares curr against prev (both already scaled to preview
// dimensions) and returns either:
//   - Changed=false when no tile changed (0 bytes encoded);
//   - Full=false with merged JPEG dirty-rect patches when changed area <= 45%;
//   - Full=true with one full JPEG keyframe when prev is nil, size changed,
//     forceFull is true, or dirty area exceeds the threshold.
func EncodeDeltaFrame(prev, curr *image.RGBA, quality int, forceFull bool) (DeltaFrame, error) {
	if curr == nil {
		return DeltaFrame{}, nil
	}
	b := curr.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return DeltaFrame{}, nil
	}
	if quality <= 0 || quality > 100 {
		quality = 68
	}

	needFull := forceFull || prev == nil || prev.Bounds().Dx() != w || prev.Bounds().Dy() != h
	if !needFull {
		rects, dirtyArea := findDirtyRects(prev, curr, w, h)
		if len(rects) == 0 {
			return DeltaFrame{Changed: false, W: w, H: h}, nil
		}
		if float64(dirtyArea) <= float64(w*h)*deltaMaxAreaRatio && len(rects) <= deltaMaxPatches {
			patches := make([]DeltaPatch, 0, len(rects))
			total := 0
			var buf bytes.Buffer
			for _, r := range rects {
				buf.Reset()
				sub := curr.SubImage(r.Add(b.Min))
				if err := jpeg.Encode(&buf, sub, &jpeg.Options{Quality: quality}); err != nil {
					return DeltaFrame{}, err
				}
				raw := make([]byte, buf.Len())
				copy(raw, buf.Bytes())
				patches = append(patches, DeltaPatch{
					X:    r.Min.X,
					Y:    r.Min.Y,
					W:    r.Dx(),
					H:    r.Dy(),
					Data: raw,
				})
				total += len(raw)
			}
			return DeltaFrame{
				Changed:    true,
				Full:       false,
				W:          w,
				H:          h,
				MIME:       "image/jpeg",
				Patches:    patches,
				TotalBytes: total,
			}, nil
		}
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, curr, &jpeg.Options{Quality: quality}); err != nil {
		return DeltaFrame{}, err
	}
	raw := buf.Bytes()
	return DeltaFrame{
		Changed:    true,
		Full:       true,
		W:          w,
		H:          h,
		MIME:       "image/jpeg",
		Patches:    []DeltaPatch{{X: 0, Y: 0, W: w, H: h, Data: raw}},
		TotalBytes: len(raw),
	}, nil
}

// findDirtyRects detects changed 32x32 tiles and greedily merges adjacent tiles
// horizontally and vertically into a small set of non-overlapping rectangles.
func findDirtyRects(prev, curr *image.RGBA, w, h int) ([]image.Rectangle, int) {
	cols := (w + deltaTileSize - 1) / deltaTileSize
	rows := (h + deltaTileSize - 1) / deltaTileSize
	dirty := make([]bool, cols*rows)
	dirtyCount := 0

	for ty := 0; ty < rows; ty++ {
		y0 := ty * deltaTileSize
		y1 := min(h, y0+deltaTileSize)
		for tx := 0; tx < cols; tx++ {
			x0 := tx * deltaTileSize
			x1 := min(w, x0+deltaTileSize)
			if tileChanged(prev, curr, x0, y0, x1, y1) {
				dirty[ty*cols+tx] = true
				dirtyCount++
			}
		}
	}
	if dirtyCount == 0 {
		return nil, 0
	}

	// Merge contiguous dirty tiles horizontally in each row, then vertically
	// across rows that share the exact same horizontal span.
	type span struct{ x0, x1, y0, y1 int }
	var active []span
	var merged []span

	for ty := 0; ty < rows; ty++ {
		var rowSpans []span
		tx := 0
		for tx < cols {
			if !dirty[ty*cols+tx] {
				tx++
				continue
			}
			start := tx
			for tx < cols && dirty[ty*cols+tx] {
				tx++
			}
			rowSpans = append(rowSpans, span{x0: start, x1: tx, y0: ty, y1: ty + 1})
		}

		// Match rowSpans against active spans from the previous row.
		nextActive := make([]span, 0, len(rowSpans))
		usedPrev := make([]bool, len(active))
		for _, rs := range rowSpans {
			matched := false
			for i, a := range active {
				if !usedPrev[i] && a.x0 == rs.x0 && a.x1 == rs.x1 {
					a.y1 = rs.y1
					nextActive = append(nextActive, a)
					usedPrev[i] = true
					matched = true
					break
				}
			}
			if !matched {
				nextActive = append(nextActive, rs)
			}
		}
		for i, a := range active {
			if !usedPrev[i] {
				merged = append(merged, a)
			}
		}
		active = nextActive
	}
	merged = append(merged, active...)

	rects := make([]image.Rectangle, 0, len(merged))
	totalArea := 0
	for _, s := range merged {
		r := image.Rect(
			s.x0*deltaTileSize,
			s.y0*deltaTileSize,
			min(w, s.x1*deltaTileSize),
			min(h, s.y1*deltaTileSize),
		)
		rects = append(rects, r)
		totalArea += r.Dx() * r.Dy()
	}

	// If fragmented into more than deltaMaxPatches, collapse into the tight bounding box
	// so the caller can decide whether bounding-box patch or full keyframe is better.
	if len(rects) > deltaMaxPatches {
		box := rects[0]
		for _, r := range rects[1:] {
			box = box.Union(r)
		}
		return []image.Rectangle{box}, box.Dx() * box.Dy()
	}
	return rects, totalArea
}

func tileChanged(prev, curr *image.RGBA, x0, y0, x1, y1 int) bool {
	hits := 0
	pMin, cMin := prev.Bounds().Min, curr.Bounds().Min
	for y := y0; y < y1; y += deltaSampleStride {
		pRow := prev.Pix[(y)*prev.Stride:]
		cRow := curr.Pix[(y)*curr.Stride:]
		_ = pMin
		_ = cMin
		for x := x0; x < x1; x += deltaSampleStride {
			off := x * 4
			dr := int(cRow[off]) - int(pRow[off])
			if dr < 0 {
				dr = -dr
			}
			dg := int(cRow[off+1]) - int(pRow[off+1])
			if dg < 0 {
				dg = -dg
			}
			db := int(cRow[off+2]) - int(pRow[off+2])
			if db < 0 {
				db = -db
			}
			if dr+dg+db >= deltaColorThresh {
				hits++
				if hits >= deltaTileMinHits {
					return true
				}
			}
		}
	}
	return false
}
