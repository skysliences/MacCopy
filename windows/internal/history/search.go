package history

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Like the macOS index, pad both sides of each non-ASCII character. This makes
// even a single Chinese character a searchable trigram. The original text is
// always checked after candidate selection, including for literal punctuation.
func indexText(text string) string {
	var out strings.Builder
	out.Grow(len(text))
	previous := false
	for _, r := range strings.ToLower(text) {
		nonASCII := r >= utf8.RuneSelf
		if previous || nonASCII {
			out.WriteByte(31)
		}
		if r == 0 {
			r = ' '
		}
		out.WriteRune(r)
		previous = nonASCII
	}
	if previous {
		out.WriteByte(31)
	}
	return out.String()
}

// excerpt takes a UTF-8 byte offset into the original, unmodified body.
func excerpt(text string, match int) string {
	start, end := match, match
	for n := 0; start > 0 && n < 60; n++ {
		_, size := utf8.DecodeLastRuneInString(text[:start])
		start -= size
	}
	for n := 0; end < len(text) && n < 180; n++ {
		_, size := utf8.DecodeRuneInString(text[end:])
		end += size
	}
	s := text[start:end]
	if start > 0 {
		s = "…" + s
	}
	if end < len(text) {
		s += "…"
	}
	return strings.ReplaceAll(s, "\uFFFC", " ")
}

func (p *Page) search(ctx context.Context, tx *sql.Tx, q Query) error {
	if q.Limit <= 0 {
		q.Limit = 200
	}
	passes := []string{q.Mode}
	if q.Mode == "mixed" {
		passes = []string{"exact", "regexp", "fuzzy"}
	}
	for _, mode := range passes {
		match, pattern := matcher(q.Text, mode)
		if match == nil { // invalid regular expression
			continue
		}
		if err := p.scan(ctx, tx, match, pattern, q); err != nil {
			return err
		}
		if len(p.Items) != 0 {
			break
		}
	}
	return nil
}

type matchFunc func(string) int

func (p *Page) scan(ctx context.Context, tx *sql.Tx, match matchFunc, pattern string, q Query) error {
	// Sort metadata only, then stream one body at a time (never PNG/HTML/RTF).
	// LIMIT -1 keeps SQLite from flattening the ordered subquery into the join.
	selection := "SELECT * FROM items"
	var args []any
	if pattern != "" {
		selection += " WHERE id IN (SELECT rowid FROM terms WHERE terms MATCH ?)"
		args = append(args, pattern)
	}
	rows, err := tx.QueryContext(ctx, "SELECT "+q.columns()+",body,ocr FROM ("+selection+
		" ORDER BY (pin<>'') DESC,pin_order,last_ms DESC,id DESC LIMIT -1) CROSS JOIN documents USING(id)", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	normal := 0
	for rows.Next() {
		var item Item
		var body, ocr string
		if err := rows.Scan(append(item.fields(), &body, &ocr)...); err != nil {
			return err
		}
		if item.Title == "" || match(item.Title) < 0 {
			if hit := match(body); body != "" && hit >= 0 {
				item.Snippet = excerpt(body, hit)
			} else if hit := match(ocr); ocr != "" && hit >= 0 {
				item.Snippet = excerpt(ocr, hit)
			} else {
				continue
			}
		}
		if item.Pin == "" {
			normal++
			if normal > q.Limit {
				p.More = true
				break
			}
		}
		p.Items = append(p.Items, item)
	}
	return rows.Err()
}

// matcher returns a verifier and an optional literal FTS phrase for filtering.
func matcher(query, mode string) (matchFunc, string) {
	if mode == "regexp" {
		re, err := regexp.Compile(query)
		if err != nil {
			return nil, ""
		}
		return func(text string) int {
			if hit := re.FindStringIndex(text); hit != nil {
				return hit[0]
			}
			return -1
		}, ""
	}
	lower := strings.ToLower(query)
	if n := utf8.RuneCountInString(lower); mode == "fuzzy" && n > 1 && n <= 32 {
		return fuzzyMatcher(lower, n), ""
	}

	pattern := indexText(query)
	if utf8.RuneCountInString(pattern) < 3 {
		pattern = ""
	} else {
		pattern = `"` + strings.ReplaceAll(prefix(pattern, 128), `"`, `""`) + `"`
	}
	return func(text string) int {
		folded := strings.ToLower(text)
		i := strings.Index(folded, lower)
		if i <= 0 || text == folded {
			return i
		}
		// Lowercasing can change the UTF-8 byte width of a character.
		return len(prefix(text, utf8.RuneCountInString(folded[:i])))
	}, pattern
}

func prefix(text string, n int) string {
	for i := range text {
		if n == 0 {
			return text[:i]
		}
		n--
	}
	return text
}

// Myers' bit-vector substring edit distance. One machine word covers the
// original application's 32-character fuzzy search limit. Favor near-start
// matches in short text, but search the whole body of long clips.
func fuzzyMatcher(query string, length int) matchFunc {
	masks := make(map[rune]uint64)
	bit := uint64(1)
	for _, r := range query {
		masks[r] |= bit
		bit <<= 1
	}
	top := bit >> 1
	return func(text string) int {
		positive, negative := ^uint64(0), uint64(0)
		errors, position, best := length, 0, -1
		threshold := 0.7
		for _, r := range strings.ToLower(text) {
			equal := masks[r]
			x := equal | negative
			horizontal := (((equal & positive) + positive) ^ positive) | equal
			add := negative | ^(horizontal | positive)
			sub := positive & horizontal
			if add&top != 0 {
				errors++
			} else if sub&top != 0 {
				errors--
			}
			positive = (sub << 1) | ^(x | (add << 1))
			negative = (add << 1) & x
			position++
			start := max(0, position-length)
			if errors == 0 {
				return len(prefix(text, start))
			}
			score := float64(errors) / float64(length)
			if len(text) <= 5000 {
				score += float64(start) / 100
			}
			if score <= threshold && (best < 0 || score < threshold) {
				threshold, best = score, start
			}
		}
		if best < 0 {
			return -1
		}
		return len(prefix(text, best))
	}
}
