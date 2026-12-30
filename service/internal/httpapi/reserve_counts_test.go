package httpapi

import (
	"errors"
	"testing"
	"time"
)

func TestReserveConcurrentCommit(t *testing.T) {
	ctx := t.Context()
	store := newReviewStore(time.Minute)
	token, err := store.start(ctx, reviewState{})
	if err != nil {
		t.Fatal(err)
	}
	started, release := make(chan struct{}), make(chan struct{})
	result := make(chan error, 1)
	go func() {
		_, err := store.update(ctx, token, 0, func(state reviewState) (reviewState, []byte, error) {
			close(started)
			<-release
			state.disclosed = 7
			return state, nil, nil
		})
		result <- err
	}()
	<-started
	_, err = store.update(ctx, token, 0, func(state reviewState) (reviewState, []byte, error) {
		state.disclosed = 8
		return state, nil, nil
	})
	close(release)
	if loser := <-result; err != nil || !errors.Is(loser, errReviewConflict) {
		t.Fatalf("commit %v, competing edit %v", err, loser)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	store.sessions[token].timer.Stop()
	if store.proposals != 1 || store.accepts != 0 {
		t.Fatalf("proposals %d accepts %d", store.proposals, store.accepts)
	}
}
