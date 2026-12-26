"""Offline ground-return coverage diagnostics. Never constructs walking grades."""

import argparse
import hashlib
import json
import math
from pathlib import Path
import xml.etree.ElementTree as ET

import laspy
import numpy as np
from pyproj import Transformer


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
        refs = [nd.attrib["ref"] for nd in way.findall("nd")]
        for a, b in zip(refs, refs[1:]):
            yield (way.attrib["id"], a, b), nodes[a], nodes[b]


def ground_points(reader, lo, hi):
    for chunk in reader.chunk_iterator(250_000):
        ok = ((np.asarray(chunk.classification) == 2)
              & (np.asarray(chunk.withheld) == 0)
              & (np.asarray(chunk.synthetic) == 0))
        x, y = np.asarray(chunk.x)[ok], np.asarray(chunk.y)[ok]
        near = (x >= lo[0]) & (x <= hi[0]) & (y >= lo[1]) & (y <= hi[1])
        if near.any():
            yield np.column_stack((x[near], y[near]))


def occupancy(start, end, points, radius):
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
    return np.bincount(indices, minlength=count)


def digest(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def measure(args):
    if digest(args.tile) != args.sha256:
        raise ValueError("unexpected point cloud digest")
    if not 0 < args.radius <= 10:
        raise ValueError("invalid diagnostic radius")
    with laspy.open(args.tile) as reader:
        crs = reader.header.parse_crs()
        if not crs or not crs.is_projected or any(
                a.unit_conversion_factor != 1 for a in crs.axis_info[:2]):
            raise ValueError("projected horizontal CRS in metres required")
        project = Transformer.from_crs(4326, crs, always_xy=True, allow_ballpark=False)
        spans = list(paths(args.osm, project))
        if not spans:
            raise ValueError("no footway stretches")
        endpoints = np.array([s[1:] for s in spans]).reshape(-1, 2)
        lo, hi = endpoints.min(0) - args.radius, endpoints.max(0) + args.radius
        if not np.all(hi - lo <= 2000):
            raise ValueError("use a local extract no larger than 2 km")
        points = list(ground_points(reader, lo, hi))
    xy = np.concatenate(points) if points else np.empty((0, 2))
    rows = []
    for identity, start, end in spans:
        hits = occupancy(start, end, xy, args.radius)
        rows.append(dict(way_nodes=identity, bins=len(hits),
                         empty=np.flatnonzero(hits == 0).tolist()))
    return dict(tile=args.sha256, osm=digest(args.osm), crs=crs.to_string(),
                transform_accuracy_m=project.accuracy, radius_m=args.radius,
                spans=len(rows), bins=sum(r["bins"] for r in rows),
                empty_bins=sum(len(r["empty"]) for r in rows),
                spans_with_gaps=sum(bool(r["empty"]) for r in rows), rows=rows)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("tile", type=Path)
    parser.add_argument("sha256")
    parser.add_argument("osm", type=Path)
    parser.add_argument("--radius", type=float, required=True)
    print(json.dumps(measure(parser.parse_args()), allow_nan=False))
