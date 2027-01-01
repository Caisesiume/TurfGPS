//go:build valhalla

package accessstore_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Caisesiume/TurfGPS/service/internal/accessload"
	"github.com/Caisesiume/TurfGPS/service/internal/accessstore"
	"github.com/Caisesiume/TurfGPS/service/internal/corridor"
	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// #276 AC13. As in TestSiteAccessOnCarParkShortcut only the loader sees
// the variants. Keep the CI road network and change only parking metadata.
// Supply the polygon identity explicitly: route discovery finds nodes only.
func TestPolygonParkingSiteOffers(t *testing.T) {
	fx := setUp(t)
	ac := ac1Area
	fx.areaPremise(t, ac, true)
	_, id := ac.feature()
	nodes := fx.opl.ways[id].nodes
	at := planner.Point{Latitude: 56.8, Longitude: 11.70375}
	if !fx.ring(t, nodes).holds(at.Longitude, at.Latitude) {
		t.Fatal("stop outside parking")
	}
	for _, key := range []int64{id, id + 1, id + 2} {
		if _, exists := fx.opl.relations[key]; exists {
			t.Fatalf("relation %d already used", key)
		}
	}
	t.Cleanup(func() { fx.load(t) })
	for _, kind := range []string{"w", "r"} {
		pos := offerPoint(at, ac.inside())
		pos.Feature.OSMType, pos.Feature.OSMID = kind, id
		var previous *planner.DetourBase
		var priorLoad planner.AccessLoad
		for _, tc := range []struct {
			name, own, first, second string
			members                  int
		}{
			{"fresh no keys", "", "customers", "yes", 1},
			{"clear", "yes", "yes", "yes", 0},
			{"overlapping sites", "yes", "customers", "private", 2},
			{"one remains", "yes", "", "private", 1},
			{"removed", "yes", "yes", "", 0},
		} {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				ctx := t.Context()
				parking := "amenity=parking"
				if tc.own != "" {
					parking += ",access=" + tc.own
				}
				tags := "T" + parking + " "
				rel := ""
				if kind == "r" {
					rel = fmt.Sprintf("r%d Ttype=multipolygon,%s Mw%d@outer\n", id, parking, id)
					tags = ""
				}
				for i, access := range []string{tc.first, tc.second} {
					if access == "" {
						continue
					}
					rel += fmt.Sprintf("r%d Ttype=site,site=parking,access=%s M%s%d@\n", id+1+int64(i), access, kind, id)
				}
				path := sitePBF(t, id, 0, nodes, false, tags, strings.TrimSuffix(rel, "\n"))
				rec, err := accessload.LoadFile(ctx, fx.pool, path, &sameFile, nil)
				if err != nil {
					t.Fatal(err)
				}
				variant := *fx
				variant.tiles = rec.SHA256
				load, err := fx.store.CurrentLoad(ctx)
				if err != nil || load.ID != rec.ID || load.SHA256 != rec.SHA256 {
					t.Fatal(load, err)
				}
				var count int
				err = fx.pool.QueryRow(ctx, `SELECT count(*) FROM public.access_site_member
 WHERE osm_type=$1 AND osm_id=$2 AND parking AND NOT has_perimeter
 AND member_keys[4] IS NOT DISTINCT FROM NULLIF($3::text,'')`, kind, id, tc.own).Scan(&count)
				if err != nil || count != tc.members {
					t.Fatalf("matching parking memberships %d want %d (%v)", count, tc.members, err)
				}
				named, err := fx.store.ParkingSite(ctx, load, kind, id)
				if err != nil || named != (tc.members > 0) {
					t.Fatalf("membership %t (%v)", named, err)
				}
				if priorLoad.ID != 0 {
					if _, err := fx.store.ParkingSite(ctx, priorLoad, kind, id); !errors.Is(err, accessstore.ErrNoCurrentLoad) {
						t.Fatalf("stale site evidence: %v", err)
					}
				}
				priorLoad = load
				if previous != nil {
					got, err := previous.SelectStopOffer(ctx, 0, pos)
					if got != planner.OfferWithheld || !errors.Is(err, planner.ErrExtractMismatch) {
						t.Fatalf("stale offer %v (%v)", got, err)
					}
				}
				p, limit := variant.offerPlanner(t, fx.store)
				want := planner.OfferEligible
				if named {
					want = planner.OfferWithheld
				}
				checkStopOffer(t, p, ac.from(), pos, want)
				req := planner.Request{Origin: ac.from(), Destination: at, AdditionalTimeLimit: limit}
				if tc.own != "" {
					if hits := variant.offerArrival(t, ac.from(), pos); len(hits) != 0 {
						t.Fatalf("permissive arrival blocked: %v", hits)
					}
					bases, err := p.DetourBases(ctx, req, nil)
					if err != nil || len(bases) == 0 {
						t.Fatalf("bases %d (%v)", len(bases), err)
					}
					previous = &bases[0]
					got, err := previous.SelectStopOffer(ctx, 0, pos)
					checkOfferDecision(t, pos, got, err, want)
				}
				if !named {
					return
				}
				expectPolygonExcluded(t, p, req, pos)
				j := variant.planned(t, planner.Request{Origin: ac.from(), PlacedStops: []planner.PlacedStop{{At: at, AccessConfirmedAt: &at}}, Destination: planner.Point{Latitude: 56.8, Longitude: 11.7015}})
				if len(j.Legs) != 2 || !j.LocationEnd(1).UserStop || j.Locations[1] != at {
					t.Fatal("lost confirmed driver placement")
				}
			})
		}
	}
}

