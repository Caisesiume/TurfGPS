package accessstore

import (
	"context"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"

	"github.com/Caisesiume/TurfGPS/service/internal/planner"
)

// ParkingFootprint keeps each containing OSM feature independent, even when
// outlines overlap or a way and relation share a numeric ID.
type ParkingFootprint struct {
	OSMType string
	OSMID   int64
	Parts   []ParkingPart
}

// ParkingPart bounds a positive-length interior in source fractions, in
// traversal order. Span indexes the input from zero. The endpoints alone
// prove no containment or connection.
type ParkingPart struct {
	Span     int
	From, To float64
}

func validParkingSpan(s planner.SourceSpan) bool {
	return s.WayID > 0 && s.Segment >= 0 && s.Segment < math.MaxInt32 &&
		s.A > 0 && s.B > 0 && s.A != s.B && s.From != s.To &&
		0 <= s.From && s.From <= 1 && 0 <= s.To && s.To <= 1
}

// Clip in fraction space to preserve the caller's exact cuts. A boundary
// overlap elsewhere on the same segment doesn't affect this traversal.
func clipParkingPart(i int, s planner.SourceSpan, lo, hi float64, boundary bool) (ParkingPart, bool, error) {
	if !(0 <= lo && lo < hi && hi <= 1) {
		return ParkingPart{}, false, ErrUnchecked
	}
	lo = max(lo, min(s.From, s.To))
	hi = min(hi, max(s.From, s.To))
	if lo >= hi {
		return ParkingPart{}, false, nil
	}
	if boundary {
		return ParkingPart{}, false, ErrUnchecked
	}
	if s.From > s.To {
		lo, hi = hi, lo
	}
	return ParkingPart{Span: i, From: lo, To: hi}, true, nil
}

