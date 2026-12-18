package main

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

type runKey string

const (
	userRun    runKey = `Software\Microsoft\Windows\CurrentVersion\Run`
	loginValue        = "MacCopy"
)

func (path runKey) read() (string, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, string(path), registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer key.Close()
	command, kind, err := key.GetStringValue(loginValue)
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

func (path runKey) write(command string) error {
	if command != "" {
		key, _, err := registry.CreateKey(registry.CURRENT_USER, string(path), registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer key.Close()
		return key.SetStringValue(loginValue, command)
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, string(path), registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer key.Close()
	err = key.DeleteValue(loginValue)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}
