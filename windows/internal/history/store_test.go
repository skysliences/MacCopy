package history

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"mochiclip/internal/model"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func openTest(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	check(t, err)
	t.Cleanup(func() { check(t, s.Close()) })
	return s
}

func put(t *testing.T, s *Store, at time.Time, body string) int64 {
	t.Helper()
	id, err := s.Save(model.Content{Kind: "text", Text: body}, at, 5000)
	check(t, err)
	return id
}

func list(t *testing.T, s *Store, now time.Time, q Query, expected ...int64) Page {
	t.Helper()
	p, err := s.List(t.Context(), q, now)
	check(t, err)
	var ids []int64
	for _, item := range p.Items {
		ids = append(ids, item.ID)
	}
	if !slices.Equal(ids, expected) {
		t.Fatalf("%+v: got IDs %v, want %v", q, ids, expected)
	}
	return p
}

func TestMergeAndEditAcrossLaunches(t *testing.T) {
	path := filepath.Join(t.TempDir(), "本地 剪贴板", "history.sqlite")
	s := openTest(t, path)
	now := time.Now().Truncate(time.Millisecond)
	old := now.AddDate(0, 0, -40)
	content := model.Content{Kind: "text", Source: "writer.exe", Text: "before", HTML: []byte("<b>before</b>"), RTF: []byte("rtf")}
	id, err := s.Save(content, old, 5000)
	check(t, err)
	check(t, s.Edit(id, "别名", "before"))
	check(t, s.Pin(id, "B", 5000))
	check(t, s.Close())
	s = openTest(t, path)

	id2 := put(t, s, now, "before")
	if id2 != id {
		t.Fatalf("duplicate assigned new ID %d", id2)
	}
	got, err := s.Get(id)
	check(t, err)
	if !reflect.DeepEqual(got, content) {
		t.Fatalf("rich formats lost: %+v", got)
	}
	item, err := s.Info(id)
	check(t, err)
	if item.First != old.UnixMilli() || item.Last != now.UnixMilli() || item.Count != 2 || item.Pin != "b" || item.Title != "别名" {
		t.Fatalf("metadata lost: %+v", item)
	}
	check(t, s.Edit(id, "新名字", "after"))
	got, err = s.Get(id)
	check(t, err)
	if got.Text != "after" || len(got.HTML)+len(got.RTF) != 0 {
		t.Fatalf("stale rich formats after editing: %+v", got)
	}
	if put(t, s, now, "after") != id {
		t.Fatal("edit did not update duplicate detection")
	}
	list(t, s, now, Query{Text: "别名"})
	list(t, s, now, Query{Text: "新"}, id)
	list(t, s, now, Query{Text: "BEFORE"})
	list(t, s, now, Query{Text: "AFTER"}, id)
	content.Text, content.HTML = "after", []byte("<i>after</i>")
	distinct, err := s.Save(content, now, 5000)
	check(t, err)
	if distinct == id {
		t.Fatal("richer clipboard flavor was discarded")
	}
}

func TestTimelineAcrossDSTAndGaps(t *testing.T) {
	loc, err := time.LoadLocation("America/Los_Angeles")
	check(t, err)
	s := openTest(t, ":memory:")
	now := time.Date(2025, 3, 14, 12, 0, 0, 0, loc)
	boundary := time.Date(2025, 3, 8, 0, 0, 0, 0, loc)
	older := put(t, s, boundary.Add(-time.Second), "older")
	recent := put(t, s, boundary, "recent")
	gap := put(t, s, now.AddDate(0, 0, -60), "gap")
	pin := put(t, s, now.AddDate(0, 0, -30), "pin")
	check(t, s.Pin(pin, "y", 5000))
	frequent := put(t, s, now.AddDate(0, 0, -70), "frequent")
	check(t, s.Touch(frequent, now.AddDate(0, 0, -1), 5000))
	later := put(t, s, now.AddDate(0, 0, -1).Add(time.Hour), "later")
	today := put(t, s, now, "today")
	p := list(t, s, now, Query{Weeks: 1}, pin, today, later, frequent, recent)
	if !p.More || p.Total != 7 {
		t.Fatalf("unexpected paging: %+v", p)
	}
	list(t, s, now, Query{Weeks: 2, Sort: "count"}, pin, today, frequent, later, recent, older)
	p = list(t, s, now, Query{Weeks: 3, Sort: "first"}, pin, today, later, frequent, recent, older, gap)
	if p.More {
		t.Fatal("did not skip an empty month")
	}
}