// ParkingFootprints returns geometry evidence only. It cannot establish
// parking eligibility, legal turns or reachability. With no spans it checks
// just the stop, without requiring the sparse road graph.
func (s *Store) ParkingFootprints(ctx context.Context, load planner.AccessLoad, at planner.Point, spans []planner.SourceSpan) ([]ParkingFootprint, error) {
	if load.ID <= 0 || load.SHA256 == "" || !(at.Longitude >= -180 && at.Longitude <= 180 && at.Latitude >= -90 && at.Latitude <= 90) {
		return nil, ErrUnchecked
	}
	ways, segs := make([]int64, len(spans)), make([]int32, len(spans))
	a, b := make([]int64, len(spans)), make([]int64, len(spans))
	reverse := make([]bool, len(spans))
	for i, p := range spans {
		if !validParkingSpan(p) {
			return nil, ErrUnchecked
		}
		ways[i], segs[i], a[i], b[i], reverse[i] = p.WayID, int32(p.Segment+1), p.A, p.B, p.From > p.To
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Pin before taking a snapshot. TRUNCATE can empty an older snapshot.
	if _, err = tx.Exec(ctx, `LOCK TABLE public.access_site_member, public.area_run_part, public.area_run_unknown,
 public.area_run_publication, public.parking_area, public.parking_publication IN ACCESS SHARE MODE`); err != nil {
		return nil, fmt.Errorf("pinning parking evidence: %w", err)
	}
	rows, err := tx.Query(ctx, footprintQuery, load.ID, load.SHA256, at.Longitude, at.Latitude, ways, segs, a, b, reverse)
	if err != nil {
		return nil, fmt.Errorf("reading parking evidence: %w", err)
	}
	defer rows.Close()
	var out []ParkingFootprint
	checked := false
	for rows.Next() {
		var typ *string
		var id *int64
		var idx *int
		var lo, hi *float64
		var boundary *bool
		if err := rows.Scan(&typ, &id, &idx, &lo, &hi, &boundary); err != nil {
			return nil, err
		}
		checked = true
		if typ == nil { // Valid publication, no containing feature.
			continue
		}
		if id == nil {
			return nil, ErrUnchecked
		}
		if len(out) == 0 || out[len(out)-1].OSMType != *typ || out[len(out)-1].OSMID != *id {
			out = append(out, ParkingFootprint{OSMType: *typ, OSMID: *id})
		}
		if idx == nil { // Containing feature, no line intersection.
			continue
		}
		if *idx < 0 || *idx >= len(spans) || lo == nil || hi == nil || boundary == nil {
			return nil, ErrUnchecked
		}
		part, ok, err := clipParkingPart(*idx, spans[*idx], *lo, *hi, *boundary)
		if err != nil {
			return nil, err
		}
		if ok {
			f := &out[len(out)-1]
			f.Parts = append(f.Parts, part)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !checked {
		return nil, ErrUnchecked
	}
	return out, nil
}

// As with areaPublication, counts are verified at publication and any
// change to the outlines revokes the seal transactionally. Zero is valid.
// Part one retains both original endpoints even on a split segment.
// Its primary key gives at most one match per input occurrence. Require
// every occurrence even if the stop lies outside all published polygons.
// Dump individual line components, ignoring isolated point contacts.
// Probe rings separately so mixed interior/boundary runs fail closed.
// As for parking outlines, exclude wrapped or antipodal longitude
// intervals. A planar chord could cross an unrelated lot across the globe.
const footprintQuery = `
 WITH source AS MATERIALIZED (
   SELECT i.ord-1 AS idx, i.rev,
          ST_SetSRID(ST_MakeLine(ST_MakePoint(p.ax,p.ay),ST_MakePoint(p.bx,p.by)),4326) AS line
   FROM unnest($5::bigint[], $6::integer[], $7::bigint[], $8::bigint[], $9::boolean[])
        WITH ORDINALITY AS i(way_id,seg,a,b,rev,ord)
   JOIN public.area_run_part p USING (way_id,seg,a,b)
   WHERE p.load_id=$1 AND p.part=1 AND p.highway AND (p.ax,p.ay)<>(p.bx,p.by)
     AND abs(p.ax-p.bx)<180 AND abs(p.ay)<90 AND abs(p.by)<90
     AND NOT EXISTS (SELECT FROM public.area_run_unknown u
                     WHERE u.load_id=p.load_id AND u.node_id IN (p.a,p.b))
 ), verified AS (
   SELECT l.id FROM public.osm_extract_load l
   JOIN public.parking_publication pub ON pub.load_id=l.id
   WHERE l.current AND l.id=$1 AND l.extract_sha256=$2
     AND l.classification_revision='RD-088'
     AND l.site_member_rows=(SELECT count(*) FROM public.access_site_member)
     AND pub.area_rows >= 0
     AND (cardinality($5::bigint[])=0 OR l.id IN (` + areaPublication + `))
     AND (SELECT count(*) FROM source)=cardinality($5::bigint[])
 )
 SELECT f.osm_type::text,f.osm_id,c.idx,c.lo,c.hi,c.boundary
 FROM verified v
 LEFT JOIN public.parking_area f ON f.load_id=v.id AND
   ST_Contains(f.geom,ST_SetSRID(ST_MakePoint($3,$4),4326))
 LEFT JOIN LATERAL (
   SELECT s.idx,s.rev,t.boundary,least(x.a,x.b) AS lo,greatest(x.a,x.b) AS hi
   FROM source s
   CROSS JOIN LATERAL (VALUES (false,f.geom),(true,ST_Boundary(f.geom))) t(boundary,shape)
   CROSS JOIN LATERAL ST_Dump(ST_CollectionExtract(ST_Intersection(s.line,t.shape),2)) d
   CROSS JOIN LATERAL (SELECT ST_LineLocatePoint(s.line,ST_StartPoint(d.geom)) AS a,
                              ST_LineLocatePoint(s.line,ST_EndPoint(d.geom)) AS b) x
   WHERE s.line && f.geom AND NOT ST_IsEmpty(d.geom)
 ) c ON true
 ORDER BY f.osm_type,f.osm_id,c.idx,CASE WHEN c.rev THEN -c.hi ELSE c.lo END`
