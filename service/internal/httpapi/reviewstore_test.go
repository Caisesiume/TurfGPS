package httpapi

import (
	"context"
	"encoding/base64"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func beginStoreReview(t *testing.T, s *reviewStore, state reviewState) string {
	t.Helper()
	token, err := s.start(t.Context(), state)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) != 32 || len(token) != 43 {
		t.Fatal("invalid review token format")
	}
	return token
}

func TestReviewStoreSnapshots(t *testing.T) {
	s := newReviewStore(time.Minute)
	input := reviewState{routes: []*planner.ZoneReview{new(planner.ZoneReview)}, notice: "warning", placed: 1}
	token := beginStoreReview(t, s, input)
	input.routes[0] = nil

	check := func(state reviewState) {
		if state.routes[0] == nil || state.notice != "warning" || state.placed != 1 {
			t.Fatal("stored state changed")
		}
	}
	failed := errors.New("edit failed")
	data, err := s.update(t.Context(), token, 0, func(state reviewState) (reviewState, []byte, error) {
		check(state)
		state.routes[0] = nil
		return state, []byte("discard"), failed
	})
	if !errors.Is(err, failed) || data != nil {
		t.Fatalf("failed edit returned %q, %v", data, err)
	}

	var output reviewState
	data, err = s.update(t.Context(), token, 0, func(state reviewState) (reviewState, []byte, error) {
		check(state)
		state.notice = "changed"
		output = state
		return state, []byte("result"), nil
	})
	if err != nil || string(data) != "result" {
		t.Fatalf("commit returned %q, %v", data, err)
	}
	output.routes[0] = nil
	if _, err = s.update(t.Context(), token, 0, nil); !errors.Is(err, errReviewConflict) {
		t.Fatalf("replay: %v", err)
	}
	_, err = s.update(t.Context(), token, 1, func(state reviewState) (reviewState, []byte, error) {
		if state.routes[0] == nil || state.notice != "changed" {
			t.Fatal("invalid committed snapshot")
		}
		return state, nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestReviewStoreConcurrentRevision(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newReviewStore(time.Minute)
		token := beginStoreReview(t, s, reviewState{})
		entered, release := make(chan struct{}), make(chan struct{})
		done := make(chan error)
		go func() {
			data, err := s.update(t.Context(), token, 0, func(state reviewState) (reviewState, []byte, error) {
				close(entered)
				<-release
				return state, []byte("loser"), nil
			})
			if data != nil {
				t.Error("lost edit published")
			}
			done <- err
		}()
		<-entered
		_, err := s.update(t.Context(), token, 0, func(state reviewState) (reviewState, []byte, error) {
			return state, nil, nil
		})
		close(release)
		if loser := <-done; err != nil || !errors.Is(loser, errReviewConflict) {
			t.Fatalf("winner %v, loser %v", err, loser)
		}
	})
}

func TestReviewStoreCancellation(t *testing.T) {
	s := newReviewStore(time.Minute)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if token, err := s.start(ctx, reviewState{}); token != "" || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled start: %v", err)
	}
	token := beginStoreReview(t, s, reviewState{})
	if _, err := s.update(ctx, token, 0, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled update: %v", err)
	}
	ctx, cancel = context.WithCancel(t.Context())
	defer cancel()
	data, err := s.update(ctx, token, 0, func(state reviewState) (reviewState, []byte, error) {
		cancel()
		return state, []byte("discard"), nil
	})
	if data != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel during edit: %q, %v", data, err)
	}
	if _, err := s.update(t.Context(), token, 0, func(state reviewState) (reviewState, []byte, error) { return state, nil, nil }); err != nil {
		t.Fatal(err)
	}
}

func unchangedReview(state reviewState) (reviewState, []byte, error) {
	return state, nil, nil
}

func TestReviewStoreCapacity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newReviewStore(time.Minute)
		first := beginStoreReview(t, s, reviewState{})
		time.Sleep(time.Second)
		for i := 1; i < maxReviewSessions; i++ {
			beginStoreReview(t, s, reviewState{})
		}
		if token, err := s.start(t.Context(), reviewState{}); token != "" || !errors.Is(err, errReviewCapacity) {
			t.Fatalf("full store: %v", err)
		}
		if _, err := s.update(t.Context(), first, 0, unchangedReview); err != nil {
			t.Fatalf("active session lost: %v", err)
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if len(s.sessions) != 0 {
			t.Fatal("idle sessions retained")
		}
		beginStoreReview(t, s, reviewState{})
	})
}

func TestReviewStoreIdleDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newReviewStore(time.Minute)
		token := beginStoreReview(t, s, reviewState{})
		original := s.sessions[token]
		time.Sleep(40 * time.Second)
		if _, err := s.update(t.Context(), token, 0, unchangedReview); err != nil {
			t.Fatal(err)
		}
		time.Sleep(30 * time.Second)
		// Simulate the old callback already waiting for the lock at refresh.
		s.expire(token, original)
		failed := errors.New("invalid change")
		_, err := s.update(t.Context(), token, 1, func(state reviewState) (reviewState, []byte, error) {
			return state, nil, failed
		})
		if !errors.Is(err, failed) {
			t.Fatalf("refreshed review: %v", err)
		}
		time.Sleep(29 * time.Second)
		data, err := s.update(t.Context(), token, 1, func(state reviewState) (reviewState, []byte, error) {
			time.Sleep(time.Second)
			return state, []byte("discard"), nil
		})
		if data != nil || !errors.Is(err, errReviewExpired) {
			t.Fatalf("expired during edit: %q, %v", data, err)
		}
	})
}
