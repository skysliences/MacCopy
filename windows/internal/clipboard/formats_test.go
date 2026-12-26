package clipboard

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"slices"
	"testing"

	"mochiclip/internal/model"
)

func TestUnicode(t *testing.T) {
	const text = "试试 🧑🏽‍💻\r\nΩ\t  "
	b := wideText(text)
	if got := readWideText(append(b, 1, 2, 3)); got != text {
		t.Fatalf("text = %q", got)
	}
	if readWideText(b[:len(b)-1]) != "" || wideText("a\x00b") != nil {
		t.Fatal("accepted an unterminated or embedded-NUL string")
	}
}

func TestFileDrop(t *testing.T) {
	want := []string{"C:\\我的图片\\示例🦋.png", "\\\\server\\folder name\\x.txt"}
	data := fileDrop(want)
	if got := readFileDrop(data, nil); !slices.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
	for i := 0; i < len(data); i++ {
		if got := readFileDrop(data[:i], nil); len(got) != 0 {
			t.Fatalf("truncated file list accepted at %d", i)
		}
	}
	le.PutUint32(data, 0xffffffff)
	if got := readFileDrop(data, nil); len(got) != 0 {
		t.Fatalf("bad offset, got %v", got)
	}
	ansi := make([]byte, dropHeader)
	le.PutUint32(ansi, dropHeader)
	ansi = append(ansi, "x.txt\x00y.txt\x00\x00"...)
	got := readFileDrop(ansi, func(b []byte) string { return string(b) })
	if !slices.Equal(got, []string{"x.txt", "y.txt"}) {
		t.Fatal(got)
	}
	if fileDrop([]string{"x.txt", ""}) != nil || fileDrop([]string{"a\x00b"}) != nil {
		t.Fatal("invalid file name was accepted")
	}
}

func TestPackedDIB(t *testing.T) {
	// Two differently colored 24-bit rows with DWORD padding.
	original := image.NewRGBA(image.Rect(0, 0, 1, 2))
	original.Set(0, 0, color.RGBA{255, 15, 0, 255})
	original.Set(0, 1, color.RGBA{0, 32, 255, 255})
	var out bytes.Buffer
	if err := png.Encode(&out, original); err != nil {
		t.Fatal(err)
	}
	_, unpadded := readPNG(append(bytes.Clone(out.Bytes()), 4, 3, 2, 1))
	if !bytes.Equal(unpadded, out.Bytes()) {
		t.Fatal("HGLOBAL padding remained in PNG")
	}
	dib, err := dibFromPNG(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(dib) != 48 || le.Uint16(dib[14:]) != 24 {
		t.Fatal("expected 24-bit DIB")
	}
	for _, topDown := range []bool{false, true} {
		if topDown {
			le.PutUint32(dib[8:], 0xfffffffe)
			copy(dib[40:], []byte{0, 15, 255, 0, 255, 32, 0, 0})
		}
		got, _ := readPNG(pngFromDIB(dib))
		if got == nil || got.Bounds() != original.Bounds() {
			t.Fatal("invalid DIB round trip")
		}
		for y := range 2 {
			if got.At(0, y) != original.At(0, y) {
				t.Errorf("topDown=%v: pixel %d changed", topDown, y)
			}
		}
	}
}

func TestDIBMasks(t *testing.T) {
	for _, header := range []int{40, 108, 124} {
		dib := make([]byte, max(52, header))
		le.PutUint32(dib, uint32(header))
		le.PutUint32(dib[4:], 1)
		le.PutUint32(dib[8:], 1)
		le.PutUint16(dib[12:], 1)
		le.PutUint16(dib[14:], 32)
		le.PutUint32(dib[16:], 3)
		le.PutUint32(dib[40:], 0xff0000)
		le.PutUint32(dib[44:], 0xff00)
		le.PutUint32(dib[48:], 0xff)
		dib = append(dib, 1, 2, 3, 75)
		got, _ := readPNG(pngFromDIB(dib))
		if got == nil || got.At(0, 0) != (color.RGBA{3, 2, 1, 255}) {
			t.Fatalf("missing RGBX pixel in header %d", header)
		}
		if header > 40 {
			le.PutUint32(dib[52:], 0xff000000)
			got, _ := readPNG(pngFromDIB(dib))
			if got == nil || got.At(0, 0) != (color.NRGBA{3, 2, 1, 75}) {
				t.Fatalf("missing alpha in header %d", header)
			}
		}
		for i := 0; i < len(dib); i++ {
			if pngFromDIB(dib[:i]) != nil {
				t.Fatal("accepted truncated DIB")
			}
		}
		le.PutUint32(dib[4:], 0x7fffffff)
		if pngFromDIB(dib) != nil {
			t.Fatal("accepted huge DIB")
		}
	}
}

func TestPlainCopy(t *testing.T) {
	c := model.Content{Kind: "text", Text: "hi", HTML: []byte("<b>hi</b>"), RTF: []byte("{\\rtf1 hi}")}
	p, err := encode(c, false)
	if err != nil || readWideText(p.text) != c.Text || string(p.html) != string(c.HTML)+"\x00" || string(p.rtf) != string(c.RTF)+"\x00" {
		t.Fatalf("rich formats lost: %+v, %v", p, err)
	}
	p, err = encode(c, true)
	if err != nil || readWideText(p.text) != c.Text || p.html != nil || p.rtf != nil {
		t.Fatalf("didn't remove formatting: %+v, %v", p, err)
	}
	c.Text = ""
	if p, err = encode(c, true); err != nil || p.html == nil || p.rtf == nil {
		t.Fatal("lost rich-only clipboard data")
	}
	c = model.Content{Kind: "files", Text: "x", Files: []string{"x"}}
	if p, err = encode(c, true); err != nil || !slices.Equal(readFileDrop(p.files, nil), c.Files) {
		t.Fatal("plain copy lost file references")
	}
	for _, bad := range []model.Content{{}, {Text: "a\x00b"}, {PNG: []byte{0xff}}, {Kind: "files", Files: []string{""}}} {
		if _, err := encode(bad, false); err == nil {
			t.Errorf("accepted broken payload: %+v", bad)
		}
	}
}

func FuzzClipboardFormats(f *testing.F) {
	f.Add(fileDrop([]string{"a", "b"}))
	f.Add(wideText("数据"))
	f.Add([]byte{40, 0, 0, 0})
	f.Fuzz(func(t *testing.T, data []byte) {
		readFileDrop(data, func(b []byte) string { return string(b) })
		readWideText(data)
		pngFromDIB(data)
		readPNG(data)
	})
}
