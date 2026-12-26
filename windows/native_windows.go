package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"

	"mochiclip/internal/clipboard"
)

// Both supported Windows architectures use the 64-bit Win32 ABI.
type monitorInfo struct {
	size         uint32
	screen, work rect
	flags        uint32
}
type winClass struct {
	size, style                        uint32
	proc                               uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
	smallIcon                          uintptr
}
type winMessage struct {
	window  uintptr
	message uint32
	w, l    uintptr
	time    uint32
	at      point
	private uint32
}
type trayData struct {
	size               uint32
	window             uintptr
	id, flags, message uint32
	icon               uintptr
	tip                [128]uint16
	state, mask        uint32
	info               [256]uint16
	version            uint32
	title              [64]uint16
	infoFlags          uint32
	guid               windows.GUID
	balloon            uintptr
}

var (
	user             = windows.NewLazySystemDLL("user32.dll")
	notifyIcon       = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
	defaultProc      = user.NewProc("DefWindowProcW")
	post             = user.NewProc("PostMessageW")
	setForeground    = user.NewProc("SetForegroundWindow")
	setPos           = user.NewProc("SetWindowPos")
	showWindow       = user.NewProc("ShowWindow")
	setTimer         = user.NewProc("SetTimer")
	killTimer        = user.NewProc("KillTimer")
	keyState         = user.NewProc("GetAsyncKeyState")
	getCursorPos     = user.NewProc("GetCursorPos")
	getSystemMetrics = user.NewProc("GetSystemMetrics")
	monitorFromPoint = user.NewProc("MonitorFromPoint")
	getMonitorInfo   = user.NewProc("GetMonitorInfoW")
	getMonitorDPI    = windows.NewLazySystemDLL("shcore.dll").NewProc("GetDpiForMonitor")
	unregisterHotKey = user.NewProc("UnregisterHotKey")
)

const (
	// Keep the class and mutex shared with older installs so that only one process records history.
	className = legacyName + ".Local.HistoryWindow"
	wmTask    = 0x8001
	wmTray    = 0x8002
	wmShow    = 0x8003
	wmDrag    = 0x8004
)

func wide(s string) *uint16     { p, _ := windows.UTF16PtrFromString(s); return p }
func messageBox(message string) { windows.MessageBox(0, wide(message), wide(displayName), 0x10010) }

func main() {
	runtime.LockOSThread()
	if err := run(); err != nil {
		messageBox(err.Error())
	}
}

