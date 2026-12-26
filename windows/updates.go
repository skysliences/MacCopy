package main

import (
	"strings"
	"time"

	"mochiclip/internal/update"
)

// The Win32 message thread owns this state, including during a modal dialog's
// nested message loop. A manual check can join an automatic one in flight.
type updateState struct {
	running, manual, prompting bool
}

func (u *updateState) begin(cfg *settings, manual bool, now time.Time) bool {
	if !cfg.Setup || u.prompting || (!manual && !cfg.AutoCheckUpdates) {
		return false
	}
	if u.running {
		u.manual = u.manual || manual
		return false
	}
	// Count attempts, including failures. Ignore a future timestamp after a
	// clock correction instead of disabling checks indefinitely.
	if last := cfg.LastUpdateCheck; !manual && last > 0 && last <= now.Unix() && now.Sub(time.Unix(last, 0)) < 24*time.Hour {
		return false
	}
	cfg.LastUpdateCheck = now.Unix()
	u.running, u.manual = true, manual
	return true
}

type updateNotice struct {
	message, url string
}

func (u *updateState) finish(cfg settings, tag string, err error) updateNotice {
	manual := u.manual
	u.running, u.manual = false, false
	// Turning off automatic checks also suppresses a pending background result.
	if !cfg.Setup || (!manual && !cfg.AutoCheckUpdates) {
		return updateNotice{}
	}
	current := "v" + strings.TrimSpace(appVersion)
	if tag != "" && err == nil {
		var url string
		url, err = update.ReleaseURL(tag)
		if err == nil {
			return updateNotice{
				message: "当前版本 " + current + "，最新版本 " + tag + "。\n查看更新会在浏览器中打开 GitHub 发布页，不会自动下载或安装。",
				url:     url,
			}
		}
	}
	if !manual {
		return updateNotice{}
	}
	if err != nil {
		return updateNotice{message: "暂时无法检查更新，请检查网络连接后重试。"}
	}
	return updateNotice{message: displayName + " " + current + " 已是最新版本。"}
}
