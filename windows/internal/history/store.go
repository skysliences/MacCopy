// Package history keeps clipboard contents, browsing metadata and the searchable
// index in one local database. Changes to all three commit or roll back together.
package history

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/image/draw"
	"modernc.org/sqlite"

	"mochiclip/internal/model"
)

type Store struct{ db *sql.DB }

type Item struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Snippet   string `json:"snippet"`
	Source    string `json:"source"`
	Pin       string `json:"pin"`
	Thumbnail string `json:"thumbnail,omitempty"`
	First     int64  `json:"first"`
	Last      int64  `json:"last"`
	Count     int    `json:"count"`
}

// The bundled SQLite has FTS5. Do not put raw binary formats into the search
// index, or read them to display the timeline. AUTOINCREMENT keeps delayed
// operations such as OCR from targeting new rows after the user clears history.
const schema = `
CREATE TABLE items (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 kind TEXT NOT NULL, digest BLOB NOT NULL, source TEXT NOT NULL,
 first_ms INTEGER NOT NULL, last_ms INTEGER NOT NULL, copies INTEGER NOT NULL DEFAULT 1,
 pin TEXT NOT NULL DEFAULT '', pin_order INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX duplicate ON items(digest, last_ms DESC, id DESC);
CREATE INDEX timeline ON items(last_ms DESC, id DESC) WHERE pin='';
CREATE INDEX display_order ON items((pin<>'') DESC, pin_order, last_ms DESC, id DESC);
CREATE UNIQUE INDEX assigned ON items(pin) WHERE pin<>'';
CREATE TABLE documents (
 id INTEGER PRIMARY KEY REFERENCES items(id) ON DELETE CASCADE,
 title TEXT NOT NULL DEFAULT '', snippet TEXT NOT NULL, thumbnail TEXT NOT NULL,
 body TEXT NOT NULL, ocr TEXT NOT NULL
);
CREATE TABLE formats (
 id INTEGER PRIMARY KEY REFERENCES items(id) ON DELETE CASCADE,
 paths BLOB, png BLOB, html BLOB, rtf BLOB
);
CREATE VIRTUAL TABLE terms USING fts5(text, content='', tokenize='trigram case_sensitive 1');
INSERT INTO terms(terms, rank) VALUES('secure-delete', 1);
CREATE TRIGGER add_terms AFTER INSERT ON documents BEGIN
 INSERT INTO terms(rowid,text) VALUES(new.id,maccopy_terms(new.title || char(10) || new.body || char(10) || new.ocr));
END;
CREATE TRIGGER delete_terms AFTER DELETE ON documents BEGIN
 INSERT INTO terms(terms,rowid,text) VALUES('delete',old.id,maccopy_terms(old.title || char(10) || old.body || char(10) || old.ocr));
END;
CREATE TRIGGER change_terms AFTER UPDATE OF title,body,ocr ON documents BEGIN
 INSERT INTO terms(terms,rowid,text) VALUES('delete',old.id,maccopy_terms(old.title || char(10) || old.body || char(10) || old.ocr));
 INSERT INTO terms(rowid,text) VALUES(new.id,maccopy_terms(new.title || char(10) || new.body || char(10) || new.ocr));
END;
PRAGMA application_id=0x4d435731;
PRAGMA user_version=1;`

func init() {
	// Existing SQLite triggers depend on this function name across upgrades.
	sqlite.MustRegisterDeterministicScalarFunction("maccopy_terms", 1,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			text, ok := args[0].(string)
			if !ok {
				return nil, errors.New("历史索引内容无效")
			}
			return indexText(text), nil
		})
}

