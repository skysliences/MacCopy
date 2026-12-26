package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"mochiclip/internal/model"
)

func TestShellTypes(t *testing.T) {
	if unsafe.Sizeof(winClass{}) != 80 || unsafe.Sizeof(winMessage{}) != 48 ||
		unsafe.Sizeof(trayData{}) != 976 || unsafe.Sizeof(monitorInfo{}) != 40 ||
		unsafe.Sizeof(trayIdentifier{}) != 40 || unsafe.Sizeof(iconDIBHeader{}) != 40 {
		t.Fatal("unexpected Win32 ABI")
	}
	var dialog updateDialog
	if unsafe.Sizeof(dialog) != 160 || unsafe.Sizeof(updateButton{}) != 12 ||
		unsafe.Offsetof(dialog.title) != 28 || unsafe.Offsetof(dialog.buttons) != 64 ||
		unsafe.Offsetof(dialog.callback) != 140 {
		t.Fatal("unexpected packed task dialog ABI")
	}
}

// No window, listener, live clipboard or real settings are used by these tests.
func TestLocalPathAndRecovery(t *testing.T) {
	root := t.TempDir()
	app, err := newApp(root)
	if err != nil {
		t.Fatal(err)
	}
	app.shutdown()
	if _, err := os.Stat(filepath.Join(root, "Storage.sqlite")); !os.IsNotExist(err) {
		t.Fatal("database before directory choice")
	}
	for _, name := range []string{`\\server\share`, `\\?\C:\share`, `C:relative`, "."} {
		if db, err := openLocal(name); err == nil {
			db.Close()
			t.Fatal("accepted non-local or relative path")
		}
	}
	s := defaults(root)
	s.Setup, s.Consent = true, true
	s.Directory = filepath.Join(root, "历史 记录")
	if err := s.persist(root); err != nil {
		t.Fatal(err)
	}
	app, err = newApp(root)
	if err != nil {
		t.Fatal(err)
	}
	if !app.cfg.recording() || app.store == nil {
		t.Fatalf("failed to open local directory: %s", app.warning)
	}
	id, err := app.store.Save(model.Content{Kind: "text", Text: "示例"}, time.Now(), s.Daily)
	if err != nil {
		t.Fatal(err)
	}
	app.shutdown()
	db, err := openLocal(s.Directory)
	if err != nil {
		t.Fatal(err)
	}
	if content, err := db.Get(id); err != nil || content.Text != "示例" {
		t.Fatal("persistence", err)
	}
	db.Close()
	// Simulate an inaccessible data directory with a file at the same path.
	s.Directory = filepath.Join(root, "offline")
	if err := os.WriteFile(s.Directory, []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.persist(root); err != nil {
		t.Fatal(err)
	}
	app, err = newApp(root)
	if err != nil {
		t.Fatal(err)
	}
	defer app.shutdown()
	if app.store != nil || app.cfg.recording() || app.cfg.Setup || app.warning == "" {
		t.Fatal("invalid path should pause and reopen setup")
	}
	if saved, err := loadSettings(root); err != nil || saved != s {
		t.Fatal("overwrote saved configuration", err)
	}
}