func TestRetentionAndClearing(t *testing.T) {
	s := openTest(t, ":memory:")
	now := time.Date(2025, 3, 10, 12, 0, 0, 0, time.Local)
	old := now.AddDate(0, 0, -50)
	pin := put(t, s, old, "record pinned")
	check(t, s.Pin(pin, "x", 1))
	put(t, s, old.Add(time.Minute), "record old")
	retained := put(t, s, old.Add(2*time.Minute), "record retained")
	discarded := put(t, s, now, "record today")
	newer, err := s.Save(model.Content{Kind: "text", Text: "record newer"}, now.Add(time.Minute), 1)
	check(t, err)
	if _, err := s.Get(discarded); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("excess item still accessible: %v", err)
	}
	if err := s.Pin(newer, "X", 1); err == nil {
		t.Fatal("same key assigned twice")
	}
	check(t, s.Trim(1))
	list(t, s, now, Query{Text: "RECORD"}, pin, newer, retained)
	check(t, s.Pin(pin, "", 1)) // old pin is now the oldest unpinned item on its day
	list(t, s, now, Query{Text: "record"}, newer, retained)
	check(t, s.Pin(retained, "k", 1))
	check(t, s.Clear(false))
	list(t, s, now, Query{Text: "record"}, retained)
	check(t, s.Clear(true))
	list(t, s, now, Query{Text: "record"})
	for _, table := range []string{"items", "documents", "formats", "terms"} {
		var n int
		check(t, s.db.QueryRow("SELECT count(*) FROM "+table).Scan(&n))
		if n != 0 {
			t.Fatalf("orphaned %s rows: %d", table, n)
		}
	}
}

func TestSearch(t *testing.T) {
	s := openTest(t, ":memory:")
	now := time.Now()
	oldBody := strings.Repeat("a中", 6000) + "深海日记 \"hello\" + *"
	old := put(t, s, now.AddDate(0, 0, -40), oldBody)
	pin := put(t, s, now, "hello pinned")
	check(t, s.Pin(pin, "b", 5000))
	keys, err := s.Pins()
	check(t, err)
	if !slices.Equal(keys, []string{"b"}) {
		t.Fatalf("assigned keys: %v", keys)
	}
	recent := put(t, s, now, "hello world")
	for _, term := range []string{"海", "深海", "海日记", `"HELLo" + *`, " + ", " *"} {
		p := list(t, s, now, Query{Text: term}, old)
		if !strings.Contains(p.Items[0].Snippet, "深海日记") || len(p.Items[0].Snippet) > 1024 {
			t.Fatalf("missing or oversize excerpt for %q", term)
		}
	}
	p := list(t, s, now, Query{Text: "HELLO", Limit: 1}, pin, recent)
	if !p.More {
		t.Fatal("pins should not consume the page limit")
	}
	p = list(t, s, now, Query{Text: "hel", Limit: 2}, pin, recent, old)
	if p.More {
		t.Fatal("unexpected extra page")
	}
	list(t, s, now, Query{Text: "^hello.*world", Mode: "regexp"}, recent)
	list(t, s, now, Query{Text: "^hel+o", Mode: "mixed"}, pin, recent)
	list(t, s, now, Query{Text: "hllo", Mode: "fuzzy"}, pin, recent, old)
	list(t, s, now, Query{Text: "hllo", Mode: "mixed"}, pin, recent, old)
	literal := put(t, s, now, "^hel+o")
	list(t, s, now, Query{Text: "^hel+o", Mode: "mixed"}, literal)
	check(t, s.Delete(old))
	list(t, s, now, Query{Text: "海"})
	var hits int
	_, term := matcher("海", "exact")
	check(t, s.db.QueryRow("SELECT count(*) FROM terms WHERE terms MATCH ?", term).Scan(&hits))
	if hits != 0 {
		t.Fatal("deleted item still indexed")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.List(ctx, Query{Text: "hello"}, now); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled search returned %v", err)
	}
}

