package main

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// IDs 1 and 2 are used by the paste queue. Both timers below are idle until
// Windows reports a mouse move over an icon or an explicit drag.
const (
	hoverTimer = 3
	dragTimer  = 4
)

var (
	trayRect      = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconGetRect")
	getWindowRect = user.NewProc("GetWindowRect")
)

type trayIdentifier struct {
	size   uint32
	window uintptr
	id     uint32
	guid   windows.GUID
}

func windowBounds(h uintptr) (r rect) {
	getWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
	return r
}

func (a *application) trayBounds(p point) rect {
	id := trayIdentifier{window: a.hwnd, id: 1}
	id.size = uint32(unsafe.Sizeof(id))
	var r rect
	hr, _, _ := trayRect.Call(uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&r)))
	// Explorer can deliver a move after the cursor has already left.
	// Keep the real bounds so armHover can reject that stale notification.
	if int32(hr) >= 0 && r.right > r.left && r.bottom > r.top {
		return r
	}
	// The overflow flyout may not have a rectangle during its animation.
	return rect{p.x - 9, p.y - 9, p.x + 10, p.y + 10}
}

func (a *application) armHover(source hoverSource) {
	if !a.ready || !a.cfg.Setup || a.dialog || a.inMenu || a.floating.pressed {
		return
	}
	if a.hover.source == source {
		return
	}
	if a.visible && !a.hover.shown {
		return
	}
	if a.hover.source != noHover {
		a.dismissHover()
	}
	p := cursorPosition()
	var bounds rect
	if source == floatingHover {
		if !a.cfg.ShowFloatingIcon || a.floating.hwnd == 0 {
			return
		}
		bounds = a.floating.bounds
	} else {
		bounds = a.trayBounds(p)
	}
	if !bounds.contains(p) || mouseButtonDown() {
		return
	}
	a.hover = hoverState{source: source, anchor: bounds, entered: time.Now()}
	if ok, _, _ := setTimer.Call(a.hwnd, hoverTimer, 40, 0); ok == 0 {
		a.cancelHover()
	}
}

func mouseButtonDown() bool {
	for _, key := range []uintptr{1, 2, 4} {
		if state, _, _ := keyState.Call(key); state&0x8000 != 0 {
			return true
		}
	}
	return false
}

func (a *application) tickHover() {
	if a.hover.source == noHover {
		return
	}
	if a.dialog || a.inMenu {
		a.cancelHover()
		return
	}
	var panel rect
	if a.hover.shown {
		panel = windowBounds(a.hwnd)
	} else if mouseButtonDown() {
		a.cancelHover()
		return
	}
	switch a.hover.update(time.Now(), cursorPosition(), panel) {
	case hoverShow:
		// Unlike manual activation, hovering must not move the insertion
		// point away from the document the user is currently working in.
		a.rememberTarget()
		a.visible = true
		a.preview = a.cfg.Preview
		a.layout(true)
		a.web.Show()
		showWindow.Call(a.hwnd, 4) // SW_SHOWNOACTIVATE
		a.emit("hover", nil)
	case hoverStop:
		a.dismissHover()
	}
}

func (a *application) cancelHover() {
	if a.hover.source == noHover {
		return
	}
	killTimer.Call(a.hwnd, hoverTimer)
	a.hover = hoverState{}
}

func (a *application) dismissHover() {
	if a.hover.shown {
		a.hide()
	} else {
		a.cancelHover()
	}
}
