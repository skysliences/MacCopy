package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHoverTransitions(t *testing.T) {
	start := time.Unix(100, 0)
	anchor, panel := rect{10, 20, 42, 52}, rect{48, 10, 300, 400}
	for _, source := range []hoverSource{floatingHover, trayHover} {
		s := hoverState{source: source, entered: start, anchor: anchor}
		if got := s.update(start.Add(hoverDelay), point{42, 30}, panel); got != hoverStop || s.shown {
			t.Fatalf("%d: opened after pointer left icon", source)
		}
		s = hoverState{source: source, entered: start, anchor: anchor}
		for _, step := range []struct {
			ms   int
			p    point
			want hoverAction
		}{
			{0, anchor.center(), hoverWait},
			{199, point{10, 20}, hoverWait},
			{200, point{41, 51}, hoverShow},
			{250, anchor.center(), hoverWait},
			{300, point{45, 30}, hoverWait},  // in the gap
			{600, panel.center(), hoverWait}, // cancel pending dismissal
			{1000, panel.center(), hoverWait},
			{1050, point{0, 0}, hoverWait},
			{1449, point{0, 0}, hoverWait},
			{1450, point{0, 0}, hoverStop},
		} {
			if got := s.update(start.Add(time.Duration(step.ms)*time.Millisecond), step.p, panel); got != step.want {
				t.Fatalf("%d at %dms: got %d want %d", source, step.ms, got, step.want)
			}
		}
	}
	if got := (&hoverState{}).update(start, point{}, panel); got != hoverStop {
		t.Fatal("stale timer after manual activation")
	}
}

func TestIconBounds(t *testing.T) {
	work := rect{-1920, -200, 0, 840}
	if got := iconBounds(iconPosition{}, work, 144, 48); got != (rect{-102, 284, -30, 356}) {
		t.Fatal("initial DPI-scaled size or inset", got)
	}
	pos := iconPosition{true, -800, 200}
	for _, size := range []int{24, 49, 96} {
		r := iconBounds(pos, work, 120, size)
		if r.center() != (point{-800, 200}) || r.right-r.left != scaleForDPI(int32(size), 120) {
			t.Fatalf("resize lost saved center: %v", r)
		}
	}
	if got := iconBounds(pos, rect{0, 0, 1920, 1040}, 96, 48); got != (rect{0, 176, 48, 224}) {
		t.Fatal("disconnected monitor left icon offscreen", got)
	}
	if got := iconBounds(iconPosition{true, 200, 1200}, work, 192, 96); got != (rect{-192, 648, 0, 840}) {
		t.Fatal("did not respect work area", got)
	}
}

func TestHoverPanelPlacement(t *testing.T) {
	work := rect{-1920, 0, 0, 1040}
	for _, test := range []struct {
		name       string
		source     hoverSource
		icon, want rect
	}{
		{"float right", floatingHover, rect{-68, 496, -20, 544}, rect{-524, 230, -74, 810}},
		{"float left", floatingHover, rect{-1920, 0, -1872, 48}, rect{-1866, 0, -1416, 580}},
		{"bottom tray", trayHover, rect{-40, 1040, -12, 1080}, rect{-450, 454, 0, 1034}},
		{"top tray", trayHover, rect{-1200, -40, -1160, 0}, rect{-1405, 6, -955, 586}},
		{"left tray", trayHover, rect{-1960, 970, -1920, 1000}, rect{-1914, 460, -1464, 1040}},
		{"right tray", trayHover, rect{0, 10, 40, 40}, rect{-456, 0, -6, 580}},
		{"overflow", trayHover, rect{-210, 840, -170, 880}, rect{-450, 254, 0, 834}},
	} {
		r := nearIcon(test.source, test.icon, work, 450, 580, 96)
		if r != test.want || r.overlaps(test.icon) {
			t.Fatalf("%s: got %+v, want %+v", test.name, r, test.want)
		}
	}
	icon := rect{604, 324, 676, 396}
	r := nearIcon(floatingHover, icon, rect{0, 0, 1280, 720}, 675, 720, 144)
	if r.overlaps(icon) || r.bottom-r.top != 315 || r.top < 0 || r.bottom > 720 {
		t.Fatal("expected shorter scrollable panel", r)
	}
}

func TestFloatingSettingsMigration(t *testing.T) {
	root := t.TempDir()
	check := func() settings {
		t.Helper()
		s, err := loadSettings(root)
		if err != nil || !s.ShowFloatingIcon || s.FloatingIconSize != 48 || s.FloatingIconTransparency != 30 || s.IconPosition.Placed {
			t.Fatalf("missing icon defaults: %+v %v", s, err)
		}
		return s
	}
	check()
	if err := os.WriteFile(filepath.Join(root, "settings.json"), []byte(`{"setup":true,"launchAtLogin":true,"paused":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := check()
	if !s.Setup || !s.LaunchAtLogin || !s.Paused || s.Consent {
		t.Fatalf("existing preferences changed: %+v", s)
	}
	s.IconPosition = iconPosition{true, -1100, 304}
	for _, n := range []int{24, 96} {
		s.FloatingIconSize, s.ShowFloatingIcon = n, !s.ShowFloatingIcon
		if err := s.persist(root); err != nil {
			t.Fatal(err)
		}
		if got, err := loadSettings(root); err != nil || got != s {
			t.Fatalf("lost size, visibility or position: %+v %v", got, err)
		}
	}
	for _, n := range []int{0, 23, 97} {
		s.FloatingIconSize = n
		if s.persist(root) == nil {
			t.Fatalf("accepted invalid size %d", n)
		}
	}
}

func TestFloatingTransparencyMigration(t *testing.T) {
	root := t.TempDir()
	previous := `{"setup":true,"showFloatingIcon":false,"floatingIconSize":63,"iconPosition":{"placed":true,"x":-450,"y":310}}`
	if err := os.WriteFile(filepath.Join(root, "settings.json"), []byte(previous), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := loadSettings(root)
	if err != nil || s.ShowFloatingIcon || s.FloatingIconSize != 63 || s.FloatingIconTransparency != 30 ||
		s.IconPosition != (iconPosition{true, -450, 310}) {
		t.Fatalf("unexpected preferences after upgrade: %+v %v", s, err)
	}
	for _, n := range []int{90, 31, 0} {
		s.FloatingIconTransparency = n
		if err := s.persist(root); err != nil {
			t.Fatal(err)
		}
		if got, err := loadSettings(root); err != nil || got != s {
			t.Fatalf("lost transparency %d: %+v %v", n, got, err)
		}
	}
	for _, n := range []int{-1, 91, 100} {
		s.FloatingIconTransparency = n
		if s.persist(root) == nil {
			t.Fatalf("accepted invalid transparency %d", n)
		}
	}
}