func expectPolygonExcluded(t *testing.T, p *planner.Planner, req planner.Request, pos planner.StoppingPosition) {
	t.Helper()
	checks := planner.AccessChecks{
		Identify: func(context.Context, corridor.Zone) (planner.StopFeature, *planner.Point, error) {
			return pos.Feature, &pos.At, nil
		},
		Excluded: func(context.Context, corridor.Zone, planner.StoppingPosition) (bool, error) { return false, nil },
		WalkingPosition: func(context.Context, corridor.Zone, planner.StoppingPosition) (planner.StopFeature, *planner.Point, error) {
			return planner.StopFeature{}, nil, errors.New("unexpected fallback")
		},
		BasePrice: func(context.Context, corridor.Zone, planner.StoppingPosition, planner.StoppingRoad, planner.AccessClass) (planner.Stop, error) {
			return planner.Stop{}, errors.New("named parking reached pricing")
		},
	}
	evaluated := false
	evaluate := func(ctx context.Context, b planner.DetourBase) ([]planner.DetourCandidate, error) {
		cs, err := b.ClassifyAccess(ctx, checks)
		if err != nil || len(cs) != 1 || cs[0].Candidate().Class() != planner.AccessExcluded {
			t.Fatalf("expected one excluded polygon, got %v (%v)", cs, err)
		}
		for _, use := range []planner.ReviewUse{planner.ReviewReplacement, planner.ReviewReserve} {
			if got, err := b.CheckReviewAccess(ctx, cs[0], use); err != nil || got != planner.OfferWithheld {
				t.Fatalf("review %v: %v (%v)", use, got, err)
			}
		}
		evaluated = true
		return cs, nil
	}
	shown := false
	view := planner.RecommendationView{Show: func(_ context.Context, alternatives []planner.PresentedAlternative, _ string) error {
		for _, a := range alternatives {
			if len(a.Stops) != 0 {
				return errors.New("named parking displayed")
			}
			shown = true
		}
		return nil
	}}
	if err := p.PresentRecommendations(t.Context(), req, nil, evaluate, func(int32) (float64, error) { return 0, errors.New("named parking scored") }, view); err != nil {
		t.Fatal(err)
	}
	if !shown || !evaluated {
		t.Fatal("missing polygon evaluation or drive-only presentation")
	}
}
