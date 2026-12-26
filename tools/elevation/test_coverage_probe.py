import unittest

import numpy as np

from coverage_probe import ground_points, occupancy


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

        chunks = list(ground_points(Reader(), [0, 0], [4, 4]))
        self.assertEqual(np.concatenate(chunks).tolist(), [[3, 3]])
