import unittest
from pathlib import Path
from tempfile import TemporaryDirectory
from types import SimpleNamespace

import laspy
import numpy as np
from pyproj import CRS

from coverage_probe import classified_points, digest, measure, occupancy


class BridgeTest(unittest.TestCase):
    def setUp(self):
        tmp = TemporaryDirectory(dir=Path.cwd())
        self.addCleanup(tmp.cleanup)
        tile = Path(tmp.name) / "mixed.las"
        header = laspy.LasHeader(point_format=6, version="1.4")
        header.add_crs(CRS.from_epsg(3857))
        cloud = laspy.LasData(header)
        # Two 2.89 m spans. Ground under every deck bin, deck points
        # over an approach gap and in all three deck bins (two flagged).
        cloud.x = np.array([0.5, 2.5, 3.5, 4.5, 5.5, 1.5, 3.5, 4.5, 5.5, 3.5, 3.5])
        cloud.classification = np.array([2]*5 + [17]*6)
        cloud.z = np.array([0, -2.5, 1, 2, 3, 10, 15, 99, 98, 11, 12.5])
        cloud.withheld[7] = 1
        cloud.synthetic[8] = 1
        cloud.write(tile)
        self.args = SimpleNamespace(tile=tile, sha256=digest(tile), radius=0.5,
                                    osm=tile.with_suffix(".osm"), bridge_class=None,
                                    bridge_product=None)

    def probe(self, tags='<tag k="bridge" v="yes"/>'):
        self.args.osm.write_text(f"""<osm>
          <node id="1" lat="0" lon="0"/>
          <node id="2" lat="0" lon="0.000026"/>
          <node id="3" lat="0" lon="0.000052"/>
          <way id="4"><nd ref="1"/><nd ref="2"/><tag k="highway" v="footway"/></way>
          <way id="5"><nd ref="2"/><nd ref="3"/><tag k="highway" v="footway"/>{tags}</way>
        </osm>""")
        return measure(self.args)

    def test_unknown_deck(self):
        result = self.probe()
        self.assertIsNone(result["rows"][1]["empty"])
        self.assertEqual(result["unknown_bins"], 3)
        self.assertEqual(result["empty_bins"], 1)

    def test_separate_classes(self):
        self.args.bridge_class = 17
        self.args.bridge_product = "fixture/edition-1"
        result = self.probe()
        approach, deck = result["rows"]
        self.assertEqual(approach["empty"], [1])
        self.assertEqual(deck["empty"], [1, 2])
        self.assertEqual(deck["return_class"], 17)
        self.assertEqual(result["bridge_product"], "fixture/edition-1")
        self.assertEqual(result["unknown_bins"], 0)
        self.args.bridge_class = 42
        self.assertEqual(self.probe()["rows"][1]["empty"], [0, 1, 2])

    def test_vertical_bins(self):
        self.args.bridge_class, self.args.bridge_product = 17, "fixture"
        default = self.probe()
        self.assertNotIn("vertical_bins", default["rows"][0])
        self.args.vertical_unit, self.args.vertical_datum = "m", "fixture"
        report = self.probe()
        self.assertEqual(report.pop("vertical_unit"), "m")
        self.assertEqual(report.pop("vertical_datum"), "fixture")
        ground, deck = [row.pop("vertical_bins") for row in report["rows"]]
        self.assertEqual(report, default)
        gap = dict(status="gap", count=0, min_m=None, median_m=None, max_m=None)
        self.assertEqual(ground, [
            dict(status="observed", count=1, min_m=0, median_m=0, max_m=0),
            gap, dict(status="observed", count=1, min_m=-2.5, median_m=-2.5, max_m=-2.5)])
        self.assertEqual(deck, [
            dict(status="observed", count=3, min_m=11, median_m=12.5, max_m=15),
            gap, gap])

    def test_vertical_unknown(self):
        self.args.vertical_unit, self.args.vertical_datum = "m", "fixture"
        unknown = dict(status="unknown", count=None, min_m=None, median_m=None, max_m=None)
        self.assertEqual(self.probe()["rows"][1]["vertical_bins"], [unknown]*3)
        self.args.bridge_class, self.args.bridge_product = 17, "fixture"
        row = self.probe('<tag k="bridge" v="maybe"/>')["rows"][1]
        self.assertEqual(row["vertical_bins"], [unknown]*3)

    def test_invalid_vertical_metadata(self):
        for unit, datum in [(None, "fixture"), ("m", None), ("ft", "fixture"),
                            ("m", " "), ("m", "unknown"), ("m", 1)]:
            with self.subTest(unit=unit, datum=datum), self.assertRaises(ValueError):
                self.args.vertical_unit, self.args.vertical_datum = unit, datum
                self.probe()

    def test_invalid_z_scale(self):
        cloud = laspy.read(self.args.tile)
        cloud.header.scales[2] = -0.01
        cloud.write(self.args.tile)
        self.args.sha256 = digest(self.args.tile)
        self.args.vertical_unit, self.args.vertical_datum = "m", "fixture"
        with self.assertRaisesRegex(ValueError, "scale"):
            self.probe()

    def test_invalid_mapping(self):
        for code, product in [(2, "fixture"), (-1, "fixture"), (256, "fixture"),
                              (17, None), (17, "  "), (None, "fixture")]:
            with self.subTest(code=code, product=product), self.assertRaises(ValueError):
                self.args.bridge_class, self.args.bridge_product = code, product
                self.probe()

    def test_class_must_fit_point_format(self):
        header = laspy.LasHeader(point_format=3, version="1.2")
        header.add_crs(CRS.from_epsg(3857))
        laspy.LasData(header).write(self.args.tile)
        self.args.sha256 = digest(self.args.tile)
        self.args.bridge_class, self.args.bridge_product = 32, "fixture"
        with self.assertRaisesRegex(ValueError, "bridge class"):
            self.probe()

    def test_ambiguous_tags(self):
        self.args.bridge_class, self.args.bridge_product = 17, "fixture"
        for tags in ['<tag k="bridge"/>', '<tag k="bridge" v=" "/>',
                     '<tag k="bridge" v="yes;no"/>', '<tag k=" Bridge " v="yes"/>',
                     '<tag k="bridge" v="no"/><tag k="bridge" v="yes"/>',
                     '<tag k="bridge" v="yes"/><tag k="bridge" v="no"/>',
                     '<tag k="man_made" v="bridge"/>',
                     '<tag k="bridge:structure" v="beam"/>',
                     '<tag k="bridge" v="no"/><tag k="bridge:name" v="X"/>']:
            with self.subTest(tags=tags):
                self.assertIsNone(self.probe(tags)["rows"][1]["empty"])
        self.assertEqual(self.probe('<tag k="bridge" v="no"/>')["rows"][1]["empty"], [])
        named = '<tag k="bridge" v="yes"/><tag k="bridge:name" v="Fixture"/>'
        self.assertEqual(self.probe(named)["rows"][1]["empty"], [1, 2])


