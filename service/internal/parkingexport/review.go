package parkingexport

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Entry identifies one explicit role for a partition state.
type Entry struct {
	Role string
	ID   int
}

// ReadReview resolves independently supplied decisions without inferring the
// opposite role or extending a decision to other turn histories.
func ReadReview(r io.Reader, version Version, states map[int]State) ([]Entry, error) {
	ids := make(map[State]int, len(states))
	for id, state := range states {
		if _, ok := ids[state]; ok {
			return nil, errors.New("ambiguous partition state")
		}
		ids[state] = id
	}

	var entries []Entry
	seen := make(map[Entry]bool)
	var hasEntry, hasExit bool
	err := scan(r, version, "review-input-v1", func(fields []string) error {
		if len(fields) != 10 {
			return fmt.Errorf("review: got %d fields, want 10", len(fields))
		}
		switch fields[0] {
		case "entry":
			hasEntry = true
		case "exit":
			hasExit = true
		default:
			return errors.New("review: expected entry or exit")
		}
		for _, field := range fields[8:] {
			if field == "" || strings.TrimSpace(field) != field || !utf8.ValidString(field) || strings.IndexFunc(field, unicode.IsControl) >= 0 {
				return errors.New("review: invalid reviewer or source reference")
			}
		}
		state, err := parseState(fields[1:8])
		if err != nil {
			return fmt.Errorf("review: %w", err)
		}
		id, ok := ids[state]
		if !ok {
			return errors.New("review: state absent from partition")
		}
		e := Entry{Role: fields[0], ID: id}
		if seen[e] {
			return fmt.Errorf("review: duplicate %s for state %d", e.Role, id)
		}
		seen[e] = true
		entries = append(entries, e)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !hasEntry || !hasExit {
		return nil, errors.New("review: both entry and exit required")
	}
	slices.SortFunc(entries, func(a, b Entry) int {
		return cmp.Or(cmp.Compare(a.Role, b.Role), cmp.Compare(a.ID, b.ID))
	})
	return entries, nil
}
