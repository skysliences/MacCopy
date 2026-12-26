package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettingsRootAfterRename(t *testing.T) {
	base := t.TempDir()
	current := filepath.Join(base, "MochiClip")
	previous := filepath.Join(base, "MacCopy")
	for _, dir := range []string{previous, current} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if got := settingsRoot(base); got != current {
		t.Fatal("fresh install chose a legacy folder", got)
	}
	if err := os.WriteFile(filepath.Join(previous, "Storage.sqlite"), []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := settingsRoot(base); got != previous {
		t.Fatal("forgot existing history", got)
	}
	old := defaults(previous)
	old.Setup, old.Consent, old.Paused, old.LaunchAtLogin = true, true, true, true
	old.Directory = filepath.Join(base, "我的历史")
	if err := old.persist(previous); err != nil {
		t.Fatal(err)
	}
	if loaded, err := loadSettings(settingsRoot(base)); err != nil || loaded != old {
		t.Fatal("old local path and preferences must be preserved", loaded, err)
	}
	if err := defaults(current).persist(current); err != nil {
		t.Fatal(err)
	}
	if got := settingsRoot(base); got != current {
		t.Fatal("do not override an existing new profile", got)
	}
}

func TestSettings(t *testing.T) {
	root := t.TempDir()
	s, err := loadSettings(root)
	if err != nil || s.recording() {
		t.Fatalf("first run: %+v %v", s, err)
	}
	s.Setup = true
	if s.recording() {
		t.Fatal("missing consent")
	}
	s.Consent = true
	if !s.recording() {
		t.Fatal("consent ignored")
	}
	s.Paused = true
	if s.recording() {
		t.Fatal("paused capture")
	}
	if err = s.persist(root); err != nil {
		t.Fatal(err)
	}
	s.Paused = false
	s.Daily = 0
	if s.persist(root) == nil {
		t.Fatal("invalid cap")
	}
	got, err := loadSettings(root)
	if err != nil || got.recording() || got.Daily != 5000 {
		t.Fatalf("unsafe settings: %+v %v", got, err)
	}
	os.WriteFile(filepath.Join(root, "settings.json"), []byte(`{"consent":true,`), 0600)
	got, err = loadSettings(root)
	if err == nil || got.recording() {
		t.Fatal("corrupt preferences must fail closed")
	}
}

func TestExclusions(t *testing.T) {
	s := defaults(t.TempDir())
	s.Apps = " Pass.EXE \r\neditor.exe"
	for _, only := range []bool{false, true} {
		s.OnlyListed = only
		if s.allowSource(`C:\Test\pass.exe`) != only || s.allowSource("other.exe") == only || s.allowSource("") {
			t.Fatal("source filter")
		}
	}
	s.Patterns = "^secret\n[0-9]{6}"
	rules, err := s.exclusions()
	if err != nil || len(rules) != 2 || !rules[1].MatchString("otp 379152") {
		t.Fatal("text filter")
	}
	s.Patterns += "\n["
	if s.validate() == nil {
		t.Fatal("invalid regexp")
	}
}
