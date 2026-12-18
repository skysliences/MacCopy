package ocr

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func sample(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestRasterTransparency(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	img.Set(0, 0, color.Black)
	img.Set(1, 0, color.NRGBA{A: 128})
	gray, err := raster(sample(t, img), 1024)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gray.Pix, []byte{0, 127, 255}) {
		t.Fatalf("unexpected grayscale samples %v", gray.Pix)
	}
}

func TestRasterScale(t *testing.T) {
	for _, tc := range []struct{ w, h, wantW, wantH int }{
		{100, 60, 10, 6}, {1, 500, 1, 10}, {4, 8, 4, 8},
	} {
		img := image.NewNRGBA(image.Rect(0, 0, tc.w, tc.h))
		gray, err := raster(sample(t, img), 10)
		if err != nil {
			t.Fatal(err)
		}
		if gray.Bounds() != image.Rect(0, 0, tc.wantW, tc.wantH) || gray.Stride != tc.wantW || gray.Pix[0] != 255 {
			t.Errorf("%+v produced %v, stride %d, background %d", tc, gray.Bounds(), gray.Stride, gray.Pix[0])
		}
	}
}

func TestRasterRejectsMalformedInput(t *testing.T) {
	data := sample(t, image.NewGray(image.Rect(0, 0, 4, 4)))
	for _, damaged := range [][]byte{nil, []byte("invalid"), data[:33]} {
		if _, err := raster(damaged, 10); err == nil {
			t.Error("accepted a corrupt PNG")
		}
	}
	// A valid IHDR declaring an unsafe decoded size must fail before decoding.
	binary.BigEndian.PutUint32(data[16:], 10000)
	binary.BigEndian.PutUint32(data[20:], 10000)
	binary.BigEndian.PutUint32(data[29:], crc32.ChecksumIEEE(data[12:29]))
	if _, err := raster(data, 10); err == nil || err.Error() != "OCR image dimensions out of range" {
		t.Errorf("missing size check: %v", err)
	}
}