func run() error {
	atLogin := loginLaunch(os.Args[1:])
	mutex, err := windows.CreateMutex(nil, false, wide(`Local\`+className))
	if mutex != 0 {
		defer windows.CloseHandle(mutex)
	}
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		if atLogin {
			return nil
		}
		h, _, _ := user.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(wide(className))), 0)
		if h != 0 {
			post.Call(h, wmShow, 0, 0)
		}
		return nil
	}
	if err != nil {
		return err
	}
	if err = windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && !errors.Is(err, syscall.Errno(1)) {
		return err
	}
	defer windows.CoUninitialize()
	base, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil {
		return err
	}
	app, err := newApp(settingsRoot(base))
	if err != nil {
		return err
	}
	defer app.shutdown()
	app.startInTray = atLogin && app.cfg.Setup
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	app.login, app.cfg.LaunchAtLogin, err = resolveLogin(userRun, exe, app.cfg.LaunchAtLogin)
	if err != nil {
		app.warning = "无法同步开机启动设置，" + err.Error()
	}
	if err = app.createWindow(); err != nil {
		return err
	}
	defer user.NewProc("DestroyWindow").Call(app.hwnd)
	if err = app.setupWebView(); err != nil {
		return err
	}
	defer app.web.ShuttingDown()
	defer app.destroyFloatingIcon()
	app.taskbarCreated, _, _ = user.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	if !app.tray(0) {
		app.startInTray = false
	}
	defer app.tray(2)
	if err = app.register(app.cfg.Shortcut); err != nil {
		app.warning = err.Error()
	}
	defer unregisterHotKey.Call(app.hwnd, 1)
	app.lastSequence = clipboard.Sequence()
	if ok, _, e := user.NewProc("AddClipboardFormatListener").Call(app.hwnd); ok == 0 {
		return fmt.Errorf("无法监听剪贴板，%w", e)
	}
	defer user.NewProc("RemoveClipboardFormatListener").Call(app.hwnd)
	app.web.NavigateToString(document())
	var msg winMessage
	getMessage := user.NewProc("GetMessageW")
	translate := user.NewProc("TranslateMessage")
	dispatch := user.NewProc("DispatchMessageW")
	for {
		rc, _, e := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(rc) == -1 {
			return e
		}
		if rc == 0 {
			return nil
		}
		translate.Call(uintptr(unsafe.Pointer(&msg)))
		dispatch.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (a *application) createWindow() error {
	var instance windows.Handle
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance); err != nil {
		return err
	}
	icon, _, _ := user.NewProc("LoadIconW").Call(uintptr(instance), 1)
	if icon == 0 {
		icon, _, _ = user.NewProc("LoadIconW").Call(0, 32512)
	}
	a.icon = icon
	cursor, _, _ := user.NewProc("LoadCursorW").Call(0, 32512)
	c := winClass{proc: windows.NewCallback(a.windowProc), name: wide(className), cursor: cursor, instance: uintptr(instance), icon: icon, smallIcon: icon}
	c.size = uint32(unsafe.Sizeof(c))
	if atom, _, err := user.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&c))); atom == 0 {
		return err
	}
	// WS_EX_TOOLWINDOW, WS_POPUP | WS_CLIPCHILDREN. The panel lives in the tray.
	h, _, err := user.NewProc("CreateWindowExW").Call(0x80, uintptr(unsafe.Pointer(c.name)), uintptr(unsafe.Pointer(wide(displayName))), 0x82000000, 0, 0, 450, 580, 0, 0, c.instance, 0)
	if h == 0 {
		return err
	}
	a.hwnd = h
	// A rounded popup with a subtle system border on Windows 11.
	corner := uint32(2)
	dwm := windows.NewLazySystemDLL("dwmapi.dll")
	dwm.NewProc("DwmSetWindowAttribute").Call(h, 33, uintptr(unsafe.Pointer(&corner)), 4)
	return nil
}

func (a *application) setupWebView() error {
	v := edge.NewChromium()
	v.DataPath = filepath.Join(a.root, "WebView2")
	v.AdditionalBrowserArgs = []string{"--disable-background-networking", "--disable-sync"}
	v.SetErrorCallback(func(err error) {
		messageBox("界面初始化失败，请检查 Microsoft Edge WebView2 运行时。\n" + err.Error())
		os.Exit(1)
	})
	v.SetGlobalPermission(edge.CoreWebView2PermissionStateDeny)
	v.MessageCallback = func(msg string, _ *edge.ICoreWebView2, args *edge.ICoreWebView2WebMessageReceivedEventArgs) {
		if src, err := args.GetSource(); err == nil && src == "about:blank" {
			// Leave the COM callback before showing, dragging or dismissing a window.
			a.enqueue(func() { a.handle(msg) })
		}
	}
	v.Embed(a.hwnd)
	a.web = v
	prefs, err := v.GetSettings()
	if err != nil {
		return err
	}
	defer prefs.Release()
	prefs.PutAreDevToolsEnabled(false)
	prefs.PutAreDefaultContextMenusEnabled(false)
	prefs.PutAreHostObjectsAllowed(false)
	prefs.PutIsStatusBarEnabled(false)
	prefs.PutIsZoomControlEnabled(false)
	if s := prefs.GetICoreWebView2Settings3(); s != nil {
		// The binding's setter passes a pointer in place of the Win32 BOOL.
		s.Vtbl.PutAreBrowserAcceleratorKeysEnabled.Call(uintptr(unsafe.Pointer(s)), 0)
	}
	v.AllowExternalDrag(false)
	v.PutIsPasswordAutosaveEnabled(false)
	v.PutIsGeneralAutofillEnabled(false)
	if c := v.GetController().GetICoreWebView2Controller3(); c != nil {
		c.PutShouldDetectMonitorScaleChanges(true)
	}
	v.Resize()
	return nil
}

func (a *application) register(shortcut string) error {
	mods := uintptr(0x4000) // MOD_NOREPEAT
	if strings.Contains(shortcut, "Ctrl") {
		mods |= 2
	}
	if strings.Contains(shortcut, "Shift") {
		mods |= 4
	}
	if strings.Contains(shortcut, "Alt") {
		mods |= 1
	}
	if ok, _, _ := user.NewProc("RegisterHotKey").Call(a.hwnd, 1, mods, uintptr(shortcut[len(shortcut)-1])); ok == 0 {
		return fmt.Errorf("快捷键 %s 已被占用，请在设置中更换。", shortcut)
	}
	return nil
}

func (a *application) windowProc(h, msg, w, l uintptr) uintptr {
	// The native update dialog pumps window messages. Leave the current
	// settings draft and active panel alone while still handling new copies.
	if a.updates.prompting && (msg == wmShow || msg == wmTray || msg == 0x312) {
		return 0
	}
	switch msg {
	case wmTask:
		a.drain()
	case wmShow:
		a.open("")
	case wmTray:
		switch l {
		case 0x200: // WM_MOUSEMOVE for the legacy NOTIFYICONDATA callback
			a.armHover(trayHover)
		case 0x202:
			a.toggle() // WM_LBUTTONUP
		case 0x205:
			a.menu() // WM_RBUTTONUP
		}
	case wmDrag:
		if a.visible {
			user.NewProc("ReleaseCapture").Call()
			user.NewProc("SendMessageW").Call(h, 0xa1, 2, 0) // WM_NCLBUTTONDOWN, HTCAPTION
		}
	case 0x312: // WM_HOTKEY
		a.toggle()
	case 0x31d: // WM_CLIPBOARDUPDATE
		a.capture()
	case 0x113: // WM_TIMER
		switch w {
		case hoverTimer:
			a.tickHover()
		case dragTimer:
			a.tickIconDrag()
		case updateTimer:
			a.checkUpdates(false)
		default:
			a.timer(w)
		}
	case 0x7e, 0x1a: // WM_DISPLAYCHANGE / WM_SETTINGCHANGE
		if a.ready && (msg == 0x7e || w == 0x2f) {
			a.enqueue(func() {
				a.syncFloatingIcon()
				if a.visible {
					a.layout(false)
				}
			})
		}
	case 0x05:
		if a.web != nil {
			a.web.Resize()
		}
	case 0x03:
		if a.web != nil {
			a.web.NotifyParentWindowPositionChanged()
		}
	case 0x2e0: // WM_DPICHANGED: remeasure on the new monitor after the move.
		if a.visible {
			a.enqueue(func() {
				if a.visible {
					a.layout(false)
				}
			})
		}
	case 0x21: // WM_MOUSEACTIVATE
		if a.hover.shown {
			// The user may have switched documents since entering the icon.
			a.rememberTarget()
		}
		result, _, _ := defaultProc.Call(h, msg, w, l)
		return result
	case 0x06: // WM_ACTIVATE
		if w&0xffff != 0 && a.hover.shown {
			// Clicks make a hover panel behave like a normally opened panel.
			a.cancelHover()
		} else if w&0xffff == 0 && a.visible && !a.dialog && !a.inMenu && a.cfg.Setup {
			a.hide()
		}
	case 0x10: // WM_CLOSE
		if !a.cfg.Setup {
			a.quit()
		} else {
			a.hide()
		}
	case 0x16: // WM_ENDSESSION
		if w != 0 {
			a.quit()
		}
	default:
		if msg == a.taskbarCreated && msg != 0 {
			if a.hover.source == trayHover {
				a.dismissHover()
			}
			a.tray(0)
			return 0
		}
		result, _, _ := defaultProc.Call(h, msg, w, l)
		return result
	}
	return 0
}

func (a *application) chooseFolder() (string, error) {
	// SHBrowseForFolderW uses the main thread's STA. Text input is also
	// available for new directories and paths longer than MAX_PATH.
	type browseInfo struct {
		owner, root     uintptr
		display, title  *uint16
		flags           uint32
		callback, param uintptr
		image           int32
	}
	var display, path [windows.MAX_PATH]uint16
	info := browseInfo{owner: a.hwnd, display: &display[0], title: wide("选择麻薯剪贴板的本地历史目录"), flags: 0x51}
	shell := windows.NewLazySystemDLL("shell32.dll")
	pidl, _, _ := shell.NewProc("SHBrowseForFolderW").Call(uintptr(unsafe.Pointer(&info)))
	if pidl == 0 {
		return "", nil
	}
	defer windows.NewLazySystemDLL("ole32.dll").NewProc("CoTaskMemFree").Call(pidl)
	if ok, _, _ := shell.NewProc("SHGetPathFromIDListW").Call(pidl, uintptr(unsafe.Pointer(&path[0]))); ok == 0 {
		return "", errors.New("无法获取目录路径，请手动输入")
	}
	return windows.UTF16ToString(path[:]), nil
}

func cursorPosition() point {
	var p point
	getCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return p
}

func monitorAt(p point) (rect, uint32) {
	mon, _, _ := monitorFromPoint.Call(uintptr(uint32(p.x))|uintptr(uint32(p.y))<<32, 2)
	info := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if ok, _, _ := getMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&info))); ok == 0 {
		w, _, _ := getSystemMetrics.Call(0)
		h, _, _ := getSystemMetrics.Call(1)
		return rect{0, 0, int32(w), int32(h)}, 96
	}
	dpi, y := uint32(96), uint32(96)
	getMonitorDPI.Call(mon, 0, uintptr(unsafe.Pointer(&dpi)), uintptr(unsafe.Pointer(&y)))
	return info.work, dpi
}

func (a *application) layout(reset bool) {
	p := cursorPosition()
	if a.hover.shown {
		p = a.hover.anchor.center()
	} else if !reset {
		r := windowBounds(a.hwnd)
		p = point{r.left, r.top}
	}
	r, dpi := monitorAt(p)
	scale := func(d int32) int32 { return scaleForDPI(d, dpi) }
	width, height := int32(450), int32(580)
	if a.cfg.Compact {
		width = 318
	}
	if !a.cfg.Setup {
		width, height = 500, 506
	} else if a.dialog {
		width = 510
	} else if a.preview {
		width += 360
	}
	width = min(scale(width), r.right-r.left)
	height = min(scale(height), r.bottom-r.top)
	if a.hover.shown {
		anchor := nearIcon(a.hover.source, a.hover.anchor, r, width, height, dpi)
		p = point{anchor.left, anchor.top}
		height = anchor.bottom - anchor.top
	} else if reset {
		if a.cfg.Center || !a.cfg.Setup {
			p = point{(r.left + r.right - width) / 2, (r.top + r.bottom - height) / 2}
		} else {
			p.y += scale(8)
		}
	}
	bounds := r.place(p, width, height)
	setPos.Call(a.hwnd, ^uintptr(0), uintptr(bounds.left), uintptr(bounds.top), uintptr(width), uintptr(height), 0x10) // HWND_TOPMOST, SWP_NOACTIVATE
	if a.hover.shown && a.hover.source == floatingHover && bounds.overlaps(a.hover.anchor) {
		// Even on very small displays the icon must stay draggable.
		setPos.Call(a.floating.hwnd, ^uintptr(0), 0, 0, 0, 0, 0x13)
	}
}

func (a *application) toggle() {
	if a.visible && !a.hover.shown {
		a.hide()
	} else {
		a.open("")
	}
}

func (a *application) rememberTarget() {
	a.target, a.targetPID = 0, 0
	h := windows.GetForegroundWindow()
	if h == 0 || uintptr(h) == a.hwnd || uintptr(h) == a.floating.hwnd {
		return
	}
	var class [256]uint16
	if _, err := windows.GetClassName(h, &class[0], int32(len(class))); err != nil {
		return
	}
	switch windows.UTF16ToString(class[:]) {
	case "Shell_TrayWnd", "Shell_SecondaryTrayWnd", "Progman", "WorkerW", "NotifyIconOverflowWindow":
		return
	}
	if _, err := windows.GetWindowThreadProcessId(h, &a.targetPID); err == nil {
		a.target = uintptr(h)
	}
}

func (a *application) open(tab string) {
	if !a.ready {
		// Manual activation while the WebView is still being created.
		a.startInTray = false
		return
	}
	wasHover := a.hover.shown
	a.cancelHover()
	if (!a.visible || wasHover) && !a.inMenu {
		a.rememberTarget()
	}
	if !a.visible {
		a.visible = true
		a.layout(true)
		a.web.Show()
		showWindow.Call(a.hwnd, 5)
	}
	setForeground.Call(a.hwnd)
	a.web.Focus()
	if wasHover && tab == "" {
		a.emit("focus", nil)
	} else {
		a.emit("open", tab)
	}
	if a.warning != "" {
		a.emit("error", a.warning)
		a.warning = ""
	}
}
func (a *application) hide() {
	a.cancelHover()
	if !a.visible {
		return
	}
	a.visible = false
	a.dialog = false
	a.preview = false
	a.cancelSearch()
	showWindow.Call(a.hwnd, 0)
	a.web.Hide()
	a.emit("hidden", nil)
}

func (a *application) tray(operation uintptr) bool {
	d := trayData{window: a.hwnd, id: 1, flags: 7, message: wmTray, icon: a.icon}
	d.size = uint32(unsafe.Sizeof(d))
	status := "已暂停"
	if a.cfg.recording() {
		status = "记录中"
	}
	tip, _ := windows.UTF16FromString(displayName + " · " + status + "  " + a.cfg.Shortcut)
	copy(d.tip[:], tip)
	ok, _, _ := notifyIcon.Call(operation, uintptr(unsafe.Pointer(&d)))
	return ok != 0
}

func (a *application) menu() {
	a.dismissHover()
	a.inMenu = true
	defer func() { a.inMenu = false }()
	menu, _, _ := user.NewProc("CreatePopupMenu").Call()
	defer user.NewProc("DestroyMenu").Call(menu)
	add := func(id uintptr, label string) {
		user.NewProc("AppendMenuW").Call(menu, 0, id, uintptr(unsafe.Pointer(wide(label))))
	}
	add(1, "打开麻薯剪贴板\t"+a.cfg.Shortcut)
	if a.cfg.recording() {
		add(2, "暂停记录")
		add(3, "忽略下一次复制")
	} else {
		add(2, "恢复记录")
	}
	add(4, "设置")
	add(5, "退出")
	p := cursorPosition()
	if !a.visible {
		a.rememberTarget()
	}
	setForeground.Call(a.hwnd)
	id, _, _ := user.NewProc("TrackPopupMenu").Call(menu, 0x102, uintptr(p.x), uintptr(p.y), 0, a.hwnd, 0)
	post.Call(a.hwnd, 0, 0, 0)
	switch id {
	case 1:
		a.open("")
	case 2:
		a.pause()
	case 3:
		a.skip = true
	case 4:
		a.open("general")
	case 5:
		a.quit()
	}
}
