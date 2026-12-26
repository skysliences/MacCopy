package clipboard

import (
	"bytes"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"mochiclip/internal/model"
)

const (
	cfDIB         = 8
	cfUnicodeText = 13
	cfHDrop       = 15
	cfDIBV5       = 17
)

var (
	user32      = windows.NewLazySystemDLL("user32.dll")
	kernel32    = windows.NewLazySystemDLL("kernel32.dll")
	open        = user32.NewProc("OpenClipboard")
	closeBoard  = user32.NewProc("CloseClipboard")
	empty       = user32.NewProc("EmptyClipboard")
	getOwner    = user32.NewProc("GetClipboardOwner")
	getSequence = user32.NewProc("GetClipboardSequenceNumber")
	register    = user32.NewProc("RegisterClipboardFormatW")
	available   = user32.NewProc("IsClipboardFormatAvailable")
	getData     = user32.NewProc("GetClipboardData")
	setData     = user32.NewProc("SetClipboardData")
	alloc       = kernel32.NewProc("GlobalAlloc")
	free        = kernel32.NewProc("GlobalFree")
	size        = kernel32.NewProc("GlobalSize")
	lock        = kernel32.NewProc("GlobalLock")
	unlock      = kernel32.NewProc("GlobalUnlock")
	moveMemory  = kernel32.NewProc("RtlMoveMemory")

	selfFormat    = format("io.github.skysliences.mochiclip")
	excludeFormat = format("ExcludeClipboardContentFromMonitorProcessing")
	viewerIgnore  = format("Clipboard Viewer Ignore")
	allowHistory  = format("CanIncludeInClipboardHistory")
	allowCloud    = format("CanUploadToCloudClipboard")
	pngFormat     = format("PNG")
	htmlFormat    = format("HTML Format")
	rtfFormat     = format("Rich Text Format")
)

func format(name string) uintptr {
	p, _ := windows.UTF16PtrFromString(name)
	f, _, _ := register.Call(uintptr(unsafe.Pointer(p)))
	return f
}

// Sequence reads the change counter without opening or reading the clipboard.
func Sequence() uint32 {
	n, _, _ := getSequence.Call()
	return uint32(n)
}

