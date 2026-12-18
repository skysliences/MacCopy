package main

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func TestFloatingAlpha(t *testing.T) {
	for _, tc := range []struct {
		transparency int
		rest, hover  byte
	}{
		{0, 255, 255},
		{30, 179, 240}, // same appearance as version 1.2
		{50, 128, 230},
		{90, 26, 209},
	} {
		rest, hover := floatingAlpha(tc.transparency, false), floatingAlpha(tc.transparency, true)
		if rest != tc.rest || hover != tc.hover {
			t.Errorf("%d%% transparency: alpha %d/%d, want %d/%d", tc.transparency, rest, hover, tc.rest, tc.hover)
		}
	}
	for n := 1; n <= 90; n++ {
		rest := floatingAlpha(n, false)
		if rest == 0 || rest >= floatingAlpha(n-1, false) || rest > floatingAlpha(n, true) {
			t.Fatalf("incorrect opacity at %d%%", n)
		}
	}
}

func TestIconBGRACropAndAlpha(t *testing.T) {
	src := image.NewNRGBA(image.Rect(5, 6, 18, 20))
	if iconBGRA(src, 2) != nil {
		t.Fatal("expected transparent source to be rejected")
	}
	src.SetNRGBA(5, 6, color.NRGBA{0, 0, 0, 4}) // faint shadow beyond the icon
	src.SetNRGBA(8, 9, color.NRGBA{255, 0, 0, 128})
	src.SetNRGBA(9, 9, color.NRGBA{0, 0, 255, 255})
	src.SetNRGBA(8, 10, color.NRGBA{255, 255, 255, 0})
	src.SetNRGBA(9, 10, color.NRGBA{0, 255, 0, 64})
	want := []byte{
		0, 0, 128, 128, 255, 0, 0, 255,
		0, 0, 0, 0, 0, 64, 0, 64,
	}
	if got := iconBGRA(src, 2); !bytes.Equal(got, want) {
		t.Fatalf("top-down premultiplied BGRA = %v, want %v", got, want)
	}
}

func TestFloatingPixels(t *testing.T) {
	for _, bad := range []int32{-1, 0, 1 << 30} {
		if _, err := floatingPixels(bad); err == nil {
			t.Fatalf("accepted invalid size %d", bad)
		}
	}
	for _, n := range []int{32, 48, 72, 96, 48} {
		p, err := floatingPixels(int32(n))
		if err != nil || len(p) != n*n*4 {
			t.Fatalf("size %d: %d bytes, %v", n, len(p), err)
		}
		for i := 0; i < len(p); i += 4 {
			if max(p[i], p[i+1], p[i+2]) > p[i+3] {
				t.Fatalf("pixel %d has non-premultiplied colors", i/4)
			}
		}
		alpha := func(x, y int) byte { return p[4*(y*n+x)+3] }
		if alpha(0, 0) > 32 || alpha(n-1, n-1) > 32 || alpha(n/2, n/2) < 250 {
			t.Fatalf("size %d: expected transparent corners and an opaque center", n)
		}
		if min(alpha(1, n/2), alpha(n-2, n/2), alpha(n/2, 1), alpha(n/2, n-2)) < 128 {
			t.Fatalf("size %d: too much transparent padding", n)
		}
	}
}
