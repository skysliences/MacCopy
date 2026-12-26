package main

import (
	"errors"
	"strings"
	"unicode/utf16"
)

const loginFlag = "--startup"

func loginLaunch(args []string) bool {
	return len(args) == 1 && args[0] == loginFlag
}

func loginCommand(exe string) string {
	// Windows Run entries are command lines. Quote the path even if it
	// doesn't currently contain spaces, and never reuse caller arguments.
	return `"` + exe + `" ` + loginFlag
}

// The registry is authoritative. Saving unrelated preferences never restores
// an entry removed by the user outside MochiClip.
type loginEntry interface {
	read() (string, error)
	write(string) error // empty removes only this app's value
}

func isLoginCommand(command, name string) bool {
	return strings.HasPrefix(command, `"`) && strings.Count(command, `"`) == 2 &&
		strings.HasSuffix(strings.ToLower(command), `\`+strings.ToLower(name)+`.exe" `+loginFlag)
}

func changeLogin(entry loginEntry, exe string, enable bool) (undo func() error, err error) {
	old, err := entry.read()
	if err != nil {
		return nil, err
	}
	command := loginCommand(exe)
	want := ""
	if enable {
		want = command
	}
	if strings.EqualFold(old, want) {
		return nil, nil
	}
	if old != "" && !strings.EqualFold(old, command) {
		// A portable copy can move. Only replace a previous MochiClip entry
		// on an explicit enable, never remove an unrelated command.
		if !enable ||
			!isLoginCommand(old, productName) && !isLoginCommand(old, legacyName) {
			return nil, errors.New("已有其他程序使用同名启动项，未修改该项")
		}
	}
	if len(utf16.Encode([]rune(want))) > 260 {
		return nil, errors.New("程序路径过长，请将 MochiClip.exe 移到更短的本地路径")
	}
	if err = entry.write(want); err != nil {
		return nil, err
	}
	return func() error { return entry.write(old) }, nil
}
