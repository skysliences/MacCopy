package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"mochiclip/internal/history"
)

type request struct {
	Seq                                           int
	Op                                            string
	Settings                                      settings
	Query                                         history.Query
	ID                                            int64
	IDs                                           []int64
	Key, Title, Text                              string
	All, Paste, Plain, Extracted, Dialog, Preview bool
}

func (a *application) send(data any) {
	b, err := json.Marshal(data)
	if err == nil {
		a.web.Eval("window.receive(" + string(b) + ")")
	}
}

func (a *application) emit(event string, data any) {
	a.send(map[string]any{"event": event, "value": data})
}

func (a *application) reply(seq int, value any, err error) {
	res := map[string]any{"seq": seq, "value": value}
	if err != nil {
		res["error"] = err.Error()
	}
	a.send(res)
}

func (a *application) handle(msg string) {
	var r request
	if err := json.Unmarshal([]byte(msg), &r); err != nil {
		a.reply(r.Seq, nil, errors.New("请求格式错误"))
		return
	}
	if a.store == nil {
		switch r.Op {
		case "ready", "quit", "hide", "drag", "layout", "apply", "chooseFolder":
		default:
			a.reply(r.Seq, nil, errors.New("请先选择本地存储目录"))
			return
		}
	}
	switch r.Op {
	case "ready":
		a.ready = true
		a.syncFloatingIcon()
		a.emit("init", map[string]any{"settings": a.cfg, "root": a.root})
		if a.startInTray {
			a.web.Hide()
			a.startInTray = false
		} else {
			a.open("")
		}
		a.configureUpdates()
		return
	case "checkUpdates":
		a.checkUpdates(true)
		return
	case "quit":
		a.quit()
		return
	case "hide":
		a.hide()
		return
	case "drag":
		post.Call(a.hwnd, wmDrag, 0, 0)
		return
	case "layout":
		if r.Dialog {
			a.cancelHover()
		}
		a.dialog, a.preview = r.Dialog, r.Preview
		if a.visible {
			a.layout(false)
		}
		return
	case "list":
		a.cancelSearch()
		ctx, cancel := context.WithCancel(a.ctx)
		a.cancelSearch = cancel
		q := r.Query
		q.Sort, q.Mode, q.OmitThumbnails = a.cfg.Sort, a.cfg.Mode, true
		db := a.store
		count := len(a.stack.ids)
		a.workers.Go(func() {
			page, err := db.List(ctx, q, time.Now())
			a.enqueue(func() {
				if ctx.Err() != nil || db != a.store {
					a.reply(r.Seq, nil, nil)
					return
				}
				a.reply(r.Seq, map[string]any{"page": page, "stack": count}, err)
			})
		})
		return
	case "detail", "thumb":
		db := a.store
		a.workers.Go(func() {
			var data any
			var err error
			if r.Op == "thumb" {
				var item history.Item
				item, err = db.Info(r.ID)
				data = item.Thumbnail
			} else {
				c, e := db.Get(r.ID)
				err = e
				url := ""
				if len(c.PNG) > 0 {
					url = "data:image/png;base64," + base64.StdEncoding.EncodeToString(c.PNG)
				}
				data = map[string]any{"text": c.Text, "image": url, "ocr": c.OCR, "rich": len(c.HTML)+len(c.RTF) > 0}
			}
			a.enqueue(func() {
				if db != a.store || !a.visible {
					a.reply(r.Seq, nil, nil)
					return
				}
				a.reply(r.Seq, data, err)
			})
		})
		return
	}
	var data any
	var err error
	switch r.Op {
	case "apply":
		err = a.apply(r.Settings)
	case "pause":
		a.pause()
	case "openFolder":
		err = windows.ShellExecute(windows.Handle(a.hwnd), wide("open"), wide(a.cfg.Directory), nil, nil, 1)
	case "chooseFolder":
		data, err = a.chooseFolder()
	case "copy":
		err = a.copyItems(r.IDs, r.Plain, r.Paste, r.Extracted)
	case "stop":
		a.stopStack()
	case "pins":
		data, err = a.store.Pins()
	case "pin":
		err = a.store.Pin(r.ID, r.Key, a.cfg.Daily)
	case "delete":
		a.stopStack()
		err = a.store.DeleteMany(r.IDs)
	case "reorder":
		err = a.store.ReorderPins(r.IDs)
	case "edit":
		if strings.ContainsRune(r.Text, 0) {
			err = errors.New("正文含有无效字符")
			break
		}
		err = a.store.Edit(r.ID, strings.TrimSpace(r.Title), r.Text)
	case "clear":
		a.cancelSearch()
		a.epoch.Add(1)
		a.stopStack()
		a.writing.Lock()
		err = a.store.Clear(r.All)
		a.writing.Unlock()
	default:
		err = errors.New("未知操作")
	}
	a.reply(r.Seq, data, err)
}
