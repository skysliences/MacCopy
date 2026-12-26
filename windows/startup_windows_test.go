package main

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Exercise the actual Win32 adapter in a temporary, non-startup key. Never
// register the test executable or touch the user's real startup entries.
func TestRunKey(t *testing.T) {
	id, err := windows.GenerateGUID()
	if err != nil {
		t.Fatal(err)
	}
	path := runKey{`Software\MochiClipTest-` + id.String(), productName}
	if value, err := path.read(); err != nil || value != "" {
		t.Fatal("unexpected key state", value, err)
	}
	t.Cleanup(func() {
		if err := registry.DeleteKey(registry.CURRENT_USER, path.path); err != nil && err != registry.ErrNotExist {
			t.Error(err)
		}
	})
	exe := filepath.Join(t.TempDir(), "本地 应用", "MochiClip.exe")
	if _, err := changeLogin(path, exe, true); err != nil {
		t.Fatal(err)
	}
	if v, err := path.read(); err != nil || v != loginCommand(exe) {
		t.Fatal("read back", v, err)
	}
	if _, err := changeLogin(path, exe, false); err != nil {
		t.Fatal(err)
	}
	if v, err := path.read(); err != nil || v != "" {
		t.Fatal("remove", v, err)
	}
	legacy := runKey{path.path, legacyName}
	old := loginCommand(filepath.Join(filepath.Dir(exe), "MacCopy.exe"))
	if err := legacy.write(old); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		file    string
		enabled bool
	}{
		{exe, false},
		{filepath.Join(t.TempDir(), "MochiClip.exe"), true},
	} {
		if _, active, err := resolveLogin(path.path, tt.file, tt.enabled); err != nil || active {
			t.Fatal("unexpected automatic migration", err)
		}
		if v, err := legacy.read(); err != nil || v != old {
			t.Fatal("changed unconfirmed entry", v, err)
		}
	}
	for range 2 {
		key, active, err := resolveLogin(path.path, exe, true)
		if err != nil || !active || key != legacy {
			t.Fatal("upgrade or restart lost the old opt-in", key, active, err)
		}
		if v, err := key.read(); err != nil || v != loginCommand(exe) {
			t.Fatal("startup still points to the old executable", v, err)
		}
		if v, err := path.read(); err != nil || v != "" {
			t.Fatal("duplicate startup item", v, err)
		}
	}
	if _, err := changeLogin(legacy, exe, false); err != nil {
		t.Fatal(err)
	}
	if key, active, err := resolveLogin(path.path, exe, true); err != nil || active || key != path {
		t.Fatal("removed item restored", key, active, err)
	}
}
