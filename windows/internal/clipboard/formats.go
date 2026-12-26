// Package clipboard converts between Win32 clipboard formats and local history.
package clipboard

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/png"
	"io"
	"strings"
	"unicode/utf16"

	"golang.org/x/image/bmp"

	"mochiclip/internal/model"
)

// Both GlobalSize and the dimensions in an image header are untrusted.
// Bound the compressed data and the decoded allocation independently.
const (
	maxTextBytes  = 16 << 20
	maxImageBytes = 64 << 20
	maxPixels     = 16 << 20
	maxFiles      = 16384
	dropHeader    = 20 // DROPFILES, identical on 32- and 64-bit Windows
)

var le = binary.LittleEndian

func wideText(s string) []byte {
	if strings.IndexByte(s, 0) >= 0 || len(s) > maxTextBytes*2 {
		return nil
	}
	units := utf16.Encode([]rune(s))
	if 2*(len(units)+1) > maxTextBytes {
		return nil
	}
	data := make([]byte, 2*(len(units)+1))
	for i, u := range units {
		le.PutUint16(data[i*2:], u)
	}
	return data
}

func readWideText(data []byte) string {
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = le.Uint16(data[2*i:])
		if units[i] == 0 {
			return string(utf16.Decode(units[:i]))
		}
	}
	return "" // Missing terminator. Do not read past an HGLOBAL allocation.
}

// CF_HDROP stores a file list with a second NUL after the final path.
// Never open or resolve a path (including network shares) while recording.
func fileDrop(paths []string) []byte {
	if len(paths) == 0 || len(paths) > maxFiles {
		return nil
	}
	data := make([]byte, dropHeader)
	le.PutUint32(data, dropHeader)
	le.PutUint32(data[16:], 1) // fWide
	for _, path := range paths {
		name := wideText(path)
		if len(name) <= 2 || len(data)+len(name)+2 > maxTextBytes {
			return nil
		}
		data = append(data, name...)
	}
	return append(data, 0, 0)
}

func readFileDrop(data []byte, decodeANSI func([]byte) string) []string {
	if len(data) < dropHeader {
		return nil
	}
	start := int(le.Uint32(data))
	step := 1
	if le.Uint32(data[16:]) != 0 {
		step = 2
	}
	if start < dropHeader || start%step != 0 {
		return nil
	}
	var paths []string
	for i := start; i+step <= len(data); i += step {
		if data[i] != 0 || step == 2 && data[i+1] != 0 {
			continue
		}
		if i == start {
			return paths
		}
		var name string
		if step == 2 {
			name = readWideText(data[start : i+2])
		} else {
			name = decodeANSI(data[start:i])
		}
		if name == "" || len(paths) >= maxFiles {
			return nil
		}
		paths = append(paths, name)
		start = i + step
	}
	return nil
}

func validSize(width, height int) bool {
	return width > 0 && height > 0 && width <= 32768 && height <= 32768 && width*height <= maxPixels
}

func readPNG(data []byte) (image.Image, []byte) {
	if len(data) > maxImageBytes {
		return nil, nil
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || !validSize(cfg.Width, cfg.Height) {
		return nil, nil
	}
	r := bytes.NewReader(data)
	img, err := png.Decode(r)
	if err != nil {
		return nil, nil
	}
	// Keep the original PNG (including any alpha) up to and including IEND.
	return img, data[:len(data)-r.Len()]
}

// The clipboard contains a packed DIB without the 14-byte BMP file header.
// Build a header for x/image's BMP decoder without copying the pixel buffer.
func pngFromDIB(data []byte) []byte {
	if len(data) < 40 || len(data) > maxImageBytes {
		return nil
	}
	headerSize := int(le.Uint32(data))
	if (headerSize != 40 && headerSize != 108 && headerSize != 124) || headerSize > len(data) {
		return nil
	}
	w, h := int(int32(le.Uint32(data[4:]))), int(int32(le.Uint32(data[8:])))
	if h < 0 {
		h = -h // top-down DIB
	}
	if !validSize(w, h) {
		return nil
	}
	bpp := int(le.Uint16(data[14:]))
	palette := int(le.Uint32(data[32:]))
	switch bpp {
	case 1, 2, 4, 8:
		if palette != 0 && palette != 1<<bpp {
			return nil
		}
		palette = 1 << bpp
	case 24, 32:
		if palette != 0 {
			return nil
		}
	default:
		return nil
	}
	payload := headerSize
	compression := le.Uint32(data[16:])
	if compression == 3 && headerSize == 40 {
		payload += 12 // RGB bit masks follow a BITMAPINFOHEADER
	}
	if payload+4*palette+((w*bpp+31)/32)*4*h > len(data) {
		return nil
	}
	var head [14 + 124]byte
	copy(head[14:], data[:headerSize])
	if compression == 3 {
		// Only accept standard BGRA/BGRX layouts for BI_BITFIELDS.
		if bpp != 32 || le.Uint32(data[40:]) != 0xff0000 || le.Uint32(data[44:]) != 0xff00 || le.Uint32(data[48:]) != 0xff {
			return nil
		}
		le.PutUint32(head[14+16:], 0)
	}
	if bpp == 32 && headerSize >= 108 && le.Uint32(data[52:]) == 0 {
		// V4/V5 with an absent alpha mask is RGBX, not transparent RGBA.
		le.PutUint32(head[14:], 40)
		headerSize = 40
	}
	copy(head[:], "BM")
	le.PutUint32(head[2:], uint32(14+headerSize+len(data)-payload))
	le.PutUint32(head[10:], uint32(14+headerSize+4*palette))
	img, err := bmp.Decode(io.MultiReader(bytes.NewReader(head[:14+headerSize]), bytes.NewReader(data[payload:])))
	if err != nil {
		return nil
	}
	var out bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if enc.Encode(&out, img) != nil || out.Len() > maxImageBytes {
		return nil
	}
	return out.Bytes()
}

func dibFromPNG(data []byte) ([]byte, error) {
	img, _ := readPNG(data)
	if img == nil {
		return nil, errors.New("图片无效或尺寸过大")
	}
	var out bytes.Buffer
	if err := bmp.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes()[14:], nil
}

// Prepare the selected representations before opening the clipboard. Match
// MochiClip's plain-copy mode: only strip formats when text is available.
type payload struct {
	files, png, dib, html, rtf, text []byte
}

func encode(c model.Content, plain bool) (payload, error) {
	var p payload
	if c.Kind == "files" {
		p.files = fileDrop(c.Files)
		if len(p.files) == 0 {
			return p, errors.New("文件列表无效或过大")
		}
		return p, nil
	}
	if c.Text != "" {
		p.text = wideText(c.Text)
		if p.text == nil {
			return p, errors.New("文字无效或过大")
		}
		if plain {
			return p, nil
		}
	}
	if len(c.PNG) != 0 {
		dib, err := dibFromPNG(c.PNG)
		if err != nil {
			return p, err
		}
		p.png, p.dib = c.PNG, dib
	}
	if len(c.HTML) > maxTextBytes || len(c.RTF) > maxTextBytes {
		return p, errors.New("富文本过大")
	}
	if len(c.HTML) != 0 {
		p.html = append(bytes.Clone(c.HTML), 0)
	}
	if len(c.RTF) != 0 {
		p.rtf = append(bytes.Clone(c.RTF), 0)
	}
	if len(p.text)+len(p.png)+len(p.html)+len(p.rtf) == 0 {
		return p, errors.New("无可复制的内容")
	}
	return p, nil
}
