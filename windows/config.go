package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	productName = "MochiClip"
	displayName = "麻薯剪贴板"
	legacyName  = "MacCopy"
)

// A legacy settings file can point anywhere on a local disk. Keep it in place
// together with the selected database, including when that disk is offline.
func settingsRoot(base string) string {
	for _, file := range []string{"settings.json", "Storage.sqlite"} {
		for _, name := range []string{productName, legacyName} {
			root := filepath.Join(base, name)
			if _, err := os.Stat(filepath.Join(root, file)); !errors.Is(err, os.ErrNotExist) {
				return root
			}
		}
	}
	return filepath.Join(base, productName)
}

// Settings stay in LocalAppData even when the user chooses another history folder.
type settings struct {
	ShowFloatingIcon         bool         `json:"showFloatingIcon"`
	FloatingIconSize         int          `json:"floatingIconSize"`
	FloatingIconTransparency int          `json:"floatingIconTransparency"`
	IconPosition             iconPosition `json:"iconPosition"`
	LaunchAtLogin            bool         `json:"launchAtLogin"`
	AutoCheckUpdates         bool         `json:"autoCheckUpdates"`
	LastUpdateCheck          int64        `json:"lastUpdateCheck"`
	Setup                    bool         `json:"setup"`
	Consent                  bool         `json:"consent"`
	Paused                   bool         `json:"paused"`
	Text                     bool         `json:"text"`
	Rich                     bool         `json:"rich"`
	Images                   bool         `json:"images"`
	Files                    bool         `json:"files"`
	OCR                      bool         `json:"ocr"`
	AutoPaste                bool         `json:"autoPaste"`
	Plain                    bool         `json:"plain"`
	ClearOnQuit              bool         `json:"clearOnQuit"`
	OnlyListed               bool         `json:"onlyListed"`
	Apps                     string       `json:"apps"`
	Patterns                 string       `json:"patterns"`
	Shortcut                 string       `json:"shortcut"`
	Mode                     string       `json:"mode"`
	Sort                     string       `json:"sort"`
	Theme                    string       `json:"theme"`
	PinsBottom               bool         `json:"pinsBottom"`
	Preview                  bool         `json:"preview"`
	Compact                  bool         `json:"compact"`
	Center                   bool         `json:"center"`
	Daily                    int          `json:"daily"`
	Directory                string       `json:"directory"`
}

func defaults(root string) settings {
	return settings{Text: true, Rich: true, Images: true, Files: true, OCR: true, Daily: 5000,
		AutoCheckUpdates: true, ShowFloatingIcon: true, FloatingIconSize: 48, FloatingIconTransparency: 30,
		Shortcut: "Ctrl+Shift+C", Mode: "exact", Sort: "last", Theme: "system", Directory: root}
}

func (s settings) recording() bool {
	return s.Setup && s.Consent && !s.Paused && (s.Text || s.Images || s.Files)
}

func (s settings) allowSource(source string) bool {
	name := filepath.Base(strings.ReplaceAll(source, "\\", "/"))
	for _, app := range strings.Split(s.Apps, "\n") {
		app = strings.TrimSpace(app)
		if app != "" && (strings.EqualFold(app, name) || strings.EqualFold(app, source)) {
			return s.OnlyListed
		}
	}
	// A missing owner cannot be checked against a configured deny list.
	if source == "" && strings.TrimSpace(s.Apps) != "" {
		return false
	}
	return !s.OnlyListed
}

func (s settings) exclusions() ([]*regexp.Regexp, error) {
	var patterns []*regexp.Regexp
	for i, line := range strings.Split(s.Patterns, "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		re, err := regexp.Compile(line)
		if err != nil {
			return nil, fmt.Errorf("第 %d 行忽略规则无效，%w", i+1, err)
		}
		patterns = append(patterns, re)
	}
	return patterns, nil
}

func (s settings) validate() error {
	if s.FloatingIconSize < 24 || s.FloatingIconSize > 96 {
		return errors.New("悬浮图标大小须为 24 到 96 像素")
	}
	if s.FloatingIconTransparency < 0 || s.FloatingIconTransparency > 90 {
		return errors.New("悬浮图标透明度须为 0% 到 90%")
	}
	if s.Daily < 1 || s.Daily > 5000 {
		return errors.New("每日上限须为 1 到 5000")
	}
	if !slices.Contains([]string{"exact", "fuzzy", "regexp", "mixed"}, s.Mode) ||
		!slices.Contains([]string{"last", "first", "count"}, s.Sort) ||
		!slices.Contains([]string{"system", "light", "dark"}, s.Theme) ||
		!slices.Contains([]string{"Ctrl+Shift+C", "Ctrl+Alt+V", "Ctrl+Shift+V", "Alt+V"}, s.Shortcut) {
		return errors.New("不支持的设置选项")
	}
	if !filepath.IsAbs(s.Directory) || strings.ContainsRune(s.Directory, 0) {
		return errors.New("请填写完整的本地目录路径")
	}
	_, err := s.exclusions()
	return err
}

func loadSettings(root string) (settings, error) {
	s := defaults(root)
	data, err := os.ReadFile(filepath.Join(root, "settings.json"))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return settings{}, err
	}
	if err = json.Unmarshal(data, &s); err != nil {
		return settings{}, err
	}
	if err = s.validate(); err != nil {
		return settings{}, err
	}
	return s, nil
}

func (s settings) persist(root string) error {
	if err := s.validate(); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(root, "settings-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	err = enc.Encode(s)
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), filepath.Join(root, "settings.json"))
}
