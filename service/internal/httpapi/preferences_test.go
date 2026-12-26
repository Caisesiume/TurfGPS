package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

const fullOrder = `"attribute_order":[8,9,23,22,21,16,15,14,13,6,3]`

func TestRecommendationPreferences(t *testing.T) {
	var requests []planner.Request
	provider := WithRecommendations(func(_ context.Context, req planner.Request) (RecommendationSession, error) {
		requests = append(requests, req)
		return RecommendationSession{}, nil
	})
	var none planner.WalkingLimit
	distance, _ := planner.NewWalkingLimit(0)
	gain, _ := none.WithMaximumGain(0)
	gradient, _ := none.WithMaximumGradient(0)
	all, _ := planner.NewWalkingLimit(120.5)
	all, _ = all.WithMaximumGain(4)
	all, _ = all.WithMaximumGradient(0.08)
	cases := []struct {
		fields string
		order  []int16
		walk   planner.WalkingLimit
	}{
		{fullOrder + `,"max_walk_metres":120.5,"max_gain_metres":4,"max_gradient":0.08`, []int16{8, 9, 23, 22, 21, 16, 15, 14, 13, 6, 3}, all},
		{`"attribute_order":[9,8,23,22,21,16,15,14,13,6,3]`, []int16{9, 8, 23, 22, 21, 16, 15, 14, 13, 6, 3}, none},
		{`"max_walk_metres":0`, nil, distance},
		{`"max_gain_metres":0`, nil, gain},
		{`"max_gradient":0`, nil, gradient},
		{"", nil, none},
	}
	for _, tc := range cases {
		body := directJourney
		if tc.fields != "" {
			body = journeyStart + journeyLocations + "," + tc.fields + "}"
			if w := postJourney(t, body, withFakePlanner(t, straightRouting{})); w.Code != 400 {
				t.Errorf("/journeys accepted %s: %d", tc.fields, w.Code)
			}
		}
		w := postRecommendations(t, body, "application/json", provider, WithPlanTimeout(time.Second))
		if w.Code != http.StatusServiceUnavailable {
			t.Errorf("%s: expected empty provider session, got %d", tc.fields, w.Code)
		}
	}
	if len(requests) != len(cases) {
		t.Fatalf("provider saw %d requests, want %d", len(requests), len(cases))
	}
	// Check retained requests after later searches changed and omitted preferences.
	for i, tc := range cases {
		if !reflect.DeepEqual(requests[i].AttributeOrder, tc.order) || !reflect.DeepEqual(requests[i].MaximumWalk, tc.walk) {
			t.Errorf("wrong preferences for %q: %+v", tc.fields, requests[i])
		}
	}
}

func TestRecommendationRejectsInvalidPreferences(t *testing.T) {
	provider := WithRecommendations(func(context.Context, planner.Request) (RecommendationSession, error) {
		t.Error("opened provider for invalid request")
		return RecommendationSession{}, nil
	})
	reject := func(fields string) {
		t.Helper()
		w := postRecommendations(t, journeyStart+journeyLocations+","+fields+"}", "application/json", provider, WithPlanTimeout(time.Second))
		if w.Code != 400 {
			t.Errorf("%s: status %d", fields, w.Code)
		}
	}
	for _, value := range []string{"null", "[]", "{}", "[3,6]", "[3,6,8,9,13,14,15,16,21,22,23,3]"} {
		reject(`"attribute_order":` + value)
	}
	for _, id := range []string{"null", "4", "6", "3.5", "3.0", "65539", `"3"`} {
		reject(`"attribute_order":[` + id + `,6,8,9,13,14,15,16,21,22,23]`)
	}
	for _, field := range []string{fullOrder, `"attribute_\u006frder":null`, `"Attribute_order":[]`, `"weights":[]`, `"rank":1`, `"region_bonus":1`} {
		reject(fullOrder + "," + field)
	}
	for _, key := range []string{"max_walk_metres", "max_gain_metres", "max_gradient"} {
		for _, value := range []string{"null", "-1", "-1e-999", "1e999", "NaN", "Infinity", `"1"`, "false", "[]"} {
			reject(fmt.Sprintf("%q:%s", key, value))
		}
		reject(fmt.Sprintf("%q:0,%q:1", key, key))
	}
}

func TestRecommendationRequiresOrderWhenProviderRequestsIt(t *testing.T) {
	provider := WithRecommendations(func(context.Context, planner.Request) (RecommendationSession, error) {
		return RecommendationSession{}, fmt.Errorf("private detail: %w", ErrOrderRequired)
	})
	w := postRecommendations(t, directJourney, "application/json", provider, WithPlanTimeout(time.Second))
	if w.Code != 400 || w.Body.String() != ErrOrderRequired.Error()+"\n" {
		t.Fatalf("%d: %s", w.Code, w.Body)
	}
}
