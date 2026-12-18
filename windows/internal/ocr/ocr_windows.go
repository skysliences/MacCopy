package ocr

import (
	"context"
	"errors"
	"fmt"
	"image"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ErrUnavailable indicates missing WinRT classes or a missing OCR language pack.
var ErrUnavailable = errors.New("Windows OCR or a matching local language pack is unavailable")

// WinRT interfaces and slots below follow the Windows SDK's windows.media.ocr.h,
// windows.graphics.imaging.h, windows.security.cryptography.h and asyncinfo.h.
// IUnknown occupies slots 0–2, IInspectable occupies 3–5.
var (
	combase      = windows.NewLazySystemDLL("combase.dll")
	roInit       = combase.NewProc("RoInitialize")
	roUninit     = combase.NewProc("RoUninitialize")
	roFactory    = combase.NewProc("RoGetActivationFactory")
	createString = combase.NewProc("WindowsCreateString")
	deleteString = combase.NewProc("WindowsDeleteString")
	stringBuffer = combase.NewProc("WindowsGetStringRawBuffer")
	copyMemory   = windows.NewLazySystemDLL("ntdll.dll").NewProc("RtlMoveMemory")
	iidAsyncInfo = windows.GUID{Data1: 0x36, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
)

type object struct {
	methods *[11]uintptr
}

func (o *object) addr() uintptr { return uintptr(unsafe.Pointer(o)) }

func (o *object) release() { syscall.SyscallN(o.methods[2], o.addr()) }

//go:uintptrescapes
func (o *object) call(index int, args ...uintptr) error {
	hr, _, _ := syscall.SyscallN(o.methods[index], append([]uintptr{o.addr()}, args...)...)
	return check(hr)
}

func check(hr uintptr) error {
	if int32(hr) < 0 {
		return fmt.Errorf("WinRT HRESULT 0x%08x", uint32(hr))
	}
	return nil
}

func factory(class, iid string) (*object, error) {
	id, err := windows.GUIDFromString(iid)
	if err != nil {
		return nil, err
	}
	chars := windows.StringToUTF16(class)
	var name uintptr
	hr, _, _ := createString.Call(uintptr(unsafe.Pointer(&chars[0])), uintptr(len(chars)-1), uintptr(unsafe.Pointer(&name)))
	if err := check(hr); err != nil {
		return nil, err
	}
	defer deleteString.Call(name)
	var obj *object
	hr, _, _ = roFactory.Call(name, uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&obj)))
	if err := check(hr); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrUnavailable, class, err)
	}
	return obj, nil
}

// Recognize must be called on a worker goroutine, outside the UI apartment.
// It processes the image in memory using the user's first available OCR
// language. Windows may deny OCR to unpackaged desktop applications.
func Recognize(ctx context.Context, data []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := roInit.Call(1) // RO_INIT_MULTITHREADED
	if err := check(hr); err != nil {
		return "", err
	}
	defer roUninit.Call()

	statics, err := factory("Windows.Media.Ocr.OcrEngine", "{5BFFA85A-3384-3540-9940-699120D428A8}")
	if err != nil {
		return "", err
	}
	defer statics.release()
	var engine *object
	if err := statics.call(10, uintptr(unsafe.Pointer(&engine))); err != nil { // TryCreateFromUserProfileLanguages
		return "", fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if engine == nil {
		return "", ErrUnavailable
	}
	defer engine.release()
	var limit uint32
	if err := statics.call(6, uintptr(unsafe.Pointer(&limit))); err != nil { // MaxImageDimension
		return "", err
	}
	gray, err := raster(data, int(limit))
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	bmp, err := bitmap(gray)
	if err != nil {
		return "", err
	}
	defer bmp.release()
	var op *object
	if err := engine.call(6, bmp.addr(), uintptr(unsafe.Pointer(&op))); err != nil { // RecognizeAsync
		return "", err
	}
	defer op.release()
	return await(ctx, op)
}

func bitmap(gray *image.Gray) (*object, error) {
	buffers, err := factory("Windows.Security.Cryptography.CryptographicBuffer", "{320B7E22-3CB0-4CDF-8663-1D28910065EB}")
	if err != nil {
		return nil, err
	}
	defer buffers.release()
	var buf *object
	// CreateFromByteArray copies the samples, so WinRT never keeps Go memory.
	if err := buffers.call(9, uintptr(len(gray.Pix)), uintptr(unsafe.Pointer(&gray.Pix[0])), uintptr(unsafe.Pointer(&buf))); err != nil {
		return nil, err
	}
	defer buf.release()
	images, err := factory("Windows.Graphics.Imaging.SoftwareBitmap", "{DF0385DB-672F-4A9D-806E-C2442F343E86}")
	if err != nil {
		return nil, err
	}
	defer images.release()
	const gray8 = 62
	var bmp *object
	// ISoftwareBitmapStatics.CreateCopyFromBuffer
	err = images.call(9, buf.addr(), gray8, uintptr(gray.Rect.Dx()), uintptr(gray.Rect.Dy()), uintptr(unsafe.Pointer(&bmp)))
	return bmp, err
}

func await(ctx context.Context, op *object) (string, error) {
	var info *object
	if err := op.call(0, uintptr(unsafe.Pointer(&iidAsyncInfo)), uintptr(unsafe.Pointer(&info))); err != nil {
		return "", err
	}
	defer info.release()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		var status int32
		if err := info.call(7, uintptr(unsafe.Pointer(&status))); err != nil { // IAsyncInfo.Status
			return "", err
		}
		if status != 0 { // GetResults propagates an error if the operation failed.
			break
		}
		select {
		case <-ctx.Done():
			_ = info.call(9) // IAsyncInfo.Cancel
			return "", ctx.Err()
		case <-ticker.C:
		}
	}
	var result *object
	if err := op.call(8, uintptr(unsafe.Pointer(&result))); err != nil { // GetResults
		return "", err
	}
	defer result.release()
	var text uintptr
	if err := result.call(8, uintptr(unsafe.Pointer(&text))); err != nil { // IOcrResult.Text
		return "", err
	}
	return takeString(text)
}

// takeString consumes a WinRT HSTRING. Copy before releasing the native memory.
func takeString(text uintptr) (string, error) {
	defer deleteString.Call(text)
	var n uint32
	src, _, _ := stringBuffer.Call(text, uintptr(unsafe.Pointer(&n)))
	if n == 0 {
		return "", nil
	}
	if n > 1<<20 || src == 0 {
		return "", errors.New("invalid OCR result size")
	}
	chars := make([]uint16, n)
	copyMemory.Call(uintptr(unsafe.Pointer(&chars[0])), src, uintptr(n)*2)
	return windows.UTF16ToString(chars), nil
}
