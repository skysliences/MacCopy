package main

import "time"

// Coordinates use signed physical pixels in the Windows virtual desktop.
type point struct{ x, y int32 }
type rect struct{ left, top, right, bottom int32 }
type iconPosition struct {
	Placed bool  `json:"placed"`
	X      int32 `json:"x"`
	Y      int32 `json:"y"`
}

func (r rect) center() point { return point{r.left + (r.right-r.left)/2, r.top + (r.bottom-r.top)/2} }
func (r rect) contains(p point) bool {
	return p.x >= r.left && p.x < r.right && p.y >= r.top && p.y < r.bottom
}
func (r rect) overlaps(s rect) bool {
	return r.left < s.right && r.right > s.left && r.top < s.bottom && r.bottom > s.top
}
func (r rect) place(p point, w, h int32) rect {
	w, h = min(w, r.right-r.left), min(h, r.bottom-r.top)
	x := max(r.left, min(p.x, r.right-w))
	y := max(r.top, min(p.y, r.bottom-h))
	return rect{x, y, x + w, y + h}
}

func scaleForDPI(logical int32, dpi uint32) int32 {
	return (logical*int32(dpi) + 48) / 96
}

// The saved center stays fixed through size changes. Clamp it to the closest
// connected screen if a monitor was unplugged or the taskbar moved.
func iconBounds(pos iconPosition, work rect, dpi uint32, logical int) rect {
	size := min(scaleForDPI(int32(logical), dpi), work.right-work.left, work.bottom-work.top)
	if !pos.Placed {
		return work.place(point{work.right - size - scaleForDPI(20, dpi), work.center().y - size/2}, size, size)
	}
	x := max(work.left, min(pos.X, work.right))
	y := max(work.top, min(pos.Y, work.bottom))
	return work.place(point{x - size/2, y - size/2}, size, size)
}

type hoverSource uint8

const (
	noHover hoverSource = iota
	floatingHover
	trayHover
)

// Prefer the free side of a floating icon; tray panels normally open above
// the taskbar. Also handle vertical taskbars and the notification overflow.
func nearIcon(source hoverSource, icon, work rect, w, h int32, dpi uint32) rect {
	gap := scaleForDPI(6, dpi)
	c := icon.center()
	left, right := icon.left-work.left, work.right-icon.right
	above, below := icon.top-work.top, work.bottom-icon.bottom
	side := source == floatingHover
	if source == trayHover {
		side = c.x < work.left || c.x >= work.right
	}
	// A centered icon at high DPI may leave no room for a full-size panel.
	// Use a shorter, scrollable list before any part of the icon is covered.
	if room := max(above, below) - gap; max(left, right) < w+gap && room >= scaleForDPI(200, dpi) {
		h = min(h, room)
	}
	if side && max(left, right) < w+gap && max(above, below) >= h+gap {
		side = false
	} else if !side && max(above, below) < h+gap && max(left, right) >= w+gap {
		side = true
	}
	p := point{c.x - w/2, c.y - h/2}
	if side {
		if left >= right {
			p.x = icon.left - w - gap
		} else {
			p.x = icon.right + gap
		}
	} else {
		if above >= below {
			p.y = icon.top - h - gap
		} else {
			p.y = icon.bottom + gap
		}
	}
	return work.place(p, w, h)
}

const (
	hoverDelay = 200 * time.Millisecond
	leaveDelay = 400 * time.Millisecond
)

type hoverState struct {
	source           hoverSource
	anchor           rect
	entered, outside time.Time
	shown            bool
}

type hoverAction uint8

const (
	hoverWait hoverAction = iota
	hoverShow
	hoverStop
)

// Only an icon event arms the timer. Repeated mouse moves must not postpone
// opening. A brief grace period lets the pointer cross the gap to the panel.
func (s *hoverState) update(now time.Time, p point, panel rect) hoverAction {
	if s.source == noHover {
		return hoverStop
	}
	if !s.shown {
		if !s.anchor.contains(p) {
			return hoverStop
		}
		if now.Sub(s.entered) < hoverDelay {
			return hoverWait
		}
		s.shown = true
		return hoverShow
	}
	if s.anchor.contains(p) || panel.contains(p) {
		s.outside = time.Time{}
	} else if s.outside.IsZero() {
		s.outside = now
	} else if now.Sub(s.outside) >= leaveDelay {
		return hoverStop
	}
	return hoverWait
}
