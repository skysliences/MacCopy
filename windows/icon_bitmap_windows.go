package main

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iconGDI             = windows.NewLazySystemDLL("gdi32.dll")
	createIconDC        = iconGDI.NewProc("CreateCompatibleDC")
	deleteIconDC        = iconGDI.NewProc("DeleteDC")
	createIconDIB       = iconGDI.NewProc("CreateDIBSection")
	selectIconObject    = iconGDI.NewProc("SelectObject")
	deleteIconObject    = iconGDI.NewProc("DeleteObject")
	updateLayeredWindow = user.NewProc("UpdateLayeredWindow")
)

// BITMAPINFOHEADER with BI_RGB and no color table.
type iconDIBHeader struct {
	size                     uint32
	width, height            int32
	planes, bits             uint16
	compression, imageSize   uint32
	xResolution, yResolution int32
	colors, important        uint32
}

// Called on the window's locked UI thread. UpdateLayeredWindow copies the DIB,
// so the window keeps its pixels after we release the temporary GDI objects.
func drawFloatingIcon(hwnd uintptr, x, y, size int32, opacity byte) error {
	pixels, err := floatingPixels(size)
	if err != nil {
		return err
	}
	dc, _, err := createIconDC.Call(0)
	if dc == 0 {
		return fmt.Errorf("CreateCompatibleDC: %w", err)
	}
	defer deleteIconDC.Call(dc)

	header := iconDIBHeader{
		size:  uint32(unsafe.Sizeof(iconDIBHeader{})),
		width: size, height: -size, planes: 1, bits: 32,
		imageSize: uint32(len(pixels)),
	}
	var bits *byte
	dib, _, err := createIconDIB.Call(dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if dib == 0 {
		return fmt.Errorf("CreateDIBSection: %w", err)
	}
	defer deleteIconObject.Call(dib)
	copy(unsafe.Slice(bits, len(pixels)), pixels)
	old, _, err := selectIconObject.Call(dc, dib)
	if old == 0 || old == ^uintptr(0) {
		return fmt.Errorf("SelectObject: %w", err)
	}
	defer selectIconObject.Call(dc, old)

	const acSrcAlpha, ulwAlpha = 1, 2
	blend := [4]byte{0, 0, opacity, acSrcAlpha}
	dst, extent, src := point{x, y}, point{size, size}, point{}
	ok, _, err := updateLayeredWindow.Call(hwnd, 0,
		uintptr(unsafe.Pointer(&dst)), uintptr(unsafe.Pointer(&extent)), dc,
		uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), ulwAlpha)
	if ok == 0 {
		return fmt.Errorf("UpdateLayeredWindow: %w", err)
	}
	return nil
}