// Open expects the full filename. Never replace a database that fails to open.
func Open(path string) (*Store, error) {
	if path == "" || strings.Contains(path, "?") || strings.HasPrefix(path, "file:") {
		return nil, errors.New("无效的数据库路径")
	}
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return nil, err
		}
		if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
			return nil, errors.New("数据库路径必须指向普通文件")
		}
		file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
		if err != nil {
			return nil, err
		}
		if err := file.Close(); err != nil {
			return nil, err
		}
	}
	// Apply to every connection: database/sql may discard a connection after
	// interrupting a search. Child rows must still cascade on the next delete.
	const options = "?_pragma=foreign_keys(ON)&_pragma=secure_delete(ON)&_pragma=temp_store(MEMORY)&_pragma=busy_timeout(3000)"
	db, err := sql.Open("sqlite", path+options)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db}
	if err := s.initialize(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) initialize() error {
	var appID, version int
	if err := s.db.QueryRow("PRAGMA application_id").Scan(&appID); err != nil {
		return err
	}
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if appID == 0x4d435731 { // MCW1
		if version != 1 {
			return errors.New("历史数据库版本不兼容，请更新麻薯剪贴板")
		}
		_, err := s.db.Exec("SELECT id FROM items JOIN documents USING(id) JOIN formats USING(id) LIMIT 0")
		return err
	}
	// A user-selected directory may already have another app's Storage.sqlite.
	var objects int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM sqlite_schema").Scan(&objects); err != nil {
		return err
	}
	if appID != 0 || version != 0 || objects != 0 {
		return errors.New("目录中已有其他数据库，请选择单独的存储目录")
	}
	return s.write(func(tx *sql.Tx) error {
		_, err := tx.Exec(schema)
		return err
	})
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) write(f func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Save merges the most recent copy with the same primary content and all
// supplied rich formats. Copying plain text again preserves the richer original.
func (s *Store) Save(c model.Content, now time.Time, daily int) (int64, error) {
	var paths []byte
	var digest [32]byte
	switch c.Kind {
	case "text":
		digest = sha256.Sum256([]byte(c.Text))
	case "files":
		if len(c.Files) == 0 {
			return 0, errors.New("文件列表为空")
		}
		paths, _ = json.Marshal(c.Files)
		digest = sha256.Sum256(paths)
		c.Text = strings.Join(c.Files, "\n")
	case "image":
		if len(c.PNG) == 0 {
			return 0, errors.New("图片为空")
		}
		digest = sha256.Sum256(c.PNG)
	default:
		return 0, errors.New("不支持的剪贴板格式")
	}

	var id int64
	err := s.write(func(tx *sql.Tx) error {
		query := "SELECT id FROM items JOIN formats USING(id) WHERE digest=? AND kind=?"
		args := []any{digest[:], c.Kind}
		if len(c.HTML) > 0 {
			query += " AND html=?"
			args = append(args, c.HTML)
		}
		if len(c.RTF) > 0 {
			query += " AND rtf=?"
			args = append(args, c.RTF)
		}
		err := tx.QueryRow(query+" ORDER BY last_ms DESC,id DESC LIMIT 1", args...).Scan(&id)
		if err == nil {
			return touch(tx, id, now, daily)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		result, err := tx.Exec(`INSERT INTO items(kind,digest,source,first_ms,last_ms)
			VALUES(?,?,?,?,?)`, c.Kind, digest[:], c.Source, now.UnixMilli(), now.UnixMilli())
		if err != nil {
			return err
		}
		if id, err = result.LastInsertId(); err != nil {
			return err
		}
		preview := c.Text
		if c.Kind == "image" {
			preview = c.OCR
		}
		if _, err := tx.Exec(`INSERT INTO documents(id,snippet,thumbnail,body,ocr)
			VALUES(?,?,?,?,?)`, id, excerpt(preview, 0), thumbnail(c.PNG), c.Text, c.OCR); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO formats(id,paths,png,html,rtf)
			VALUES(?,?,?,?,?)`, id, paths, c.PNG, c.HTML, c.RTF); err != nil {
			return err
		}
		return trimDay(tx, now, daily)
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

func (s *Store) Touch(id int64, now time.Time, daily int) error {
	return s.write(func(tx *sql.Tx) error { return touch(tx, id, now, daily) })
}

func touch(tx *sql.Tx, id int64, now time.Time, daily int) error {
	if err := changed(tx.Exec("UPDATE items SET copies=copies+1,last_ms=? WHERE id=?", now.UnixMilli(), id)); err != nil {
		return err
	}
	return trimDay(tx, now, daily)
}

func changed(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return err
}

func (s *Store) Get(id int64) (model.Content, error) {
	var c model.Content
	var paths []byte
	err := s.db.QueryRow(`SELECT kind,body,source,ocr,paths,png,html,rtf FROM items
		JOIN documents USING(id) JOIN formats USING(id) WHERE id=?`, id).
		Scan(&c.Kind, &c.Text, &c.Source, &c.OCR, &paths, &c.PNG, &c.HTML, &c.RTF)
	if err == nil && len(paths) > 0 {
		err = json.Unmarshal(paths, &c.Files)
	}
	return c, err
}

// Editing an alias does not alter clipboard formats. Editing text intentionally
// replaces HTML and RTF so a subsequent paste cannot restore the old text.
func (s *Store) Edit(id int64, title, text string) error {
	return s.write(func(tx *sql.Tx) error {
		var kind, body string
		if err := tx.QueryRow("SELECT kind,body FROM items JOIN documents USING(id) WHERE id=?", id).
			Scan(&kind, &body); err != nil {
			return err
		}
		if kind != "text" || body == text {
			_, err := tx.Exec("UPDATE documents SET title=? WHERE id=?", title, id)
			return err
		}
		digest := sha256.Sum256([]byte(text))
		if _, err := tx.Exec("UPDATE items SET digest=? WHERE id=?", digest[:], id); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE formats SET html=NULL,rtf=NULL WHERE id=?", id); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE documents SET title=?,body=?,snippet=? WHERE id=?", title, text, excerpt(text, 0), id)
		return err
	})
}

func (s *Store) SetOCR(id int64, text string) error {
	return changed(s.db.Exec(`UPDATE documents SET ocr=?,snippet=?
		WHERE id IN (SELECT id FROM items WHERE id=? AND kind='image')`, text, excerpt(text, 0), id))
}

func (s *Store) Pins() ([]string, error) {
	rows, err := s.db.Query("SELECT pin FROM items WHERE pin<>'' ORDER BY pin_order")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	pins := []string{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		pins = append(pins, key)
	}
	return pins, rows.Err()
}

func (s *Store) Pin(id int64, key string, daily int) error {
	key = strings.ToLower(key)
	if key != "" && (len(key) != 1 || key[0] < 'a' || key[0] > 'z') {
		return errors.New("置顶快捷键必须是一个英文字母")
	}
	return s.write(func(tx *sql.Tx) error {
		var last int64
		if key == "" {
			if err := tx.QueryRow("UPDATE items SET pin='',pin_order=0 WHERE id=? RETURNING last_ms", id).Scan(&last); err != nil {
				return err
			}
			return trimDay(tx, time.UnixMilli(last), daily)
		}
		var taken bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM items WHERE pin<>'' AND pin=? AND id<>?)", key, id).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return errors.New("该置顶快捷键已被使用")
		}
		return changed(tx.Exec(`UPDATE items SET pin=?,pin_order=CASE WHEN pin=''
			THEN (SELECT COALESCE(MAX(pin_order),0)+1 FROM items WHERE pin<>'') ELSE pin_order END WHERE id=?`, key, id))
	})
}

// ReorderPins accepts the complete pinned list. A stale or filtered view must
// never move unseen items or leave multiple items in the same position.
func (s *Store) ReorderPins(ids []int64) error {
	return s.write(func(tx *sql.Tx) error {
		rows, err := tx.Query("SELECT id FROM items WHERE pin<>''")
		if err != nil {
			return err
		}
		defer rows.Close()
		unordered := make(map[int64]bool)
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return err
			}
			unordered[id] = true
		}
		if err := rows.Err(); err != nil {
			return err
		}
		invalid := errors.New("置顶列表不完整或已更改，请刷新后再排序")
		for _, id := range ids {
			if !unordered[id] {
				return invalid
			}
			delete(unordered, id)
		}
		if len(unordered) != 0 {
			return invalid
		}
		for i, id := range ids {
			if err := changed(tx.Exec("UPDATE items SET pin_order=? WHERE id=?", i+1, id)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) Delete(id int64) error {
	return changed(s.db.Exec("DELETE FROM items WHERE id=?", id))
}

// DeleteMany removes the full selection in one transaction. A missing or
// duplicated ID rolls back the entire operation, including changes to FTS.
func (s *Store) DeleteMany(ids []int64) error {
	return s.write(func(tx *sql.Tx) error { return deleteItems(tx, ids) })
}

func deleteItems(tx *sql.Tx, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	stmt, err := tx.Prepare("DELETE FROM items WHERE id=?")
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, id := range ids {
		if err := changed(stmt.Exec(id)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Clear(all bool) error {
	query := "DELETE FROM items"
	if !all {
		query += " WHERE pin=''"
	}
	_, err := s.db.Exec(query)
	return err
}

func thumbnail(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Height < 1 || cfg.Width < 1 || cfg.Width > 64_000_000/cfg.Height {
		return ""
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return ""
	}
	scale := min(1.0, 128.0/float64(cfg.Width), 64.0/float64(cfg.Height))
	if scale < 1 {
		w, h := max(1, int(float64(cfg.Width)*scale)), max(1, int(float64(cfg.Height)*scale))
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
		src = dst
	}
	var b bytes.Buffer
	if err := png.Encode(&b, src); err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}
