package main

import (
	"errors"
	"strings"
	"testing"
)

type testLoginEntry struct {
	value  string
	writes int
	fail   error
}

func (e *testLoginEntry) read() (string, error) { return e.value, nil }
func (e *testLoginEntry) write(v string) error {
	if e.fail != nil {
		return e.fail
	}
	e.writes++
	e.value = v
	return nil
}

func TestLoginSwitch(t *testing.T) {
	const exe = `C:\便携应用\Mochi Clip\MochiClip.exe`
	const want = `"C:\便携应用\Mochi Clip\MochiClip.exe" --startup`
	var entry testLoginEntry
	if loginLaunch(nil) || loginLaunch([]string{"--startup", "other"}) || !loginLaunch([]string{"--startup"}) {
		t.Fatal("unexpected login-mode detection")
	}
	s := defaults(t.TempDir())
	if s.LaunchAtLogin {
		t.Fatal("must require opt-in")
	}
	s.Setup, s.Consent, s.Paused, s.LaunchAtLogin = true, true, true, true
	if err := s.persist(s.Directory); err != nil {
		t.Fatal(err)
	}
	if got, err := loadSettings(s.Directory); err != nil || got != s || got.recording() {
		t.Fatal("login must preserve pause", got, err)
	}
	undo, err := changeLogin(&entry, exe, true)
	if err != nil || entry.value != want || undo == nil {
		t.Fatal("enable", err, entry.value)
	}
	if _, err := changeLogin(&entry, exe, true); err != nil || entry.writes != 1 {
		t.Fatal("duplicate enable", err)
	}
	if err := undo(); err != nil || entry.value != "" {
		t.Fatal("rollback enable", err)
	}
	entry.value = want
	undo, err = changeLogin(&entry, exe, false)
	if err != nil || entry.value != "" || undo == nil {
		t.Fatal("disable", err)
	}
	if err := undo(); err != nil || entry.value != want {
		t.Fatal("rollback disable", err)
	}
}

func TestLoginMoveAndErrors(t *testing.T) {
	const exe = `D:\Apps\MochiClip.exe`
	entry := testLoginEntry{value: loginCommand(`C:\Apps\MochiClip.exe`)}
	previous := entry.value
	undo, err := changeLogin(&entry, exe, true)
	if err != nil || undo == nil || entry.value != loginCommand(exe) {
		t.Fatal("move", err)
	}
	if err := undo(); err != nil || entry.value != previous {
		t.Fatal("move rollback", err)
	}
	entry = testLoginEntry{value: `"D:\Different.exe"`}
	for _, enable := range []bool{false, true} {
		if _, err := changeLogin(&entry, exe, enable); err == nil || entry.writes != 0 {
			t.Fatal("unrelated entry changed")
		}
	}
	entry = testLoginEntry{}
	if _, err := changeLogin(&entry, strings.Repeat("📂", 130)+exe, true); err == nil || entry.writes != 0 {
		t.Fatal("overlong command")
	}
	entry.fail = errors.New("access denied")
	if _, err := changeLogin(&entry, exe, true); !errors.Is(err, entry.fail) {
		t.Fatal("write failure ignored", err)
	}
}