// OpenClipboard and CloseClipboard have to run on the same OS thread. Some
// applications keep the clipboard open briefly after a change notification.
func withClipboard(hwnd uintptr, fn func() error) error {
	if hwnd == 0 {
		return errors.New("剪贴板窗口无效")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for i := 0; ; i++ {
		if ok, _, err := open.Call(hwnd); ok != 0 {
			break
		} else if i >= 8 {
			return fmt.Errorf("无法打开剪贴板: %w", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	defer closeBoard.Call()
	return fn()
}

func has(f uintptr) bool {
	ok, _, _ := available.Call(f)
	return ok != 0
}

// Copy borrowed HGLOBAL data before releasing the clipboard. No unbounded
// pointer-to-string conversions or handles escape this function.
func read(f, limit uintptr) []byte {
	if f == 0 || !has(f) {
		return nil
	}
	h, _, _ := getData.Call(f)
	if h == 0 {
		return nil
	}
	n, _, _ := size.Call(h)
	if n == 0 || n > limit {
		return nil
	}
	p, _, _ := lock.Call(h)
	if p == 0 {
		return nil
	}
	defer unlock.Call(h)
	data := make([]byte, n)
	moveMemory.Call(uintptr(unsafe.Pointer(&data[0])), p, n)
	return data
}

func excluded() bool {
	// Fail closed if a privacy marker could not be registered or decoded.
	if selfFormat == 0 || excludeFormat == 0 || viewerIgnore == 0 || allowHistory == 0 {
		return true
	}
	if has(selfFormat) || has(excludeFormat) || has(viewerIgnore) {
		return true
	}
	if has(allowHistory) {
		flag := read(allowHistory, 64)
		return len(flag) < 4 || le.Uint32(flag) != 1
	}
	return false
}

func ownerPath() string {
	h, _, _ := getOwner.Call()
	if h == 0 {
		h = uintptr(windows.GetForegroundWindow())
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(windows.HWND(h), &pid); err != nil || pid == 0 {
		return ""
	}
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(proc)
	buf := make([]uint16, 32768)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(proc, 0, &buf[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

func ansiString(data []byte) string {
	dst := make([]uint16, len(data))
	n, err := windows.MultiByteToWideChar(windows.GetACP(), 0, &data[0], int32(len(data)), &dst[0], int32(len(dst)))
	if err != nil {
		return ""
	}
	return windows.UTF16ToString(dst[:n])
}

type Options struct {
	Text, Images, Files, Rich bool
	AllowSource               func(string) bool
	Sequence                  uint32 // optional change number captured on WM_CLIPBOARDUPDATE
}

// Read returns zero Content for stale, private, ignored or unsupported copies.
// The caller controls consent. Source rules run before any payload is loaded.
func Read(hwnd uintptr, opts Options) (model.Content, error) {
	var c model.Content
	if !opts.Text && !opts.Images && !opts.Files {
		return c, nil
	}
	var dib, text, files []byte
	err := withClipboard(hwnd, func() error {
		if opts.Sequence != 0 && opts.Sequence != Sequence() || excluded() {
			return nil
		}
		source := ownerPath()
		if opts.AllowSource != nil && !opts.AllowSource(source) {
			return nil
		}
		c.Source = source
		if has(cfHDrop) {
			if opts.Files {
				files = read(cfHDrop, maxTextBytes)
			}
			return nil
		}
		if opts.Images {
			c.PNG = read(pngFormat, maxImageBytes)
			if len(c.PNG) == 0 {
				dib = read(cfDIBV5, maxImageBytes)
				if len(dib) == 0 {
					dib = read(cfDIB, maxImageBytes)
				}
			}
		}
		if opts.Text {
			text = read(cfUnicodeText, maxTextBytes)
			if opts.Rich {
				c.HTML, _, _ = bytes.Cut(read(htmlFormat, maxTextBytes), []byte{0})
				// RTF binary runs can contain interior zero bytes.
				c.RTF = bytes.TrimRight(read(rtfFormat, maxTextBytes), "\x00")
			}
		}
		return nil
	})
	if err != nil {
		return model.Content{}, err
	}
	// Decode only after CloseClipboard to keep other programs responsive.
	if len(files) != 0 {
		c.Files = readFileDrop(files, ansiString)
		if len(c.Files) > 0 {
			c.Kind = "files"
			c.Text = strings.Join(c.Files, "\n")
			return c, nil
		}
	}
	if len(c.PNG) != 0 {
		_, c.PNG = readPNG(c.PNG)
	} else if len(dib) != 0 {
		c.PNG = pngFromDIB(dib)
	}
	c.Text = readWideText(text)
	switch {
	case len(c.PNG) != 0:
		c.Kind = "image"
	case strings.TrimSpace(c.Text) != "" || len(c.HTML)+len(c.RTF) != 0:
		c.Kind = "text"
	default:
		return model.Content{}, nil
	}
	return c, nil
}

// Allocate all formats before EmptyClipboard. Successful SetClipboardData
// transfers ownership to Windows, and only untransferred handles are freed.
type block struct {
	format uintptr
	handle uintptr
}

func (b *block) prepare(data []byte) error {
	if len(data) == 0 || b.format == 0 {
		return errors.New("剪贴板内容为空、过大或格式无效")
	}
	const moveableZeroInit = 0x42
	h, _, err := alloc.Call(moveableZeroInit, uintptr(len(data)))
	if h == 0 {
		return fmt.Errorf("剪贴板分配失败: %w", err)
	}
	b.handle = h
	p, _, err := lock.Call(h)
	if p == 0 {
		return fmt.Errorf("剪贴板内存不可用: %w", err)
	}
	moveMemory.Call(p, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	unlock.Call(h)
	return nil
}

func Write(hwnd uintptr, c model.Content, plain bool) error {
	p, err := encode(c, plain)
	if err != nil {
		return err
	}
	// Offer high-fidelity formats before text. Explicitly opt out of cloud
	// synchronization on every local replay.
	formats := [...]struct {
		format uintptr
		data   []byte
	}{
		{selfFormat, []byte{1}}, {allowCloud, make([]byte, 4)},
		{cfHDrop, p.files}, {pngFormat, p.png}, {cfDIB, p.dib},
		{htmlFormat, p.html}, {rtfFormat, p.rtf}, {cfUnicodeText, p.text},
	}
	blocks := make([]block, 0, len(formats))
	defer func() {
		for _, b := range blocks {
			if b.handle != 0 {
				free.Call(b.handle)
			}
		}
	}()
	for _, f := range formats {
		if len(f.data) == 0 {
			continue
		}
		blocks = append(blocks, block{format: f.format})
		if err := blocks[len(blocks)-1].prepare(f.data); err != nil {
			return err
		}
	}
	return withClipboard(hwnd, func() error {
		if ok, _, err := empty.Call(); ok == 0 {
			return fmt.Errorf("无法清空剪贴板: %w", err)
		}
		for i, b := range blocks {
			if ok, _, err := setData.Call(b.format, b.handle); ok == 0 {
				return fmt.Errorf("无法写入剪贴板: %w", err)
			}
			blocks[i].handle = 0
		}
		return nil
	})
}