func TestFilesImageAndDelayedOCR(t *testing.T) {
	s := openTest(t, ":memory:")
	now := time.Now()
	files := []string{`C:\hello world\1.txt`, `D:\数据\图片.jpg`}
	c := model.Content{Kind: "files", Files: files, Text: strings.Join(files, "\n")}
	fileID, err := s.Save(c, now, 5000)
	check(t, err)
	check(t, s.Edit(fileID, "files", "ignored"))
	copyFiles, err := s.Get(fileID)
	check(t, err)
	if !reflect.DeepEqual(c, copyFiles) {
		t.Fatalf("file references changed: %+v", copyFiles)
	}
	var b bytes.Buffer
	check(t, png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 300, 160))))
	c = model.Content{Kind: "image", PNG: b.Bytes()}
	imageID, err := s.Save(c, now, 5000)
	check(t, err)
	check(t, s.SetOCR(imageID, "海边的日落"))
	for _, q := range []Query{{OmitThumbnails: true}, {OmitThumbnails: true, Text: "海"}} {
		p, err := s.List(t.Context(), q, now)
		check(t, err)
		if p.Items[0].Thumbnail != "" {
			t.Fatal("thumbnail loaded for deferred preview")
		}
	}
	p := list(t, s, now, Query{Text: "海"}, imageID)
	thumb, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(p.Items[0].Thumbnail, "data:image/png;base64,"))
	check(t, err)
	config, err := png.DecodeConfig(bytes.NewReader(thumb))
	check(t, err)
	if config.Width > 128 || config.Height > 64 {
		t.Fatal("oversized thumbnail")
	}
	img, err := s.Get(imageID)
	check(t, err)
	if !bytes.Equal(img.PNG, c.PNG) || img.OCR != "海边的日落" {
		t.Fatal("PNG or OCR missing")
	}
	check(t, s.Clear(true))
	next, err := s.Save(c, now, 5000)
	check(t, err)
	if next == imageID || !errors.Is(s.SetOCR(imageID, "late"), sql.ErrNoRows) {
		t.Fatal("delayed OCR updated a newer item")
	}
}

func TestFailurePreservesHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invalid.sqlite")
	const sentinel = "not a database"
	check(t, os.WriteFile(path, []byte(sentinel), 0600))
	if s, err := Open(path); err == nil {
		s.Close()
		t.Fatal("invalid database accepted")
	}
	data, err := os.ReadFile(path)
	check(t, err)
	if string(data) != sentinel {
		t.Fatal("existing file overwritten")
	}

	s := openTest(t, ":memory:")
	now := time.Now()
	keep := put(t, s, now, "keep")
	_, err = s.db.Exec("CREATE TRIGGER fail BEFORE INSERT ON formats BEGIN SELECT raise(ABORT, 'full'); END")
	check(t, err)
	_, err = s.Save(model.Content{Kind: "text", Text: "attempt"}, now, 1)
	if err == nil {
		t.Fatal("incomplete save succeeded")
	}
	list(t, s, now, Query{}, keep)
	list(t, s, now, Query{Text: "attempt"})
}

func TestReconnectKeepsCascadeAndProtectsUnrelatedDatabases(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Storage.sqlite")
	other, err := sql.Open("sqlite", path)
	check(t, err)
	_, err = other.Exec("CREATE TABLE other(value TEXT)")
	check(t, err)
	check(t, other.Close())
	if s, err := Open(path); err == nil {
		s.Close()
		t.Fatal("reused an unrelated app's local database")
	}

	s := openTest(t, filepath.Join(t.TempDir(), "Storage.sqlite"))
	id := put(t, s, time.Now(), "indexed")
	s.db.SetMaxIdleConns(0)
	check(t, s.Delete(id))
	var remaining int
	check(t, s.db.QueryRow(`SELECT (SELECT count(*) FROM formats)
		+ (SELECT count(*) FROM documents) + (SELECT count(*) FROM terms)`).Scan(&remaining))
	if remaining != 0 {
		t.Fatal("orphaned clipboard data after reconnect")
	}
}

