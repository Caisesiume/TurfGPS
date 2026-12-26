package config

import (
	"reflect"
	"slices"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

func rankingEnv() map[string]string {
	return map[string]string{
		"TURFGPS_RANKING_WEIGHTS":  "12, 11,10,9,8,7,6,5,4,3,2.5",
		"TURFGPS_RANKING_ORDINARY": " 1.25 ",
		"TURFGPS_RANKING_ORIGIN":   " synthetic curve ",
	}
}

func TestLoadRanking(t *testing.T) {
	if r, err := LoadRanking(env(nil)); r != nil || err != nil {
		t.Fatalf("absent: %v, %v", r, err)
	}
	reject := func(m map[string]string) {
		t.Helper()
		if r, err := LoadRanking(env(m)); err == nil || r != nil {
			t.Errorf("accepted %v", m)
		}
	}
	for key := range rankingEnv() {
		m := rankingEnv()
		delete(m, key)
		reject(m)
		reject(map[string]string{key: ""})
		m[key] = " "
		reject(m)
	}
	for _, raw := range []string{"0", "-1", "NaN", "Inf", "2.5", "3", "oops"} {
		m := rankingEnv()
		m[EnvRankingOrdinary] = raw
		reject(m)
	}
	for _, raw := range []string{
		"12,11,10,9,8,7,6,5,4,3",
		"12,11,10,9,8,7,6,5,4,3,2,1.5",
		"12,11,10,9,8,,6,5,4,3,2",
		"12,11,10,9,8,8,6,5,4,3,2",
		"12,11,10,9,8,9,6,5,4,3,2",
		"Inf,11,10,9,8,7,6,5,4,3,2",
		"12,11,10,9,8,7,6,5,4,3,NaN",
	} {
		m := rankingEnv()
		m[EnvRankingWeights] = raw
		reject(m)
	}
}

func TestRankingForIsolation(t *testing.T) {
	r, err := LoadRanking(env(rankingEnv()))
	if err != nil || r == nil {
		t.Fatalf("load: %v, %v", r, err)
	}
	order := []int16{8, 9, 23, 22, 21, 16, 15, 14, 13, 6, 3}
	want := func() planner.AttributeRanking {
		t.Helper()
		v, err := planner.NewAttributeRanking(order, []float64{12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2.5}, 1.25, "synthetic curve")
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	firstWant := want()
	first, err := r.For(order)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]int16{
		nil, order[1:], append(slices.Clone(order), 3),
		append([]int16{9}, order[1:]...), append([]int16{0}, order[1:]...),
	} {
		if got, err := r.For(bad); err == nil || got.Valid() {
			t.Errorf("accepted %v", bad)
		}
	}
	order[0], order[1] = order[1], order[0]
	secondWant := want()
	second, err := r.For(order)
	if err != nil {
		t.Fatal(err)
	}
	valid := slices.Clone(order)
	clear(order)
	if !reflect.DeepEqual(first, firstWant) || !reflect.DeepEqual(second, secondWant) {
		t.Fatal("request rankings did not retain their own order and server values")
	}
	if got, err := (*Ranking)(nil).For(valid); err == nil || got.Valid() {
		t.Fatal("accepted missing configuration")
	}
}
