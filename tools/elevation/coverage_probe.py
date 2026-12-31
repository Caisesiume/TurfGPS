"""Offline return coverage diagnostics. Never constructs walking grades."""

import argparse
import hashlib
import json
import math
from pathlib import Path
import xml.etree.ElementTree as ET

import laspy
import numpy as np
from pyproj import Transformer


def surface(tags):
    bridge = {}
    for tag in tags:
        key, value = tag.get("k", ""), tag.get("v", "")
        family = key.partition(":")[0].strip().lower()
        if family == "man_made" and value.strip().lower() == "bridge":
            return "unknown"
        if family != "bridge":
            continue
        if (key in bridge or key != key.lower()
                or any(not part or part != part.strip() for part in key.split(":"))
                or not value.strip()):
            return "unknown"
        bridge[key] = value
    if not bridge or bridge == {"bridge": "no"}:
        return "ground"
    if bridge.get("bridge") == "yes":
        return "bridge"
    return "unknown"


def paths(path, project):
    root = ET.parse(path).getroot()
    nodes = {}
    for n in root.findall("node"):
        lon, lat = float(n.attrib["lon"]), float(n.attrib["lat"])
        if not (-180 <= lon <= 180 and -90 <= lat <= 90):
            raise ValueError("invalid WGS84 vertex")
        nodes[n.attrib["id"]] = project.transform(lon, lat, errcheck=True)
    for way in root.findall("way"):
        if not any(t.get("k") == "highway" and t.get("v") == "footway"
                   for t in way.findall("tag")):
            continue
        kind = surface(way.findall("tag"))
        refs = [nd.attrib["ref"] for nd in way.findall("nd")]
        for a, b in zip(refs, refs[1:]):
            yield (way.attrib["id"], a, b), nodes[a], nodes[b], kind


def classified_points(reader, lo, hi, classes, vertical=False):
    chunks = {code: [] for code in classes}
    for chunk in reader.chunk_iterator(250_000):
        x, y = np.asarray(chunk.x), np.asarray(chunk.y)
        near = ((x >= lo[0]) & (x <= hi[0]) & (y >= lo[1]) & (y <= hi[1])
                & (np.asarray(chunk.withheld) == 0)
                & (np.asarray(chunk.synthetic) == 0))
        classification = np.asarray(chunk.classification)
        z = np.asarray(chunk.z) if vertical else None
        for code, parts in chunks.items():
            use = near & (classification == code)
            if use.any():
                columns = [x[use], y[use]]
                if vertical:
                    columns.append(z[use])
                parts.append(np.column_stack(columns))
    return {code: np.concatenate(parts) if parts else np.empty((0, 3 if vertical else 2))
            for code, parts in chunks.items()}


def bin_returns(start, end, points, radius):
    # Equal bins at most one metre long. Exclude observations beyond
    # either endpoint even if they are very close to the end of the way.
    d = np.subtract(end, start)
    length = math.hypot(*d)
    if not 0 < length <= 10_000:
        raise ValueError("invalid or oversized stretch for local probe")
    unit = d / length
    delta = points - start
    along = delta @ unit
    across = delta @ np.array([-unit[1], unit[0]])
    # Project from each endpoint so that an exact endpoint always
    # compares against zero, independent of rounding in the length.
    past_end = (points - end) @ unit
    inside = (along >= 0) & (past_end <= 0) & (np.abs(across) <= radius)
    count = math.ceil(length)
    indices = np.minimum(count - 1, (along[inside] * count / length).astype(int))
    return np.bincount(indices, minlength=count), inside, indices


def occupancy(start, end, points, radius):
    return bin_returns(start, end, points, radius)[0]


def vertical_bins(hits, indices, z):
    if z is None:
        return [dict(status="unknown", count=None, min_m=None, median_m=None, max_m=None)
                for _ in hits]
    if not np.isfinite(z).all():
        raise ValueError("non-finite vertical observation")
    ordered = z[np.argsort(indices)]
    bins = []
    offset = 0
    for count in hits.tolist():
        if count:
            values = ordered[offset:offset + count]
            bins.append(dict(status="observed", count=count, min_m=float(values.min()),
                             median_m=float(np.median(values)), max_m=float(values.max())))
            offset += count
        else:
            bins.append(dict(status="gap", count=0, min_m=None, median_m=None, max_m=None))
    return bins


