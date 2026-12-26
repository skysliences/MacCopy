package main

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const floatingClass = "MochiClip.Local.FloatingIcon"

type floatingIcon struct {
	hwnd                              uintptr
	bounds                            rect
	transparency                      int
	hot, pressed, dragged, untilLeave bool
	start, offset                     point
}

func (a *application) createFloatingIcon() error {
	var instance windows.Handle
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance); err != nil {
		return err
	}
	cursor, _, _ := user.NewProc("LoadCursorW").Call(0, 32649) // IDC_HAND
	c := winClass{proc: windows.NewCallback(a.floatingProc), name: wide(floatingClass), cursor: cursor, instance: uintptr(instance)}
	c.size = uint32(unsafe.Sizeof(c))
	if atom, _, err := user.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&c))); atom == 0 {
		return err
	}
	// WS_EX_LAYERED | WS_EX_TOOLWINDOW | WS_EX_TOPMOST | WS_EX_NOACTIVATE.
	// Transparent pixels pass through. The painted icon remains interactive.
	h, _, err := user.NewProc("CreateWindowExW").Call(0x08080088, uintptr(unsafe.Pointer(c.name)), uintptr(unsafe.Pointer(wide(displayName))), 0x80000000, 0, 0, 1, 1, 0, 0, c.instance, 0)
	if h == 0 {
		user.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(c.name)), c.instance)
		return err
	}
	a.floating.hwnd = h
	return nil
}

func (a *application) destroyFloatingIcon() {
	a.cancelHover()
	killTimer.Call(a.hwnd, dragTimer)
	if a.floating.hwnd != 0 {
		user.NewProc("DestroyWindow").Call(a.floating.hwnd)
		a.floating = floatingIcon{}
	}
}

func (a *application) syncFloatingIcon() {
	if a.hover.source == floatingHover {
		a.dismissHover()
	}
	f := &a.floating
	killTimer.Call(a.hwnd, dragTimer)
	f.transparency = a.cfg.FloatingIconTransparency
	f.hot, f.pressed, f.dragged, f.untilLeave = false, false, false, false
	if !a.cfg.Setup || !a.cfg.ShowFloatingIcon {
		if f.hwnd != 0 {
			showWindow.Call(f.hwnd, 0)
		}
		return
	}
	if f.hwnd == 0 {
		if err := a.createFloatingIcon(); err != nil {
			a.warn("无法创建悬浮图标，" + err.Error())
			return
		}
	}
	pos := a.cfg.IconPosition
	work, dpi := monitorAt(point{pos.X, pos.Y})
	r := iconBounds(pos, work, dpi, a.cfg.FloatingIconSize)
	if err := f.paint(r); err != nil {
		showWindow.Call(f.hwnd, 0)
		a.warn("无法绘制悬浮图标，" + err.Error())
		return
	}
	showWindow.Call(f.hwnd, 8) // SW_SHOWNA
}

func (f *floatingIcon) paint(r rect) error {
	opacity := floatingAlpha(f.transparency, f.hot)
	if err := drawFloatingIcon(f.hwnd, r.left, r.top, r.right-r.left, opacity); err != nil {
		return err
	}
	f.bounds = r
	return nil
}

func (f *floatingIcon) highlight(active bool) {
	if f.hot == active || f.bounds == (rect{}) {
		return
	}
	f.hot = active
	if active {
		track := struct {
			size, flags uint32
			hwnd        uintptr
			delay       uint32
		}{flags: 2, hwnd: f.hwnd} // TME_LEAVE
		track.size = uint32(unsafe.Sizeof(track))
		user.NewProc("TrackMouseEvent").Call(uintptr(unsafe.Pointer(&track)))
	}
	_ = f.paint(f.bounds)
}

func (a *application) floatingProc(h, msg, w, l uintptr) uintptr {
	f := &a.floating
	switch msg {
	case 0x21: // WM_MOUSEACTIVATE
		return 3 // MA_NOACTIVATE
	case 0x200: // WM_MOUSEMOVE
		if !f.pressed && a.cfg.ShowFloatingIcon {
			f.highlight(true)
			if !f.untilLeave {
				a.armHover(floatingHover)
			}
		}
	case 0x2a3: // WM_MOUSELEAVE
		if a.hover.source == floatingHover && !a.hover.shown {
			a.cancelHover()
		}
		f.untilLeave = false
		f.highlight(false)
	case 0x201: // WM_LBUTTONDOWN
		if a.inMenu || f.pressed {
			return 0
		}
		if !a.hover.shown {
			a.cancelHover()
		}
		f.start = cursorPosition()
		c := f.bounds.center()
		f.offset = point{c.x - f.start.x, c.y - f.start.y}
		f.pressed, f.dragged = true, false
		// A background window cannot reliably capture the mouse outside its
		// bounds. Sample only for the duration of this explicit left drag.
		if ok, _, _ := setTimer.Call(a.hwnd, dragTimer, 16, 0); ok == 0 {
			f.pressed = false
		}
	case 0x202: // WM_LBUTTONUP
		a.finishIconDrag()
	case 0x205: // WM_RBUTTONUP
		if !a.dialog && !a.inMenu && !f.pressed {
			a.open("appearance")
		}
	case 0x2e0: // WM_DPICHANGED
		if !f.pressed && h == f.hwnd {
			a.enqueue(func() { a.syncFloatingIcon() })
		}
	case 0x10: // WM_CLOSE: only the settings switch controls visibility
		return 0
	default:
		result, _, _ := defaultProc.Call(h, msg, w, l)
		return result
	}
	return 0
}

func (a *application) tickIconDrag() {
	f := &a.floating
	if !f.pressed {
		return
	}
	key := uintptr(1)
	if swap, _, _ := getSystemMetrics.Call(23); swap != 0 {
		key = 2
	}
	if state, _, _ := keyState.Call(key); state&0x8000 == 0 {
		a.finishIconDrag()
		return
	}
	a.moveIcon(cursorPosition())
}

func (a *application) moveIcon(p point) {
	f := &a.floating
	work, dpi := monitorAt(p)
	if !f.dragged {
		d := scaleForDPI(4, dpi)
		if dx, dy := p.x-f.start.x, p.y-f.start.y; dx > -d && dx < d && dy > -d && dy < d {
			return
		}
		f.dragged = true
		a.dismissHover()
	}
	next := iconBounds(iconPosition{true, p.x + f.offset.x, p.y + f.offset.y}, work, dpi, a.cfg.FloatingIconSize)
	if next == f.bounds {
		return
	}
	if next.right-next.left != f.bounds.right-f.bounds.left {
		_ = f.paint(next)
		return
	}
	// Moving an existing bitmap needs no redraw or allocation.
	if ok, _, _ := setPos.Call(f.hwnd, 0, uintptr(next.left), uintptr(next.top), 0, 0, 0x15); ok != 0 {
		f.bounds = next
	}
}

func (a *application) finishIconDrag() {
	f := &a.floating
	if !f.pressed {
		return
	}
	killTimer.Call(a.hwnd, dragTimer)
	p := cursorPosition()
	a.moveIcon(p)
	f.pressed = false
	f.untilLeave = f.bounds.contains(p)
	f.highlight(f.untilLeave)
	if !f.dragged {
		if !a.dialog {
			a.toggle()
		}
		return
	}
	c := f.bounds.center()
	a.cfg.IconPosition = iconPosition{true, c.x, c.y}
	if err := a.cfg.persist(a.root); err != nil {
		a.warn(fmt.Sprintf("无法保存悬浮图标位置，%v", err))
	}
}
