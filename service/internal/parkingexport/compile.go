// Package parkingexport compiles independently pinned build inputs into
// parking evidence. It does not decide which turns are legal or which
// entrances are public. Those decisions belong to the two upstream sources.
package parkingexport

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Version struct {
	Load                               int64
	Extract, Profile, Tiles, Partition string
}

type State struct {
	Way             int64
	Segment         int
	From, To        int64
	Lo, Hi, History int
}

type Bundle struct{ Turns, Review []byte }

// Compile produces both streams or neither. Validate the same bytes we
// parse, even when the file is replaced during an offline build.
func Compile(v Version, engine, review io.Reader, enginePin, reviewPin [32]byte) (Bundle, error) {
	if !v.valid() || engine == nil || review == nil {
		return Bundle{}, errors.New("missing inputs or invalid build identity")
	}
	states, turns, err := pinnedInventory(v, engine, enginePin)
	if err != nil {
		return Bundle{}, err
	}
	h := sha256.New()
	entries, err := ReadReview(io.TeeReader(review, h), v, states)
	if err != nil {
		return Bundle{}, fmt.Errorf("entrance decisions: %w", err)
	}
	if !bytes.Equal(h.Sum(nil), reviewPin[:]) {
		return Bundle{}, errors.New("review digest mismatch")
	}

	var t, r bytes.Buffer
	fmt.Fprintln(&t, v.prefix("turns-v1")+strconv.Itoa(len(turns)))
	for _, turn := range turns {
		fmt.Fprintln(&t, states[turn.From].row()+"\t"+states[turn.To].row())
	}
	fmt.Fprintln(&r, v.prefix("review-v1")+strconv.Itoa(len(entries)))
	for _, entry := range entries {
		fmt.Fprintln(&r, entry.Role+"\t"+states[entry.ID].row())
	}
	return Bundle{Turns: t.Bytes(), Review: r.Bytes()}, nil
}

func (v Version) valid() bool {
	if v.Load <= 0 || len(v.Extract) != 64 || strings.Trim(v.Extract, "0123456789abcdef") != "" {
		return false
	}
	for _, f := range []string{v.Profile, v.Tiles, v.Partition} {
		if f == "" || strings.TrimSpace(f) != f || !utf8.ValidString(f) || strings.IndexFunc(f, unicode.IsControl) >= 0 {
			return false
		}
	}
	return true
}

func (v Version) prefix(kind string) string {
	return fmt.Sprintf("%s\t%d\t%s\t%s\t%s\t%s\t", kind, v.Load, v.Extract, v.Profile, v.Tiles, v.Partition)
}

// scan never sizes a collection from an input count. Limit each record to
// the same line size as the downstream planner.
func scan(r io.Reader, v Version, kind string, row func([]string) error) error {
	if r == nil || !v.valid() {
		return errors.New("invalid input or version")
	}
	s := bufio.NewScanner(r)
	if !s.Scan() {
		return errors.New("missing or unreadable header")
	}
	raw, ok := strings.CutPrefix(s.Text(), v.prefix(kind))
	n, err := strconv.Atoi(raw)
	if !ok || err != nil || n < 1 || strconv.Itoa(n) != raw {
		return errors.New("wrong build, format or row count")
	}
	count := 0
	for s.Scan() {
		count++
		if count > n {
			return errors.New("unexpected extra row")
		}
		if err := row(strings.Split(s.Text(), "\t")); err != nil {
			return fmt.Errorf("row %d: %w", count, err)
		}
	}
	if err := s.Err(); err != nil {
		return err
	}
	if count != n {
		return errors.New("incomplete inventory")
	}
	return nil
}

func parseState(fields []string) (State, error) {
	var v [7]int64
	if len(fields) != len(v) {
		return State{}, errors.New("expected seven state fields")
	}
	for i, s := range fields {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n < 0 || strconv.FormatInt(n, 10) != s {
			return State{}, errors.New("invalid state integer")
		}
		v[i] = n
	}
	for _, i := range []int{1, 4, 5, 6} {
		if int64(int(v[i])) != v[i] {
			return State{}, errors.New("state index overflow")
		}
	}
	if v[0] == 0 || v[2] == 0 || v[3] == 0 || v[2] == v[3] || v[5]-v[4] != 1 || v[6] == 0 {
		return State{}, errors.New("invalid directed atom or history")
	}
	return State{v[0], int(v[1]), v[2], v[3], int(v[4]), int(v[5]), int(v[6])}, nil
}

func (s State) row() string {
	return fmt.Sprintf("%d\t%d\t%d\t%d\t%d\t%d\t%d", s.Way, s.Segment, s.From, s.To, s.Lo, s.Hi, s.History)
}

func pinnedInventory(v Version, engine io.Reader, enginePin [32]byte) (map[int]State, []Turn, error) {
	if engine == nil {
		return nil, nil, errors.New("missing engine inventory")
	}
	h := sha256.New()
	states, turns, err := ReadTurns(io.TeeReader(engine, h), v)
	if err != nil {
		return nil, nil, fmt.Errorf("engine inventory: %w", err)
	}
	if !bytes.Equal(h.Sum(nil), enginePin[:]) {
		return nil, nil, errors.New("engine digest mismatch")
	}
	return states, turns, nil
}

// Worksheet enumerates the pinned engine's full state space for human review.
// Only independently reviewed directions may enter review-input-v1.
func Worksheet(v Version, engine io.Reader, pin [32]byte) ([]byte, error) {
	states, _, err := pinnedInventory(v, engine, pin)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "%s%d\t%x\n", v.prefix("review-worksheet-v1"), len(states), pin)
	fmt.Fprintln(&b, "state_id\tway\tsegment\tfrom\tto\tlo\thi\thistory\tpublic_entry\tpublic_exit\treviewer\tsource")
	// ReadTurns verifies dense IDs, including states without successors.
	for id := 1; id <= len(states); id++ {
		fmt.Fprintf(&b, "%d\t%s\t\t\t\t\n", id, states[id].row())
	}
	return b.Bytes(), nil
}
