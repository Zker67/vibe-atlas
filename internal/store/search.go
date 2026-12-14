package store

import (
	"strings"
	"unicode"
)

// NoteHit is an item whose note has every word looked for: the item's id
// and the stretch of the note around the first word found, on one line.
type NoteHit struct {
	ItemID  int64  `json:"itemId"`
	Snippet string `json:"snippet"`
}

// noteHitsMax is how many items SearchNotes returns at most.
const noteHitsMax = 30

// snippetAround is how many characters of the note a snippet keeps on each
// side of the word found, at most.
const snippetAround = 18

// AllItems returns the items of every project of every organization, for
// the search: doing, then to do, then done, as Items orders them. Their
// notes are left out; SearchNotes looks in them.
func (s *Store) AllItems() ([]Item, error) {
	return s.queryItems(`SELECT id, project_id, COALESCE(parent_id, 0), COALESCE(module_id, 0), type, status, title, '', deeplink,
		sort_order, created_at, COALESCE(started_at, 0), COALESCE(done_at, 0), COALESCE(done_with, 0),
		COALESCE(scheduled_at, 0), COALESCE(reminded_at, 0), COALESCE(repeat_rule, ''), updated_at, ` + itemAIChange + `
		FROM items` + itemOrder)
}

// SearchNotes returns the items, of every project, whose note has every
// word of query, the words split at spaces; ASCII letters match in either
// case. The items last changed come first, at most noteHitsMax of them.
// The items in the trash are not searched. A query of no words finds none.
func (s *Store) SearchNotes(query string) ([]NoteHit, error) {
	words := strings.Fields(query)
	hits := []NoteHit{}
	if len(words) == 0 {
		return hits, nil
	}
	where := make([]string, len(words))
	args := make([]any, len(words)+1)
	for i, w := range words {
		// SQLite's lower() folds only ASCII letters: fold the word the same way.
		words[i] = asciiLower(w)
		where[i] = "instr(lower(note), ?) > 0"
		args[i] = words[i]
	}
	args[len(words)] = noteHitsMax
	rows, err := s.conn().Query(`SELECT id, note FROM items WHERE note != '' AND `+strings.Join(where, " AND ")+
		` ORDER BY updated_at DESC, id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var h NoteHit
		var note string
		if err := rows.Scan(&h.ItemID, &note); err != nil {
			return nil, err
		}
		h.Snippet = snippet(note, words[0])
		hits = append(hits, h)
	}
	return hits, rows.Err()
}

func asciiLower(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, s)
}

// snippet is the stretch of note around the first word, folded as
// asciiLower folds it: up to snippetAround characters on each side, its
// runs of spaces and lines made one space, with … where it was cut.
func snippet(note, word string) string {
	text := []rune(strings.Join(strings.FieldsFunc(note, unicode.IsSpace), " "))
	folded := []rune(asciiLower(string(text)))
	w := []rune(word)
	at := 0
	for i := 0; i+len(w) <= len(folded); i++ {
		if string(folded[i:i+len(w)]) == word {
			at = i
			break
		}
	}
	from := max(at-snippetAround, 0)
	to := min(at+len(w)+snippetAround, len(text))
	out := string(text[from:to])
	if from > 0 {
		out = "…" + out
	}
	if to < len(text) {
		out += "…"
	}
	return out
}
