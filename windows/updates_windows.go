package main

import (
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"maccopy/internal/update"
)

const updateTimer = 5

func (a *application) configureUpdates() {
	if !a.ready || !a.cfg.Setup || !a.cfg.AutoCheckUpdates {
		killTimer.Call(a.hwnd, updateTimer)
		return
	}
	// Re-evaluate wall time after sleep and on long-running tray sessions.
	setTimer.Call(a.hwnd, updateTimer, 60_000, 0)
	a.checkUpdates(false)
}

func (a *application) checkUpdates(manual bool) {
	if !a.ready || a.ctx.Err() != nil {
		return
	}
	start := a.updates.begin(&a.cfg, manual, time.Now())
	if manual {
		a.emit("checkingUpdates", a.updates.manual)
	}
	if !start {
		return
	}
	// Keep the throttle in memory even if the settings directory is read-only.
	// Saving just the timestamp must not reset recording, search or paste state.
	_ = a.cfg.persist(a.root)
	a.workers.Go(func() {
		tag, err := update.Check(a.ctx, strings.TrimSpace(appVersion))
		if a.ctx.Err() != nil {
			return
		}
		a.enqueue(func() {
			if a.updates.manual {
				a.emit("checkingUpdates", false)
			}
			notice := a.updates.finish(a.cfg, tag, err)
			if notice.message != "" {
				a.showUpdateNotice(notice)
			}
		})
	})
}

func (a *application) showUpdateNotice(notice updateNotice) {
	a.updates.prompting = true
	a.dismissHover()
	wasInMenu := a.inMenu
	a.inMenu = true // keep focus changes from dismissing the panel or a draft
	defer func() {
		a.inMenu = wasInMenu
		a.updates.prompting = false
	}()
	owner := windows.HWND(a.hwnd)
	const info = windows.MB_TOPMOST | windows.MB_ICONINFORMATION
	if notice.url == "" {
		windows.MessageBox(owner, wide(notice.message), wide("MacCopy · 检查更新"), info)
		return
	}
	if !promptUpdate(a.hwnd, notice.message) {
		return
	}
	// The URL comes exclusively from update.ReleaseURL, never from WebView2
	// or an API response's html_url/download URL.
	if err := windows.ShellExecute(windows.Handle(owner), wide("open"), wide(notice.url), nil, nil, 1); err != nil {
		windows.MessageBox(owner, wide("无法打开浏览器，请手动访问\n"+notice.url), wide("MacCopy · 检查更新"), info)
	}
}

// The Common Controls v6 task dialog supports named buttons even when the
// app is hidden in the tray. TASKDIALOGCONFIG and TASKDIALOG_BUTTON are
// packed on both supported 64-bit architectures, with unaligned pointers.
type dialogPointer [2]uint32

func dialogAddress(p uintptr) dialogPointer { return dialogPointer{uint32(p), uint32(p >> 32)} }

type updateButton struct {
	id   int32
	text dialogPointer
}

type updateDialog struct {
	size                                     uint32
	owner, instance                          dialogPointer
	flags, commonButtons                     uint32
	title, icon, heading, body               dialogPointer
	count                                    uint32
	buttons                                  dialogPointer
	defaultButton                            int32
	radioCount                               uint32
	radios                                   dialogPointer
	defaultRadio                             int32
	verification, expanded, expand, collapse dialogPointer
	footerIcon, footer                       dialogPointer
	callback, data                           dialogPointer
	width                                    uint32
}

var (
	taskDialog     = windows.NewLazySystemDLL("comctl32.dll").NewProc("TaskDialogIndirect")
	updateCallback = windows.NewCallback(func(h, msg, w, l, data uintptr) uintptr {
		if msg == 0 { // TDN_CREATED
			setPos.Call(h, ^uintptr(0), 0, 0, 0, 0, 0x13) // HWND_TOPMOST, no move/resize/activate
		}
		return 0
	})
)

func promptUpdate(owner uintptr, message string) bool {
	const title = "MacCopy 有新版本"
	const open, later = 100, 101
	if taskDialog.Find() == nil {
		// Packed pointers do not retain their Go objects. Pin them until the
		// native call returns, including across callback-driven stack growth.
		var pins runtime.Pinner
		defer pins.Unpin()
		text := func(value string) dialogPointer {
			p := wide(value)
			pins.Pin(p)
			return dialogAddress(uintptr(unsafe.Pointer(p)))
		}
		buttons := [2]updateButton{{open, text("查看更新")}, {later, text("稍后提醒")}}
		pins.Pin(&buttons)
		d := updateDialog{
			size: uint32(unsafe.Sizeof(updateDialog{})), owner: dialogAddress(owner),
			flags: 8, // TDF_ALLOW_DIALOG_CANCELLATION
			title: text("MacCopy"), heading: text(title), body: text(message),
			count: 2, buttons: dialogAddress(uintptr(unsafe.Pointer(&buttons))),
			defaultButton: later, callback: dialogAddress(updateCallback),
		}
		var id int32
		hr, _, _ := taskDialog.Call(uintptr(unsafe.Pointer(&d)), uintptr(unsafe.Pointer(&id)), 0, 0)
		if int32(hr) >= 0 {
			return id == open
		}
	}
	// Common Controls v6 may be unavailable in a build without its manifest.
	id, _ := windows.MessageBox(windows.HWND(owner), wide(message+"\n\n是否查看更新？选择“否”可稍后提醒。"), wide(title),
		windows.MB_TOPMOST|windows.MB_YESNO|windows.MB_DEFBUTTON2|windows.MB_ICONINFORMATION)
	return id == 6 // IDYES
}
