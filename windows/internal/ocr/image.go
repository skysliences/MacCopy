// Package ocr prepares PNG clipboard images for Windows' local text recognizer.
package ocr

import (
	"bytes"
	"errors"
	"image"
	"image/png"

	"golang.org/x/image/draw"
)

// raster produces tightly packed Gray8 samples for SoftwareBitmap. The size of
// the compressed PNG does not bound the allocation made by png.Decode.
func raster(data []byte, limit int) (*image.Gray, error) {
	if len(data) > 64<<20 || limit < 1 {
		return nil, errors.New("OCR image size out of range")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	w, h := cfg.Width, cfg.Height
	if w < 1 || h < 1 || w > 32768 || h > 32768 || w*h > 16<<20 {
		return nil, errors.New("OCR image dimensions out of range")
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if side := max(w, h); side > limit {
		w, h = max(1, w*limit/side), max(1, h*limit/side)
	}
	gray := image.NewGray(image.Rect(0, 0, w, h))
	// Composite against white so transparent backgrounds stay distinct
	// from black glyphs. Never modify the PNG used for re-copying.
	draw.Draw(gray, gray.Bounds(), image.White, image.Point{}, draw.Src)
	if w == cfg.Width && h == cfg.Height {
		draw.Draw(gray, gray.Bounds(), src, image.Point{}, draw.Over)
	} else {
		draw.ApproxBiLinear.Scale(gray, gray.Bounds(), src, src.Bounds(), draw.Over, nil)
	}
	return gray, nil
}
