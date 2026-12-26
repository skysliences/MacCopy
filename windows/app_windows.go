package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"

	"mochiclip/internal/clipboard"
	"mochiclip/internal/history"
	"mochiclip/internal/model"
	"mochiclip/internal/ocr"
)

type application struct {
	hwnd, icon, target, taskbarCreated            uintptr
	web                                           *edge.Chromium
	floating                                      floatingIcon
	hover                                         hoverState
	updates                                       updateState
	login                                         runKey
	startInTray                                   bool
	ready, visible, dialog, preview, inMenu, skip bool
	warning                                       string
	root                                          string
	cfg                                           settings
	store                                         *history.Store
	lastSequence                                  uint32
	targetPID                                     uint32
	ctx                                           context.Context
	cancel, cancelSearch                          context.CancelFunc
	pending                                       sync.Mutex
	tasks                                         []func()
	captures                                      chan capture
	images                                        chan imageJob
	workers                                       sync.WaitGroup
	epoch                                         atomic.Uint64
	writing                                       sync.Mutex
	stack                                         pasteStack
}

type capture struct {
	store *history.Store
	cfg   settings
	seq   uint32
	epoch uint64
	when  time.Time
}
type imageJob struct {
	store *history.Store
	id    int64
}

func openLocal(dir string) (*history.Store, error) {
	if !filepath.IsAbs(dir) || len(filepath.VolumeName(dir)) != 2 || strings.ContainsAny(dir[2:], ":*?") {
		return nil, errors.New(`请使用本地绝对路径，例如 D:\MochiClip`)
	}
	drive := windows.GetDriveType(wide(filepath.VolumeName(dir) + `\`))
	if drive != windows.DRIVE_FIXED && drive != windows.DRIVE_REMOVABLE && drive != windows.DRIVE_RAMDISK {
		return nil, errors.New("请使用本地磁盘上的可写目录")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	if v := filepath.VolumeName(resolved); len(v) != 2 || windows.GetDriveType(wide(v+`\`)) == windows.DRIVE_REMOTE {
		return nil, errors.New("数据库不能位于网络共享")
	}
	return history.Open(filepath.Join(resolved, "Storage.sqlite"))
}

func newApp(root string) (*application, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	cfg, err := loadSettings(root)
	if err != nil {
		return nil, fmt.Errorf("无法读取本机设置 %s，%w", root, err)
	}
	var db *history.Store
	var warning string
	if cfg.Setup {
		db, err = openLocal(cfg.Directory)
		if err != nil {
			// A removable drive can disappear. Require a fresh choice before
			// storing anything elsewhere, and leave the saved settings intact.
			cfg.Setup, cfg.Consent, cfg.Paused = false, false, false
			warning = "无法打开原目录，记录已关闭。请重新连接磁盘或更改路径。"
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := &application{root: root, cfg: cfg, store: db, warning: warning, ctx: ctx, cancel: cancel, cancelSearch: func() {},
		captures: make(chan capture, 16), images: make(chan imageJob, 64)}
	a.workers.Go(a.captureLoop)
	a.workers.Go(a.recognitionLoop)
	return a, nil
}

func (a *application) shutdown() {
	a.cancel()
	a.workers.Wait()
	if a.store == nil {
		return
	}
	if a.cfg.ClearOnQuit && a.cfg.Setup && a.ready {
		if err := a.store.Clear(false); err != nil {
			messageBox("未能清除普通记录，" + err.Error())
		}
	}
	a.store.Close()
}
func (a *application) quit() { user.NewProc("PostQuitMessage").Call(0) }

// Only the Win32 message thread touches WebView2 or the panel's mutable state.
func (a *application) enqueue(f func()) {
	a.pending.Lock()
	a.tasks = append(a.tasks, f)
	a.pending.Unlock()
	post.Call(a.hwnd, wmTask, 0, 0)
}
func (a *application) drain() {
	a.pending.Lock()
	tasks := a.tasks
	a.tasks = nil
	a.pending.Unlock()
	for _, f := range tasks {
		f()
	}
}
func (a *application) warn(s string) {
	if a.visible {
		a.emit("error", s)
	} else {
		a.warning = s
	}
}

func (a *application) apply(s settings) (err error) {
	// Native state can change while a settings draft is open.
	s.IconPosition = a.cfg.IconPosition
	s.LastUpdateCheck = a.cfg.LastUpdateCheck
	s.Directory = filepath.Clean(strings.TrimSpace(s.Directory))
	if err := s.validate(); err != nil {
		return err
	}
	old := a.cfg
	if !s.Setup {
		return errors.New("请完成首次设置")
	}
	db := a.store
	if db == nil || !strings.EqualFold(s.Directory, old.Directory) {
		var err error
		if db, err = openLocal(s.Directory); err != nil {
			return err
		}
		defer func() {
			if a.store != db {
				db.Close()
			}
		}()
	}
	if s.Shortcut != old.Shortcut {
		unregisterHotKey.Call(a.hwnd, 1)
		defer func() {
			if a.cfg.Shortcut != s.Shortcut {
				a.register(old.Shortcut)
			}
		}()
		if err := a.register(s.Shortcut); err != nil {
			return err
		}
	}
	if s.LaunchAtLogin != old.LaunchAtLogin {
		exe, pathErr := os.Executable()
		if pathErr != nil {
			return pathErr
		}
		undo, changeErr := changeLogin(a.login, exe, s.LaunchAtLogin)
		if changeErr != nil {
			return fmt.Errorf("无法更改开机启动，%w", changeErr)
		}
		if undo != nil {
			defer func() {
				if err != nil {
					err = errors.Join(err, undo())
				}
			}()
		}
	}
	if err := s.persist(a.root); err != nil {
		return err
	}
	a.cancelSearch()
	a.epoch.Add(1)
	a.writing.Lock()
	defer a.writing.Unlock()
	if s.Daily < old.Daily || (a.store != nil && db != a.store) {
		if err := db.Trim(s.Daily); err != nil {
			return errors.Join(err, old.persist(a.root))
		}
	}
	if db != a.store {
		a.stopStack()
		if a.store != nil {
			a.store.Close()
		}
		a.store = db
	}
	a.lastSequence = clipboard.Sequence()
	a.cfg = s
	if !old.Setup || old.ShowFloatingIcon != s.ShowFloatingIcon ||
		old.FloatingIconSize != s.FloatingIconSize || old.FloatingIconTransparency != s.FloatingIconTransparency {
		a.syncFloatingIcon()
	}
	a.skip = false
	a.tray(1)
	if a.visible {
		a.layout(!old.Setup)
	}
	a.emit("settings", s)
	if !old.Setup || old.AutoCheckUpdates != s.AutoCheckUpdates {
		a.configureUpdates()
	}
	return nil
}

func (a *application) pause() {
	s := a.cfg
	if !s.Setup || !s.Consent || !(s.Text || s.Images || s.Files) {
		a.open("privacy")
		return
	}
	s.Paused = !s.Paused
	if err := a.apply(s); err != nil {
		a.warn(err.Error())
	}
}

func (a *application) capture() {
	seq := clipboard.Sequence()
	if seq == a.lastSequence {
		return
	}
	a.lastSequence = seq
	if a.stack.seq != seq {
		a.stopStack()
	}
	if !a.cfg.recording() {
		return
	}
	if a.skip {
		a.skip = false
		return
	}
	job := capture{a.store, a.cfg, seq, a.epoch.Load(), time.Now()}
	select {
	case a.captures <- job:
	default:
		// Intermediate changes no longer exist in the system clipboard.
		select {
		case <-a.captures:
		default:
		}
		a.captures <- job
	}
}

func (a *application) captureLoop() {
	for {
		select {
		case <-a.ctx.Done():
			return
		case job := <-a.captures:
			if job.epoch != a.epoch.Load() {
				continue
			}
			if err := a.record(job); err != nil && job.epoch == a.epoch.Load() {
				a.enqueue(func() { a.warn("无法保存这次复制，" + err.Error()) })
			}
		}
	}
}

func (a *application) record(job capture) error {
	s := job.cfg
	c, err := clipboard.Read(a.hwnd, clipboard.Options{Text: s.Text, Images: s.Images, Files: s.Files, Rich: s.Rich, AllowSource: s.allowSource, Sequence: job.seq})
	if err != nil || c.Kind == "" {
		return err
	}
	rules, err := s.exclusions()
	if err != nil {
		return err
	}
	for _, re := range rules {
		if re.MatchString(c.Text) {
			return nil
		}
	}
	// A pasteboard read may finish after a clear or path change. Commit
	// under the same lock as those actions, then re-check its generation.
	a.writing.Lock()
	defer a.writing.Unlock()
	if job.epoch != a.epoch.Load() || a.ctx.Err() != nil {
		return nil
	}
	id, err := job.store.Save(c, job.when, s.Daily)
	if err != nil {
		return err
	}
	a.changed(job.store)
	if c.Kind == "image" && s.OCR {
		// Queue references, never an unbounded chain of decoded bitmaps.
		select {
		case a.images <- imageJob{job.store, id}:
		default:
		}
	}
	return nil
}
func (a *application) changed(db *history.Store) {
	a.enqueue(func() {
		if a.visible && db == a.store {
			a.emit("refresh", nil)
		}
	})
}
func (a *application) recognitionLoop() {
	for {
		select {
		case <-a.ctx.Done():
			return
		case job := <-a.images:
			c, err := job.store.Get(job.id)
			if err != nil || len(c.PNG) == 0 || c.OCR != "" {
				continue
			}
			ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
			text, err := ocr.Recognize(ctx, c.PNG)
			cancel()
			if err != nil || strings.TrimSpace(text) == "" {
				continue
			}
			a.enqueue(func() {
				if job.store == a.store && a.cfg.OCR && job.store.SetOCR(job.id, text) == nil && a.visible {
					a.emit("refresh", nil)
				}
			})
		}
	}
}

type pasteStack struct {
	ids            []int64
	seq            uint32
	plain, pressed bool
}

func (a *application) stopStack() {
	if len(a.stack.ids) > 0 {
		killTimer.Call(a.hwnd, 1)
		killTimer.Call(a.hwnd, 2)
	}
	a.stack = pasteStack{}
}
func (a *application) write(id int64, plain, extracted bool) error {
	c, err := a.store.Get(id)
	if err != nil {
		return err
	}
	if extracted {
		if c.OCR == "" {
			return errors.New("图片没有可复制的识别文字")
		}
		c = model.Content{Kind: "text", Text: c.OCR}
	}
	if err = clipboard.Write(a.hwnd, c, plain); err != nil {
		return err
	}
	a.lastSequence = clipboard.Sequence()
	if !extracted {
		return a.store.Touch(id, time.Now(), a.cfg.Daily)
	}
	return nil
}
func (a *application) copyItems(ids []int64, plain, paste, extracted bool) error {
	if len(ids) == 0 {
		return errors.New("请先选择记录")
	}
	a.stopStack()
	if err := a.write(ids[0], plain, extracted); err != nil {
		return err
	}
	if len(ids) > 1 {
		a.stack = pasteStack{ids: ids[1:], seq: a.lastSequence, plain: plain}
		setTimer.Call(a.hwnd, 1, 16, 0)
	}
	target := a.target
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(windows.HWND(target), &pid); err != nil || pid == 0 || pid != a.targetPID {
		target = 0
	}
	a.hide()
	if target != 0 && target != a.hwnd {
		setForeground.Call(target)
	}
	if paste {
		seq := a.lastSequence
		a.workers.Go(func() {
			time.Sleep(60 * time.Millisecond)
			if seq != clipboard.Sequence() || a.ctx.Err() != nil {
				return
			}
			err := clipboard.Paste(target)
			a.enqueue(func() {
				if seq != clipboard.Sequence() {
					return
				}
				if err != nil {
					a.warn(err.Error())
					return
				}
				if len(a.stack.ids) > 0 {
					a.scheduleNext()
				}
			})
		})
	}
	return nil
}

// While an explicit multi-selection is active, detect just Ctrl+V release.
// Do not install a global keyboard hook or interfere with normal paste.
func (a *application) scheduleNext() {
	killTimer.Call(a.hwnd, 1)
	setTimer.Call(a.hwnd, 2, 160, 0)
}
func (a *application) timer(id uintptr) {
	if len(a.stack.ids) == 0 {
		return
	}
	if a.stack.seq != clipboard.Sequence() {
		a.stopStack()
		return
	}
	if id == 1 {
		v, _, _ := keyState.Call('V')
		ctrl, _, _ := keyState.Call(0x11)
		if ctrl&v&0x8000 != 0 {
			a.stack.pressed = true
		}
		if a.stack.pressed && v&0x8000 == 0 {
			a.scheduleNext()
		}
		return
	}
	if id != 2 {
		return
	}
	killTimer.Call(a.hwnd, 2)
	if err := a.write(a.stack.ids[0], a.stack.plain, false); err != nil {
		a.stopStack()
		a.warn(err.Error())
		return
	}
	a.stack.ids = a.stack.ids[1:]
	if len(a.stack.ids) > 0 {
		a.stack.seq = a.lastSequence
		a.stack.pressed = false
		setTimer.Call(a.hwnd, 1, 16, 0)
	} else {
		a.stopStack()
	}
	if a.visible {
		a.emit("refresh", nil)
	}
}
