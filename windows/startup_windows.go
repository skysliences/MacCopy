package main

import (
	"errors"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const userRun = `Software\Microsoft\Windows\CurrentVersion\Run`

type runKey struct {
	path, name string
}

// Reuse an existing value name so Windows keeps its Startup Apps approval
// state. Only retarget a previously opted-in entry in the same install folder.
func resolveLogin(path, exe string, optedIn bool) (runKey, bool, error) {
	current := runKey{path, productName}
	cmd, err := current.read()
	if err != nil || cmd != "" {
		return current, strings.EqualFold(cmd, loginCommand(exe)), err
	}
	legacy := runKey{path, legacyName}
	cmd, err = legacy.read()
	if err != nil || cmd == "" {
		return current, false, err
	}
	if strings.EqualFold(cmd, loginCommand(exe)) {
		return legacy, true, nil
	}
	if !isLoginCommand(cmd, legacyName) && !isLoginCommand(cmd, productName) {
		return current, false, nil
	}
	previous := filepath.Join(filepath.Dir(exe), legacyName+".exe")
	if optedIn && strings.EqualFold(filepath.Base(exe), productName+".exe") &&
		strings.EqualFold(cmd, loginCommand(previous)) {
		_, err = changeLogin(legacy, exe, true)
		return legacy, err == nil, err
	}
	return legacy, false, nil
}

func (entry runKey) read() (string, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, entry.path, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer key.Close()
	command, kind, err := key.GetStringValue(entry.name)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if kind != registry.SZ || command == "" {
		return "", errors.New("同名启动项格式异常，请检查 Windows 启动设置")
	}
	return command, nil
}

func (entry runKey) write(command string) error {
	if command != "" {
		key, _, err := registry.CreateKey(registry.CURRENT_USER, entry.path, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer key.Close()
		return key.SetStringValue(entry.name, command)
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, entry.path, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer key.Close()
	err = key.DeleteValue(entry.name)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}