func TestConcurrentDuplicate(t *testing.T) {
	s := openTest(t, ":memory:")
	now := time.Now()
	type result struct {
		id  int64
		err error
	}
	const n = 12
	done := make(chan result, n)
	for range n {
		go func() {
			id, err := s.Save(model.Content{Kind: "text", Text: "same"}, now, 1)
			done <- result{id, err}
		}()
	}
	var id int64
	for range n {
		r := <-done
		check(t, r.err)
		if id != 0 && id != r.id {
			t.Fatal("concurrent copies created separate records")
		}
		id = r.id
	}
	p := list(t, s, now, Query{}, id)
	if p.Items[0].Count != n {
		t.Fatal("lost copies")
	}
}

func TestDeleteManyAtomic(t *testing.T) {
	s := openTest(t, ":memory:")
	now := time.Now()
	pin := put(t, s, now, "selected pin")
	check(t, s.Pin(pin, "a", 5000))
	text := put(t, s, now, "selected text")
	keep := put(t, s, now, "keep")
	check(t, s.DeleteMany(nil))
	for _, ids := range [][]int64{{pin, text, -1}, {text, text}} {
		if err := s.DeleteMany(ids); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("stale selection %v returned %v", ids, err)
		}
		list(t, s, now, Query{}, pin, keep, text)
		list(t, s, now, Query{Text: "selected"}, pin, text)
	}
	check(t, s.DeleteMany([]int64{pin, text}))
	list(t, s, now, Query{}, keep)
	list(t, s, now, Query{Text: "selected"})
	keys, err := s.Pins()
	check(t, err)
	if len(keys) != 0 {
		t.Fatal("deleted pin still assigned")
	}
	for _, table := range []string{"documents", "formats", "terms"} {
		var n int
		check(t, s.db.QueryRow("SELECT count(*) FROM "+table).Scan(&n))
		if n != 1 {
			t.Fatalf("orphaned %s rows after deleting selection", table)
		}
	}
}

func TestReorderPinsAtomicAndDurable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.sqlite")
	s := openTest(t, path)
	now := time.Now()
	check(t, s.ReorderPins(nil))
	a := put(t, s, now, "record a")
	b := put(t, s, now, "record b")
	c := put(t, s, now, "record c")
	d := put(t, s, now, "record d")
	check(t, s.Pin(a, "a", 5000))
	check(t, s.Pin(b, "b", 5000))
	check(t, s.Pin(c, "c", 5000))
	for _, ids := range [][]int64{nil, {a, b}, {a, a, c}, {c, b, d}, {c, b, -1}, {c, b, a, d}} {
		if err := s.ReorderPins(ids); err == nil {
			t.Fatalf("accepted invalid pin order %v", ids)
		}
		list(t, s, now, Query{}, a, b, c, d)
	}
	_, err := s.db.Exec(`CREATE TRIGGER fail BEFORE UPDATE OF pin_order ON items
		WHEN new.pin_order=2 BEGIN SELECT raise(ABORT, 'full'); END`)
	check(t, err)
	if err := s.ReorderPins([]int64{c, a, b}); err == nil {
		t.Fatal("unexpected success despite failing second update")
	}
	list(t, s, now, Query{}, a, b, c, d)
	_, err = s.db.Exec("DROP TRIGGER fail")
	check(t, err)
	check(t, s.ReorderPins([]int64{c, a, b}))
	check(t, s.Touch(b, now.Add(time.Second), 5000))
	check(t, s.Close())
	s = openTest(t, path)
	keys, err := s.Pins()
	check(t, err)
	if !slices.Equal(keys, []string{"c", "a", "b"}) {
		t.Fatalf("pin keys changed or order lost: %v", keys)
	}
	list(t, s, now, Query{}, c, a, b, d)
	list(t, s, now, Query{Text: "record"}, c, a, b, d)
	check(t, s.Pin(a, "x", 5000))
	check(t, s.Pin(d, "d", 5000))
	list(t, s, now, Query{}, c, a, b, d)
}
