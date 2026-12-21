import json
import unittest
from pathlib import Path
from typing import ClassVar
from unittest.mock import patch

import numpy as np

import effects_worker as fx


class Effects(unittest.TestCase):
    cards: ClassVar = {
        v["id"]: v
        for v in json.loads(Path(__file__).with_name("effects.json").read_text())
    }
    cues: ClassVar = [{"frame": 3, "strength": 0.85}, {"frame": 23, "strength": 0.96}]

    def test_compact_preserves_decoded_drawings(self):
        import shutil
        import subprocess
        import tempfile
        if not shutil.which("ffmpeg") or not shutil.which("ffprobe"):
            self.skipTest("requires ffmpeg and ffprobe")
        with tempfile.TemporaryDirectory() as folder:
            def frames(path):
                data = subprocess.check_output(["ffmpeg", "-v", "error", "-i", str(path),
                                                "-f", "rawvideo", "-pix_fmt", "yuv420p", "-"])
                return np.frombuffer(data, np.uint8).reshape(-1, 128*96*3//2)
            keys = [0, 1, 4, 8, 9]
            for rate in (10, 24, 60, 120):
                with self.subTest(rate=rate):
                    src, dst = Path(folder) / f"in{rate}.mp4", Path(folder) / f"keys{rate}.mp4"
                    subprocess.run(["ffmpeg", "-v", "error", "-f", "lavfi", "-i",
                                    f"testsrc2=s=128x96:r={rate}:d=1", "-frames:v", "10",
                                    "-c:v", "libx264", str(src)], check=True)
                    fx.compact(src, keys, dst)
                    np.testing.assert_array_equal(frames(src)[keys], frames(dst))

    def test_clock(self):
        for name, card in self.cards.items():
            if card["mode"] != "motion":
                continue
            for n in [5, 28, 51]:
                m = fx.design(name, n, 21, [], 1, False)
                a = np.array(m["time"])
                np.testing.assert_array_equal(a[:, 0], np.arange(n))
                self.assertTrue(np.all((0 <= a[:, 1]) & (a[:, 1] <= 20)))
                self.assertEqual(bool((np.diff(a[:, 1]) < 0).any()), card["reverse"])

    def test_turn(self):
        m = fx.design("mirror", 28, 8, self.cues, 1, False, True, 12.7)
        a = np.array(m["time"])[:, 1]
        self.assertEqual(a.argmin(), 13)
        self.assertEqual(a[0], a[-1])
        self.assertTrue(abs(a[12] - a[13]) < abs(a[0] - a[1]) * 0.08)
        self.assertGreater(a[-1] - a[-2], 0)
        self.assertEqual(np.array(m["zoom"])[:, 1].argmin(), 13)

    def test_protection(self):
        def pick(
            scene="turn", cuts=None, count=8, reverse=True, last=None, cues=self.cues
        ):
            return fx.choose(
                {"scene": scene, "reversible": reverse, "start": 0, "end": 28},
                {"keys": list(range(count)), "cuts": cuts or []},
                cues,
                self.cards,
                last,
                60,
            )[0]

        self.assertEqual(pick(), "mirror")
        self.assertEqual(pick(last="mirror"), "lift")
        self.assertNotEqual(pick(reverse=False), "mirror")
        self.assertEqual(pick(count=2), "push")
        self.assertEqual(pick(scene="dialogue"), "hold")
        self.assertIsNone(pick(cuts=[2]))
        self.assertEqual(pick(cues=[]), "hold")

    def test_pose_lock(self):
        a = fx.design("lift", 50, 101, self.cues, 1, False, source_pivot=24)
        curve = np.array(a["time"])[:, 1]
        self.assertEqual(curve[23], 24)
        self.assertTrue((np.diff(curve) > 0).all())
        self.assertEqual(curve[-1], 100)

    def test_impact_at_edges(self):
        for effect in ("freeze", "recoil"):
            for n in (5, 28, 60, 121):
                for pivot in (1, 2, 4, n // 2, n - 6, n - 3):
                    if not 1 <= pivot <= n - 3:
                        continue
                    with self.subTest(effect=effect, frames=n, pivot=pivot):
                        m = fx.design(effect, n, 24, [], 1, False, pivot=pivot)
                        pos = np.array(m["time"])[:, 1]
                        self.assertEqual(m["impact"], pivot)
                        self.assertEqual((pos[0], pos[-1]), (0, 23))
                        delta = np.diff(pos)
                        self.assertTrue(np.all(delta[:pivot] > 0))
                        self.assertLessEqual(delta[pivot], 0)
                        self.assertGreater(delta[-1], 0)
                        if effect == "freeze":
                            self.assertEqual(delta.min(), 0)
                        else:
                            self.assertLess(delta.min(), 0)

    def plan_rows(self, rows):
        import tempfile

        analysis = dict(width=1280, height=720, detail=80, cuts=[],
                        frames=15, keys=[0, 3, 6, 9, 12])
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            manifest = root / "shots.json"
            manifest.write_text(json.dumps([
                dict(start=i * 30, end=i * 30 + 30, source="input.mp4", **row)
                for i, row in enumerate(rows)
            ]))
            (root / "input.mp4").touch()
            with (
                patch.object(fx, "onsets", return_value=(30 * len(rows), [])),
                patch.object(fx, "inspect", return_value=analysis),
                patch.object(fx, "compact") as extract,
            ):
                fx.plan(None, manifest, root, 60, self.cards.values())
            shots = json.loads((root / "plan.json").read_text())["shots"]
            self.assertEqual(extract.call_count, sum("compactSource" in s for s in shots))
            for shot in shots:
                if "motion" in shot:
                    shot["data"] = json.loads((root / shot["motion"]).read_text())
            return shots

    def test_no_room_for_recovery(self):
        shots = self.plan_rows([
            dict(scene="hit", effect=effect, reversible=True, pivot=28, compact=True)
            for effect in ("freeze", "recoil")
        ])
        for shot in shots:
            self.assertEqual(shot["status"], "review")
            self.assertNotIn("motion", shot)
            self.assertNotIn("compactSource", shot)

    def test_compact_pose_lock(self):
        cases = [(3, 1), (4, 1), (4.5, 1), (5, 1), (5.5, 1.5), (6, 2)]
        shots = self.plan_rows([
            dict(scene="lift", effect="lift", compact=True, pivot=15, sourcePivot=p)
            for p, _ in cases
        ])
        for shot, (source, expected) in zip(shots, cases):
            with self.subTest(source=source):
                self.assertEqual(shot["impact"], shot["start"] + 15)
                self.assertIn("compactSource", shot)
                self.assertEqual(shot["data"]["time"][15], [15, expected])

    def test_compact_pose_endpoints(self):
        row = dict(scene="lift", effect="lift", pivot=15)
        first, last, original = self.plan_rows([
            dict(**row, compact=True, sourcePivot=2),
            dict(**row, compact=True, sourcePivot=13),
            dict(**row, compact=False, sourcePivot=2),
        ])
        for shot in (first, last):
            self.assertEqual(shot["status"], "review")
            self.assertNotIn("compactSource", shot)
        self.assertEqual(original["data"]["time"][15], [15, 2])

    def test_relay_limits(self):
        for limit, width in ((1.65, 0.33), (2.8, 0.56)):
            with self.subTest(limit=limit):
                src = [[0.5, 0.5, 0.2]] * 2
                dst = [[0.5, 0.5, width]] * 2
                self.assertIsNotNone(fx.relay(30, src, dst, limit))
                dst[1] = [0.5, 0.5, width + 0.00001]
                self.assertIsNone(fx.relay(30, src, dst, limit))

    def test_relay_join_threshold(self):
        def row(x):
            return dict(scene="relay", anchors=[[0.5, 0.5, 0.2]] * 2,
                        targets=[[x, 0.5, 0.3]] * 2)

        shots = self.plan_rows([row(0.5), row(0.545), row(0.49999)])
        self.assertEqual([s["status"] for s in shots], ["planned", "planned", "review"])

    def test_onsets(self):
        x = np.zeros(16000, dtype="<f4")
        with patch.object(fx.sp, "check_output", return_value=x.tobytes()):
            self.assertEqual(fx.onsets("x", 60), (60, []))
        x[8000] = 1
        with patch.object(fx.sp, "check_output", return_value=x.tobytes()):
            n, p = fx.onsets("x", 60)
            self.assertEqual(n, 60)
            self.assertLessEqual(abs(p[0]["frame"] - 30), 2)

    def test_join_zoom(self):
        row = fx.design("mirror-in", 28, 19, self.cues, 1, False, amount=0.14)
        a = np.array(row["time"])[:, 1]
        z = np.array(row["zoom"])[:, 1]
        self.assertEqual(z.argmax(), a.argmax())
        self.assertAlmostEqual(z.max(), 1.14)
        self.assertEqual(z[0], z[-1])
        self.assertLess(abs(a[14] - a[13]), abs(a[1] - a[0]) * 0.1)

    def test_relay(self):
        a = [[0.47, 0.49, 0.2], [0.53, 0.46, 0.21]]
        b = [[0.5, 0.6, 0.32], [0.5, 0.55, 0.33]]
        plan = fx.relay(15, a, b)
        for j in [0, -1]:
            for i, d in enumerate(["x", "y"]):
                out = 0.5 + (a[j][i] - 0.5 - plan[d][j][1]) * plan["zoom"][j][1]
                self.assertAlmostEqual(out, b[j][i], places=5)
        self.assertIsNone(fx.relay(15, b, a))

    def test_local_accent_and_explicit_hold(self):
        q = {"keys": list(range(10)), "cuts": []}
        row = {"start": 1800, "end": 1830, "scene": "turn", "reversible": True}
        cues = [{"frame": 3, "strength": 0.65}, {"frame": 16, "strength": 1.2}]
        self.assertEqual(fx.choose(row, q, cues, self.cards, None, 60)[0], "mirror-in")
        row.update(scene="still", effect="hold")
        self.assertEqual(fx.choose(row, q, cues, self.cards, None, 60)[0], "hold")
