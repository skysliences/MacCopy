package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUpdatePreferences(t *testing.T) {
	root := t.TempDir()
	s := defaults(root)
	var checks updateState
	now := time.Unix(1_800_000_000, 0)
	if !s.AutoCheckUpdates || checks.begin(&s, false, now) || checks.begin(&s, true, now) || s.LastUpdateCheck != 0 {
		t.Fatal("updates should default on but wait for the initial setup")
	}
	if err := os.WriteFile(filepath.Join(root, "settings.json"), []byte(`{"setup":true,"consent":true,"paused":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := loadSettings(root)
	if err != nil || !s.AutoCheckUpdates || !s.Paused || !s.Consent {
		t.Fatal("old settings migration", s, err)
	}
	original := s
	if !checks.begin(&s, false, now) {
		t.Fatal("expected a first background check")
	}
	original.LastUpdateCheck = now.Unix()
	if s != original {
		t.Fatal("a check changed other preferences")
	}
	if err := s.persist(root); err != nil {
		t.Fatal(err)
	}
	if notice := checks.finish(s, "", errors.New("offline")); notice != (updateNotice{}) {
		t.Fatal("background failure should be silent")
	}
	reloaded, err := loadSettings(root)
	if err != nil || reloaded != s {
		t.Fatal("last attempt must survive restart", err)
	}
	var restarted updateState
	if restarted.begin(&reloaded, false, now.Add(24*time.Hour-time.Second)) || !restarted.begin(&reloaded, false, now.Add(24*time.Hour)) {
		t.Fatal("24h boundary")
	}
	if notice := restarted.finish(reloaded, "", nil); notice != (updateNotice{}) {
		t.Fatal("background current version should be silent")
	}
	reloaded.AutoCheckUpdates = false
	if err := reloaded.persist(root); err != nil {
		t.Fatal(err)
	}
	reloaded, err = loadSettings(root)
	if err != nil || reloaded.AutoCheckUpdates || restarted.begin(&reloaded, false, now.Add(72*time.Hour)) {
		t.Fatal("saved opt-out ignored", err)
	}
	if !restarted.begin(&reloaded, true, now.Add(25*time.Hour)) {
		t.Fatal("manual checks must work with automatic updates off and during the cooldown")
	}
	if notice := restarted.finish(reloaded, "", nil); !strings.Contains(notice.message, "v"+strings.TrimSpace(appVersion)+" 已是最新版本") || notice.url != "" {
		t.Fatal("no manual up-to-date result", notice)
	}
	reloaded.AutoCheckUpdates = true
	if !restarted.begin(&reloaded, false, now) {
		t.Fatal("a clock correction must not permanently block updates")
	}
}

func TestUpdateNotices(t *testing.T) {
	s := defaults(t.TempDir())
	s.Setup = true
	var checks updateState
	now := time.Unix(1_800_000_000, 0)
	if !checks.begin(&s, false, now) || checks.begin(&s, true, now) || checks.begin(&s, false, now.Add(25*time.Hour)) {
		t.Fatal("overlapping requests must share one network operation")
	}
	if notice := checks.finish(s, "", errors.New("offline")); notice.message == "" || notice.url != "" {
		t.Fatal("a manual request joining a background check must receive feedback")
	}
	if !checks.begin(&s, true, now) {
		t.Fatal("manual retry")
	}
	if notice := checks.finish(s, "https://invalid.test", nil); notice.url != "" || notice.message == "" || strings.Contains(notice.message, "invalid.test") {
		t.Fatal("untrusted version was not rejected")
	}
	next := now.Add(24 * time.Hour)
	if !checks.begin(&s, false, next) {
		t.Fatal("missed check")
	}
	notice := checks.finish(s, "v7.8.9", nil)
	if notice.url != "https://github.com/skysliences/MacCopy/releases/tag/v7.8.9" ||
		!strings.Contains(notice.message, "v"+strings.TrimSpace(appVersion)) || !strings.Contains(notice.message, "v7.8.9") {
		t.Fatal("release notice", notice)
	}
	checks.prompting = true
	if checks.begin(&s, true, next) || checks.begin(&s, false, next.Add(48*time.Hour)) {
		t.Fatal("nested dialog")
	}
	checks.prompting = false
	if checks.begin(&s, false, next.Add(time.Hour)) {
		t.Fatal("repeated notice after dismissal")
	}
	if !checks.begin(&s, false, next.Add(24*time.Hour)) {
		t.Fatal("expected daily reminder")
	}
	s.AutoCheckUpdates = false
	if notice := checks.finish(s, "v7.8.9", nil); notice != (updateNotice{}) {
		t.Fatal("a pending automatic check must honor opt-out")
	}
}
