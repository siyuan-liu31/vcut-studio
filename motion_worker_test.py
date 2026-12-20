"""Run with the offline anime interpreter. All frames are synthetic."""

import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import numpy as np

import motion_worker as m


class MotionTests(unittest.TestCase):
    def test_local_motion_survives_dedup(self):
        residual = np.zeros((90, 160, 3), np.uint8)
        residual[10, 10] = 50  # isolated compression noise
        self.assertTrue(m.near_duplicate(residual))
        residual[44:47, 70:74] = 90  # small moving detail
        self.assertFalse(m.near_duplicate(residual))

    def test_reverse_search_and_static_rejection(self):
        rng = np.random.default_rng(35)
        x = rng.normal(size=(32, 64))
        x /= np.linalg.norm(x, axis=1, keepdims=True)
        events = m.reversals(list(x[:16]) + list(x[14:6:-1]) + list(x[8:]))
        self.assertTrue(any(e["turn"] == 15 and e["end"] == 23 for e in events), events)
        self.assertEqual(m.reversals(list(x)), [])
        self.assertEqual(m.reversals([x[0]] * 70), [])

    def test_speed_labels(self):
        labels = m.speed_segments([0, 0.4, 1, 2, 2, 1, 0.5], [{"turn": 4, "end": 6}])
        self.assertEqual([r["kind"] for r in labels], ["still", "slow", "normal", "fast", "replay"])
        self.assertEqual(labels[-1]["end"], 7)

    def test_dense_cuts(self):
        shots = [{"start": i, "end": j} for i, j in [(0, 12), (12, 14), (14, 16), (16, 21)]]
        result = m.group_bursts(shots)
        self.assertEqual(len(result), 3)
        self.assertEqual(result[1]["end"], 16)
        self.assertTrue(result[1]["unstable"])
        self.assertEqual(result[1]["reversals"], [])

    def test_viewport_containment(self):
        for w, h in [(320, 180), (180, 320), (64, 64)]:
            corners = np.array([[0, w - 1, w - 1, 0], [0, 0, h - 1, h - 1], [1, 1, 1, 1]])
            for angle in range(-100, 101, 5):
                pose = [0.35, -0.4, 1.05, angle]
                matrix = m.matrix(w, h, np.array([0.1, 0.9]), pose, np.array([0.6, 0.3]))
                source = np.linalg.inv(np.vstack((matrix, [0, 0, 1]))) @ corners
                self.assertTrue((source[:2] >= -1e-6).all())
                self.assertTrue((source[:2] <= np.array([[w - 1], [h - 1]]) + 1e-6).all())

    def test_lagged_rebound_and_shake(self):
        p = {"Impact": 3, "Lag": 3, "Overshoot": 0.04, "Spin": 0, "Shake": 0.02}
        base = {"X": 0, "Y": 0, "Zoom": 1.2, "Rotation": 0}
        self.assertEqual(m.pose(base, p, 2, 60)[0], 0)
        self.assertAlmostEqual(m.pose(base, p, 3, 60)[0], 0.02)
        self.assertEqual(m.pose(base, p, 5, 60)[2], 1.2)
        self.assertGreater(m.pose(base, p, 8, 60)[2], 1.2)
        self.assertLess(m.pose(base, p, 13, 60)[2], 1.2)
        self.assertAlmostEqual(m.pose(base, p, 150, 60)[2], 1.2)

    def render(self, positions, cuts=(), draft=False, duplicates=()):
        cfg = {"Width": 8, "Height": 8, "ContentWidth": 8, "ContentHeight": 8, "Draft": draft}
        metrics = {"reusedFrames": 0, "sourceFramesKept": 0, "sceneHolds": 0}
        images = iter(np.full((8, 8, 3), i * 20, np.uint8) for i in range(10))
        results, calls = [], []

        def infer(left, right, f):
            self.assertTrue(np.all(right > left))
            calls.append(f)
            return (left + (right - left) * f).astype(np.uint8)

        with (
            tempfile.TemporaryDirectory() as folder,
            patch.object(m, "scan", return_value=(set(cuts), np.zeros((10, 2)), set(duplicates))),
        ):
            m.render_motion(
                cfg,
                Path(folder),
                "",
                (8, 8),
                list(range(10)),
                positions,
                24,
                metrics,
                lambda: next(images),
                lambda img: results.append(int(img[0, 0, 0])),
                lambda img: img,
                infer,
            )
        self.assertIsNone(next(images, None))
        return results, calls, metrics

    def test_retrace_order_freeze_and_cache(self):
        pos = [0, 3.5, 3.5, 2, 1, 2, 3.5, 4, 8, 6.5, 9]
        values, calls, metrics = self.render(pos)
        self.assertEqual(values, [20 * t for t in pos])
        self.assertEqual(calls, [0.5, 0.5])
        self.assertEqual(metrics["reusedFrames"], 3)
        self.assertLess(metrics["peakPendingFrames"], len(pos))
        self.assertEqual(self.render([4.8, 3.1, 1.8], draft=True)[0], [100, 60, 40])
        self.assertEqual(self.render([0, 1, 2])[2]["peakPendingFrames"], 0)

    def test_duplicate_pair_skips_inference_but_preserves_both_originals(self):
        values, calls, metrics = self.render([1, 1.3, 1.75, 2, 1.75, 1.3, 1], duplicates=[2])
        self.assertEqual(values, [20, 20, 40, 40, 40, 20, 20])
        self.assertEqual(calls, [])
        self.assertEqual(metrics["skippedDuplicates"], 1)

    def test_timestamp_roundoff(self):
        values, calls, _ = self.render([2 - 0.0000004, 2, 2 + 0.0000004])
        self.assertEqual(values, [40, 40, 40])
        self.assertEqual(calls, [])

    def test_cut_guard(self):
        vals, calls, _ = self.render([2, 3.75, 4, 6], [4])
        self.assertEqual(vals, [40, 60, 80, 120])
        self.assertEqual(calls, [])
        with self.assertRaisesRegex(ValueError, "crosses a cut"):
            self.render([8, 1], [4, 7])


if __name__ == "__main__":
    unittest.main()
