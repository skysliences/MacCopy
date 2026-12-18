package main

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"sync"

	"golang.org/x/image/draw"
)

// Win32 takes opacity rather than transparency. Keep one fifth of the
// configured transparency on hover, preserving the original 70%/94% opacity.
func floatingAlpha(transparency int, hovered bool) byte {
	scale := 100
	if hovered {
		scale *= 5
	}
	return byte(((scale-transparency)*255 + scale/2) / scale)
}

// Moving the window or changing its opacity reuses the same immutable bitmap.
// Keep only the latest DPI-adjusted size.
var floatingBitmap struct {
	sync.Mutex
	size   int32
	pixels []byte
}

func floatingPixels(size int32) ([]byte, error) {
	if size <= 0 || size > 1024 {
		return nil, errors.New("悬浮图标尺寸无效")
	}
	floatingBitmap.Lock()
	defer floatingBitmap.Unlock()
	if floatingBitmap.size != size {
		src, err := png.Decode(bytes.NewReader(iconPNG))
		if err != nil {
			return nil, err
		}
		pixels := iconBGRA(src, int(size))
		if pixels == nil {
			return nil, errors.New("悬浮图标没有可见内容")
		}
		floatingBitmap.pixels, floatingBitmap.size = pixels, size
	}
	return floatingBitmap.pixels, nil
}

// Use the same crop for the appearance preview and the native window.
func scaledIcon(src image.Image, size int) *image.RGBA {
	// Ignore the faint exterior shadow when finding the icon's footprint.
	// Keep the original alpha inside the crop, including the rounded corners.
	var crop image.Rectangle
	b := src.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := src.At(x, y).RGBA(); a >= 0x4000 {
				crop = crop.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if crop.Empty() {
		return nil
	}
	side := max(crop.Dx(), crop.Dy())
	crop.Min = crop.Min.Sub(image.Pt((side-crop.Dx())/2, (side-crop.Dy())/2))
	crop.Max = crop.Min.Add(image.Pt(side, side))

	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, crop, draw.Src, nil)
	return dst
}

func floatingPreviewPNG() []byte {
	src, err := png.Decode(bytes.NewReader(iconPNG))
	if err == nil {
		var buf bytes.Buffer
		if dst := scaledIcon(src, 192); dst != nil && png.Encode(&buf, dst) == nil {
			return buf.Bytes()
		}
	}
	return iconPNG
}

func iconBGRA(src image.Image, size int) []byte {
	dst := scaledIcon(src, size)
	if dst == nil {
		return nil
	}
	// image.RGBA is already premultiplied. Only the channel order differs
	// from the top-down, 32-bit DIB used by UpdateLayeredWindow.
	p := dst.Pix
	for i := 0; i < len(p); i += 4 {
		p[i], p[i+2] = p[i+2], p[i]
	}
	return p
}
