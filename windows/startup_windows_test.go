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
	path := runKey(`Software\MacCopyTest-` + id.String())
	if value, err := path.read(); err != nil || value != "" {
		t.Fatal("unexpected key state", value, err)
	}
	t.Cleanup(func() {
		if err := registry.DeleteKey(registry.CURRENT_USER, string(path)); err != nil && err != registry.ErrNotExist {
			t.Error(err)
		}
	})
	exe := filepath.Join(t.TempDir(), "本地 应用", "MacCopy.exe")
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
}