class CoverageTest(unittest.TestCase):
    def test_interior_and_endpoints(self):
        points = np.array([[-0.1, 0], [0, 0], [1.4, 0.6], [3, 0], [3.1, 0]])
        counts = occupancy([0, 0], [3, 0], points, 0.5)
        self.assertEqual(list(counts), [1, 0, 1])
        self.assertEqual(list(occupancy([0, 0], [3, 0], np.empty((0, 2)), 1)), [0]*3)
        with self.assertRaises(ValueError):
            occupancy([0, 0], [0, 0], points, 1)

    def test_exact_diagonal_end(self):
        points = np.array([[2., 3.], [2., np.nextafter(3., 4.)]])
        counts = occupancy([0, 0], [2, 3], points, 0.5)
        self.assertEqual(list(counts), [0, 0, 0, 1])
        self.assertEqual(list(occupancy([2, 3], [0, 0], points, 0.5)), [1, 0, 0, 0])

    def test_direction(self):
        points = np.array([[0, 0.3], [0.1, 0.4]])
        self.assertEqual(list(occupancy([0, 2], [0, 0], points, 0.5)), [0, 2])

    def test_ground_filter(self):
        class Chunk:
            x = y = [0, 1, 2, 3, 4, 5]
            classification = [6, 2, 2, 2, 17, 2]
            withheld = [0, 1, 0, 0, 0, 0]
            synthetic = [0, 0, 1, 0, 0, 0]

        class Reader:
            def chunk_iterator(self, size):
                yield Chunk()

        points = classified_points(Reader(), [0, 0], [4, 4], {2})
        self.assertEqual(points[2].tolist(), [[3, 3]])
