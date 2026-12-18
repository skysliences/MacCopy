package history

import (
	"context"
	"database/sql"
	"sort"
	"time"
)

type Query struct {
	Text           string `json:"text"`
	Mode           string `json:"mode"`
	Sort           string `json:"sort"`
	Weeks          int    `json:"weeks"`
	Limit          int    `json:"limit"`
	OmitThumbnails bool   `json:"omitThumbnails"`
}

type Page struct {
	Items []Item `json:"items"`
	More  bool   `json:"more"`
	Total int    `json:"total"` // includes all days and pins, independently of the query
}

func midnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// Use calendar boundaries instead of 24h intervals across daylight-saving time.
func trimDay(tx *sql.Tx, now time.Time, daily int) error {
	start := midnight(now)
	_, err := tx.Exec(`DELETE FROM items WHERE id IN (
		SELECT id FROM items WHERE pin='' AND last_ms>=? AND last_ms<?
		ORDER BY last_ms DESC,id DESC LIMIT -1 OFFSET ?)`,
		start.UnixMilli(), start.AddDate(0, 0, 1).UnixMilli(), min(max(daily, 1), 5000))
	return err
}

// Trim applies a changed preference to every date, including unloaded weeks.
func (s *Store) Trim(daily int) error {
	return s.write(func(tx *sql.Tx) error {
		rows, err := tx.Query("SELECT id,last_ms FROM items WHERE pin='' ORDER BY last_ms DESC,id DESC")
		if err != nil {
			return err
		}
		defer rows.Close()
		var expired []int64
		var start int64
		count := 0
		limit := min(max(daily, 1), 5000)
		for rows.Next() {
			var id, last int64
			if err := rows.Scan(&id, &last); err != nil {
				return err
			}
			if count == 0 || last < start {
				start = midnight(time.UnixMilli(last)).UnixMilli()
				count = 0
			}
			count++
			if count > limit {
				expired = append(expired, id)
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		return deleteItems(tx, expired)
	})
}

func (q Query) columns() string {
	thumbnail := "thumbnail"
	if q.OmitThumbnails {
		thumbnail = "''"
	}
	return "id,kind,title,snippet,source,pin," + thumbnail + ",first_ms,last_ms,copies"
}

func (i *Item) fields() []any {
	return []any{&i.ID, &i.Kind, &i.Title, &i.Snippet, &i.Source, &i.Pin, &i.Thumbnail, &i.First, &i.Last, &i.Count}
}

func (s *Store) Info(id int64) (Item, error) {
	var item Item
	err := s.db.QueryRow("SELECT "+Query{}.columns()+" FROM items JOIN documents USING(id) WHERE id=?", id).Scan(item.fields()...)
	return item, err
}

func (s *Store) List(ctx context.Context, q Query, now time.Time) (Page, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Page{}, err
	}
	defer tx.Rollback()
	page := Page{Items: []Item{}}
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM items").Scan(&page.Total); err != nil {
		return Page{}, err
	}
	if q.Text != "" {
		err = page.search(ctx, tx, q)
	} else {
		err = page.browse(ctx, tx, q, now)
	}
	return page, err
}

func (p *Page) browse(ctx context.Context, tx *sql.Tx, q Query, now time.Time) error {
	start := midnight(now).AddDate(0, 0, -6)
	for week := 1; ; week++ {
		var older sql.NullInt64
		if err := tx.QueryRowContext(ctx, "SELECT MAX(last_ms) FROM items WHERE pin='' AND last_ms<?", start.UnixMilli()).
			Scan(&older); err != nil {
			return err
		}
		p.More = older.Valid
		if !p.More || week >= q.Weeks {
			break
		}
		// A previous page starts at the next non-empty unpinned day and goes
		// back six more days. A month-long gap takes only one click to cross.
		start = midnight(time.UnixMilli(older.Int64).In(now.Location())).AddDate(0, 0, -6)
	}

	read := func(where string, args ...any) error {
		rows, err := tx.QueryContext(ctx, "SELECT "+q.columns()+" FROM items JOIN documents USING(id) "+where, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var item Item
			if err := rows.Scan(item.fields()...); err != nil {
				return err
			}
			p.Items = append(p.Items, item)
		}
		return rows.Err()
	}
	if err := read("WHERE pin<>'' ORDER BY pin_order"); err != nil {
		return err
	}
	nPins := len(p.Items)
	if err := read("WHERE pin='' AND last_ms>=? ORDER BY last_ms DESC,id DESC", start.UnixMilli()); err != nil {
		return err
	}
	if q.Sort == "first" || q.Sort == "count" {
		for rest := p.Items[nPins:]; len(rest) > 0; {
			lower := midnight(time.UnixMilli(rest[0].Last).In(now.Location())).UnixMilli()
			next := sort.Search(len(rest), func(i int) bool { return rest[i].Last < lower })
			sort.SliceStable(rest[:next], func(a, b int) bool {
				if q.Sort == "first" {
					return rest[a].First > rest[b].First
				}
				return rest[a].Count > rest[b].Count
			})
			rest = rest[next:]
		}
	}
	return nil
}
