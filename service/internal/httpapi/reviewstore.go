package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

var (
	errReviewCapacity = errors.New("review store full")
	errReviewExpired  = errors.New("review expired")
	errReviewConflict = errors.New("review revision conflict")
)

// Bound retained plans and their expiry timers together.
const maxReviewSessions = 32

type reviewState struct {
	facts        bool  // Keep the negotiated zone shape through edits and Undo.
	privateGroup bool  // Keep distance negotiation through removals and Undo.
	disclosed    int32 // Only the proposal actually sent at this revision.
	routes       []*planner.ZoneReview
	notice       string
	placed       int
}

func (state reviewState) clone() reviewState {
	// ZoneReview is immutable. Only the slice belongs to the caller.
	state.routes = slices.Clone(state.routes)
	return state
}

type reviewSession struct {
	state    reviewState
	revision int
	expires  time.Time
	timer    *time.Timer
}

type reviewStore struct {
	mu                 sync.Mutex
	sessions           map[string]*reviewSession
	ttl                time.Duration
	proposals, accepts uint64
}

func newReviewStore(ttl time.Duration) *reviewStore {
	return &reviewStore{sessions: make(map[string]*reviewSession), ttl: ttl}
}

func (s *reviewStore) start(ctx context.Context, state reviewState) (string, error) {
	var raw [32]byte
	rand.Read(raw[:])
	token := base64.RawURLEncoding.EncodeToString(raw[:])

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if s.ttl <= 0 {
		return "", errReviewExpired
	}
	if len(s.sessions) >= maxReviewSessions {
		now := time.Now()
		for key, session := range s.sessions {
			if !now.Before(session.expires) {
				session.timer.Stop()
				delete(s.sessions, key)
			}
		}
		if len(s.sessions) >= maxReviewSessions {
			return "", errReviewCapacity
		}
	}
	s.store(token, 0, state)
	return token, nil
}

// Caller holds mu. Each committed revision owns a fresh idle deadline.
func (s *reviewStore) store(token string, revision int, state reviewState) {
	session := &reviewSession{state: state.clone(), revision: revision, expires: time.Now().Add(s.ttl)}
	s.sessions[token] = session
	session.timer = time.AfterFunc(s.ttl, func() { s.expire(token, session) })
}

func (s *reviewStore) expire(token string, session *reviewSession) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Stop cannot recall an old callback already waiting for mu.
	if s.sessions[token] == session {
		delete(s.sessions, token)
	}
}

// Caller holds mu. Check the deadline even if the timer hasn't run yet.
func (s *reviewStore) current(ctx context.Context, token string, revision int) (*reviewSession, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	session := s.sessions[token]
	if session == nil || !time.Now().Before(session.expires) {
		return nil, errReviewExpired
	}
	if session.revision != revision {
		return nil, errReviewConflict
	}
	return session, nil
}

func (s *reviewStore) snapshot(ctx context.Context, token string, revision int) (*reviewSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Published sessions are immutable. Edits replace the entire session.
	return s.current(ctx, token, revision)
}

// Caller holds mu after planner checks outside the lock.
func (s *reviewStore) stillCurrent(ctx context.Context, token string, session *reviewSession) error {
	current, err := s.current(ctx, token, session.revision)
	if err != nil {
		return err
	}
	if current != session {
		return errReviewExpired
	}
	return nil
}

func (s *reviewStore) verify(ctx context.Context, q reviewRequest) error {
	session, err := s.snapshot(ctx, q.token, q.revision)
	if err != nil {
		return err
	}
	routes := session.state.routes
	if q.facts != session.state.facts || len(routes) != 1 || routes[0] == nil || !routes[0].IsPrivate() || !q.allowsPrivate(session.state, routes[0]) {
		return planner.ErrReviewChange
	}
	if err := routes[0].VerifyPrivateSelection(ctx); err != nil {
		return err
	}

	// Verification is not an edit and never renews the idle deadline.
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stillCurrent(ctx, q.token, session)
}

func (s *reviewStore) update(ctx context.Context, token string, revision int, edit func(reviewState) (reviewState, []byte, error)) ([]byte, error) {
	session, err := s.snapshot(ctx, token, revision)
	if err != nil {
		return nil, err
	}

	// Planner checks may block. Only publish if the same revision is still current.
	next, data, err := edit(session.state.clone())
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.stillCurrent(ctx, token, session); err != nil {
		return nil, err
	}
	session.timer.Stop()
	s.store(token, revision+1, next)
	s.recordReserve(session.state, next)
	return data, nil
}

// Caller holds mu after committing the winning edit. A rejection records
// a removed zone, Undo clears history, and only acceptance is undoable
// without a removal after a disclosed proposal.
func (s *reviewStore) recordReserve(before, after reviewState) {
	switch {
	case after.disclosed != 0:
		s.proposals++
	case before.disclosed != 0 && len(after.routes) == 1:
		removed, _, canUndo := after.routes[0].Change()
		if removed != 0 || !canUndo {
			return
		}
		s.accepts++
	default:
		return
	}
	slog.Info("reserve totals", "proposals", s.proposals, "accepts", s.accepts)
}
