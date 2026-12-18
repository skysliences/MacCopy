package clipboard

import (
	"errors"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	sendInput = user32.NewProc("SendInput")
	keyState  = user32.NewProc("GetAsyncKeyState")
)

// Win64 INPUT with the union initialized as KEYBDINPUT. The union's alignment
// and size follow MOUSEINPUT, its largest member, on both amd64 and arm64.
type keyInput struct {
	kind             uint32
	_                uint32
	key, scan        uint16
	flags, timestamp uint32
	_                uint32
	extraInfo        uintptr
	_                [8]byte
}

func modifiersHeld() bool {
	for _, key := range [...]uintptr{0x10, 0x11, 0x12, 0x5B, 0x5C} { // Shift, Ctrl, Alt, Win
		if state, _, _ := keyState.Call(key); state&0x8000 != 0 {
			return true
		}
	}
	return false
}

// Paste is called after the popup has returned focus to the original target.
// Do not send keystrokes to a different window or paste a more recent copy.
func Paste(target uintptr) error {
	seq := Sequence()
	deadline := time.Now().Add(750 * time.Millisecond)
	for modifiersHeld() {
		if time.Now().After(deadline) {
			return errors.New("请松开组合键，已取消自动粘贴")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if target == 0 || uintptr(windows.GetForegroundWindow()) != target || !has(selfFormat) || seq != Sequence() {
		return errors.New("前台窗口或剪贴板已变化，已取消自动粘贴")
	}
	const inputKeyboard, ctrl, keyUp = 1, 0x11, 2
	events := [...]keyInput{
		{kind: inputKeyboard, key: ctrl},
		{kind: inputKeyboard, key: 'V'},
		{kind: inputKeyboard, key: 'V', flags: keyUp},
		{kind: inputKeyboard, key: ctrl, flags: keyUp},
	}
	n, _, _ := sendInput.Call(uintptr(len(events)), uintptr(unsafe.Pointer(&events[0])), unsafe.Sizeof(events[0]))
	if n != uintptr(len(events)) {
		// Best effort to release only injected keys on a partial send.
		if n > 0 && n < uintptr(len(events)) {
			first := 3
			if n == 2 {
				first = 2
			}
			sendInput.Call(uintptr(len(events)-first), uintptr(unsafe.Pointer(&events[first])), unsafe.Sizeof(events[0]))
		}
		return errors.New("Windows 未能发送粘贴快捷键，请手动按 Ctrl+V")
	}
	return nil
}
