package planner

import (
	"errors"
	"testing"
)

func TestPinPublicationKeepsOriginalIndependent(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	first := AccessLoad{ID: 42, SHA256: testExtract}
	store := &changedPublication{current: first}
	engine := &routingData{id: first.SHA256}
	p := &Planner{markings: store, data: engine, routing: &alongMarkedWay{}}

	pinned, load, err := p.PinPublication(ctx)
	if err != nil || pinned == nil || pinned == p || load != first {
		t.Fatalf("pin returned %p (original %p), load %+v, err %v", pinned, p, load, err)
	}
	if pinned.routing != p.routing || pinned.data != engine || pinned.markings != store {
		t.Fatal("pinned planner did not retain the original providers")
	}
	if got, err := pinned.oneExtract(ctx); err != nil || got != first {
		t.Fatalf("unchanged publication: got %+v, err %v", got, err)
	}

	engine.id = "other"
	if _, err := pinned.oneExtract(ctx); !errors.Is(err, ErrExtractMismatch) {
		t.Errorf("engine changed alone: %v", err)
	}
	store.current.SHA256 = engine.id
	if _, err := pinned.oneExtract(ctx); !errors.Is(err, ErrExtractMismatch) {
		t.Errorf("engine and store agree on a different digest under the same ID: %v", err)
	}

	engine.id = first.SHA256
	store.current = AccessLoad{ID: first.ID + 1, SHA256: first.SHA256}
	if _, err := pinned.oneExtract(ctx); !errors.Is(err, ErrExtractMismatch) {
		t.Errorf("same extract republished: %v", err)
	}
	if got, err := p.oneExtract(ctx); err != nil || got != store.current {
		t.Errorf("original planner after republication: got %+v, err %v", got, err)
	}
}

func TestPinPublicationCurrentLoadErrors(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := &markingsOn{}
	p := Planner{markings: store, data: routingData{id: testExtract}}
	pinned, _, err := p.PinPublication(ctx)
	if err != nil || pinned == nil {
		t.Fatalf("initial pin: %v", err)
	}

	store.idErr = errors.New("current load unavailable")
	if _, err := pinned.oneExtract(ctx); !errors.Is(err, ErrAccessUnchecked) || !errors.Is(err, store.idErr) {
		t.Errorf("checking pinned publication: %v", err)
	}
	if got, _, err := p.PinPublication(ctx); got != nil || !errors.Is(err, ErrAccessUnchecked) || !errors.Is(err, store.idErr) {
		t.Errorf("pinning with unavailable store: planner %p, err %v", got, err)
	}
}