def digest(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def measure(args):
    if digest(args.tile) != args.sha256:
        raise ValueError("unexpected point cloud digest")
    if not 0 < args.radius <= 10:
        raise ValueError("invalid diagnostic radius")
    unit = getattr(args, "vertical_unit", None)
    datum = getattr(args, "vertical_datum", None)
    vertical = unit is not None or datum is not None
    if vertical and (unit != "m" or not isinstance(datum, str)
                     or datum.strip().lower() in {"", "unknown", "none", "n/a", "?"}):
        raise ValueError("confirm vertical unit m and supply a verified vertical datum")
    with laspy.open(args.tile) as reader:
        code = args.bridge_class
        if code is not None or args.bridge_product is not None:
            maximum = reader.header.point_format.dimension_by_name("classification").max
            if (type(code) is not int or not 0 <= code <= maximum or code == 2
                    or not args.bridge_product or not args.bridge_product.strip()):
                raise ValueError("supply a supported non-ground bridge class and product reference")
        classes = {"ground": 2, "bridge": code, "unknown": None}
        crs = reader.header.parse_crs()
        if not crs or not crs.is_projected or any(
                a.unit_conversion_factor != 1 for a in crs.axis_info[:2]):
            raise ValueError("projected horizontal CRS in metres required")
        if vertical:
            scale = reader.header.scales[2]
            if not math.isfinite(scale) or scale <= 0 or not math.isfinite(reader.header.offsets[2]):
                raise ValueError("invalid vertical scale or offset")
            if any(axis.unit_conversion_factor != 1 for axis in crs.axis_info[2:]):
                raise ValueError("vertical CRS conflicts with metres")
        project = Transformer.from_crs(4326, crs, always_xy=True, allow_ballpark=False)
        spans = list(paths(args.osm, project))
        if not spans:
            raise ValueError("no footway stretches")
        endpoints = np.array([s[1:3] for s in spans]).reshape(-1, 2)
        lo, hi = endpoints.min(0) - args.radius, endpoints.max(0) + args.radius
        if not np.all(hi - lo <= 2000):
            raise ValueError("use a local extract no larger than 2 km")
        points = classified_points(reader, lo, hi, set(classes.values()) - {None}, vertical)
    rows = []
    for identity, start, end, kind in spans:
        selected = classes[kind]
        returns = points.get(selected)
        xy = returns[:, :2] if returns is not None else np.empty((0, 2))
        hits, inside, indices = bin_returns(start, end, xy, args.radius)
        empty = None if selected is None else np.flatnonzero(hits == 0).tolist()
        row = dict(way_nodes=identity, surface=kind, return_class=selected,
                   bins=len(hits), empty=empty)
        if vertical:
            z = returns[inside, 2] if returns is not None else None
            row["vertical_bins"] = vertical_bins(hits, indices, z)
        rows.append(row)
    report = dict(tile=args.sha256, osm=digest(args.osm), crs=crs.to_string(),
                  bridge_class=code, bridge_product=args.bridge_product,
                  transform_accuracy_m=project.accuracy, radius_m=args.radius,
                  spans=len(rows), bins=sum(r["bins"] for r in rows),
                  unknown_bins=sum(r["bins"] for r in rows if r["empty"] is None),
                  empty_bins=sum(len(r["empty"]) for r in rows if r["empty"] is not None),
                  spans_with_gaps=sum(bool(r["empty"]) for r in rows), rows=rows)
    if vertical:
        report.update(vertical_unit=unit, vertical_datum=datum.strip())
    return report


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("tile", type=Path)
    parser.add_argument("sha256")
    parser.add_argument("osm", type=Path)
    parser.add_argument("--radius", type=float, required=True)
    parser.add_argument("--bridge-class", type=int, help="verified deck class for this tile")
    parser.add_argument("--bridge-product", help="product and edition classification reference")
    parser.add_argument("--vertical-unit", choices=["m"], help="confirm LAS Z in metres")
    parser.add_argument("--vertical-datum", help="verified vertical datum for LAS Z")
    print(json.dumps(measure(parser.parse_args()), allow_nan=False))
