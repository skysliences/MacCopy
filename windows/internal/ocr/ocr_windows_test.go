package ocr

import (
	"context"
	"errors"
	"image"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWinRTString(t *testing.T) {
	for _, want := range []string{"", "MochiClip 剪贴板 🙂"} {
		chars := windows.StringToUTF16(want)
		var s uintptr
		hr, _, _ := createString.Call(uintptr(unsafe.Pointer(&chars[0])), uintptr(len(chars)-1), uintptr(unsafe.Pointer(&s)))
		if err := check(hr); err != nil {
			t.Fatal(err)
		}
		if got, err := takeString(s); err != nil || got != want {
			t.Fatalf("HSTRING returned %q, %v", got, err)
		}
	}
}

func TestRecognizeCanceled(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, err := Recognize(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected immediate cancellation, got %v", err)
	}
}

func TestRecognizeBlankImage(t *testing.T) {
	// Exercise the full WinRT call chain without reading the system clipboard
	// or depending on which recognition language is installed.
	data := sample(t, image.NewNRGBA(image.Rect(0, 0, 321, 128)))
	got, err := Recognize(t.Context(), data)
	if errors.Is(err, ErrUnavailable) {
		t.Skip(err)
	}
	if err != nil || got != "" {
		t.Fatalf("blank image returned %q, %v", got, err)
	}
}
