"""Unit tests for the model router and optional offline checkpoint smoke tests."""

import os
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch

import cv2 as cv
import numpy as np

from repair_sttn import (
    AUTO,
    DET,
    ModelSlot,
    Network,
    Router,
    block_size,
    blocks,
    evidence,
    predict,
    select,
    shift_reference,
    status,
)
from repair_video import Anchor, Timeline, signature
from tools.install_repair import STTN, install


class RoutingTest(unittest.TestCase):
    def test_only_one_live_model_even_on_failure(self):
        import weakref

        class Device:
            pass

        slot = ModelSlot()
        before = weakref.ref(slot.acquire("lama", Device))

        def fail():
            self.assertIsNone(before())
            raise RuntimeError("failed to load")

        with self.assertRaises(RuntimeError):
            slot.acquire(DET, fail)
        self.assertIsNone(slot.active)
        self.assertIsNone(slot.name)
        self.assertEqual(slot.cleanups, 2)
        with (
            patch("repair_sttn.status", return_value="ready"),
            patch("repair_sttn.Network", return_value=Device()),
            patch("repair_sttn.predict", side_effect=RuntimeError("inference")),
        ):
            router = Router({"Method": "auto"}, "unused")
            self.assertIsNone(router.run(AUTO, [], []))
            self.assertIsNone(router.slot.active)
            self.assertEqual(router.slot.cleanups, 1)

    def test_choices(self):
        for request, n, clean, risk, expect in [
            ("auto", 4, True, (0, 0), "base"),
            ("auto", 20, True, (0.02, 0.1), AUTO),
            ("auto", 20, True, (0.13, 0.8), DET),
            ("auto", 20, False, (0.13, 0.8), "base"),
            ("auto", 20, True, (0.94, 0.95), "base"),
            (AUTO, 1, False, (0.9, 0.95), AUTO),
            (DET, 1, False, None, DET),
        ]:
            self.assertEqual(select(request, n, clean, risk, {AUTO, DET})[0], expect)
        self.assertEqual(select("auto", 12, True, None, {DET}, False)[0], DET)
        self.assertEqual(select("auto", 12, True, None, set())[0], "base")

    def test_low_memory_retains_small_shot_references(self):
        self.assertEqual(block_size(960, 444, True), 48)
        self.assertLess(block_size(1920, 1080, True), block_size(1920, 1080, False))
        self.assertEqual(block_size(3840, 2160, True), 5)

    def test_bounded_overlap_and_cuts(self):
        for size in (5, 10, 48):
            samples = [SimpleNamespace(n=i, shot=i // 83) for i in range(250)]
            emitted = []
            for block, ids in blocks(samples, size):
                self.assertLessEqual(len(block), size)
                self.assertEqual(len({s.shot for s in block}), 1)
                emitted.extend(block[i].n for i in ids)
            self.assertEqual(emitted, list(range(250)))

    def test_missing_corrupt_and_disabled(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp)
            self.assertEqual(status(path, AUTO), "missing")
            bad = path / (AUTO + ".pth")
            bad.write_bytes(b"broken")
            self.assertEqual(status(path, AUTO), "invalid")
            with self.assertRaises(ValueError):
                Router({"Method": "auto", "Model": AUTO}, path)
            for opts in [
                {"Flow": "off"},
                {"Model": "base"},
                {"Method": "spatial"},
                {"Flow": "classic"},
                {"Flow": "raft"},
            ]:
                self.assertFalse(Router({"Method": "auto", **opts}, path).enabled)
            with (
                patch("pathlib.Path.home", return_value=path),
                self.assertRaises(ValueError),
            ):
                install(bad, sttn=DET)
            from repair_sttn import DIGESTS

            self.assertEqual(STTN, DIGESTS)

    def test_fault_reporting_and_forced_mode(self):
        with (
            patch("repair_sttn.status", return_value="ready"),
            patch("repair_sttn.Network", side_effect=RuntimeError("device")),
        ):
            auto = Router({"Method": "auto"}, "unused")
            self.assertIsNone(auto.run(AUTO, [], []))
            self.assertEqual(auto.health[AUTO], "failed")
            self.assertIn(AUTO, auto.warnings)
            with self.assertRaises(RuntimeError):
                Router({"Method": "auto", "Model": DET}, "unused").run(DET, [], [])

    def test_no_residual_copy(self):
        img = np.full((128, 360, 3), 71, np.uint8)
        cv.putText(img, "LETTER", (63, 84), 0, 1.4, (255,) * 3, 3)
        mask = np.zeros((128, 360), np.uint8)
        mask[42:95, 48:285] = 255
        self.assertGreater(evidence(img, img, mask)[0], 0.9)
        self.assertEqual(evidence(img, np.zeros_like(img), mask)[0], 0)

    def test_camera_pan_and_rejection(self):
        src = np.random.default_rng(4).integers(10, 240, (200, 440, 3), dtype=np.uint8)
        mask = np.zeros((200, 440), np.uint8)
        mask[120:155, 125:288] = 255
        shifted = np.roll(src, 41, axis=1)
        img = src.copy()
        img[mask > 0] = 255
        fit = shift_reference(img, mask, [shifted], False)
        self.assertIsNotNone(fit)
        np.testing.assert_array_equal(fit[1][mask > 0], src[mask > 0])
        self.assertIsNone(shift_reference(img, mask, [np.zeros_like(src)], True))

    def test_long_gap_requires_same_shot_and_strokes(self):
        tr = Timeline({"ROI": None, "Start": 0, "End": 0, "SampleFPS": 4}, {})
        tr.times = [0, 0.9, 1.1, 1.2]
        tr.cuts = {0, 3}
        tr.keys = [0]
        image = np.random.default_rng(1).integers(10, 240, (50, 200), dtype=np.uint8)
        tr.anchors = [
            Anchor(0, "subtitles", (0, 0, 200, 50), signature(image), "letters")
        ]
        tr.index_shots()
        self.assertTrue(tr.regions(1, image))
        self.assertFalse(tr.regions(2, np.zeros_like(image)))
        self.assertFalse(tr.regions(3, image))

    def test_overlap_normalizes(self):
        class Fake:
            auto = True

            def __call__(self, images, masks):
                return images

        src = np.zeros((19, 120, 640, 3), np.uint8)
        src[:] = np.arange(19)[:, None, None, None] * 10
        m = np.zeros(src.shape[:3], np.uint8)
        m[:, 33:65] = 255
        for low, limit in [(False, 12), (True, 5)]:
            slot = ModelSlot(low)
            np.testing.assert_array_equal(src, predict(Fake(), src, m, slot))
            self.assertGreater(slot.max_batch, 0)
            self.assertLessEqual(slot.max_batch, limit)

    @unittest.skipUnless(os.getenv("VCUT_TEST_STTN") == "1", "local models")
    def test_real_models(self):
        root = Path.home() / ".local/share/vcut/repair"
        for name in (AUTO, DET):
            model = Network(root, name)
            x = np.full((3, 120, 640, 3), 88, np.uint8)
            m = np.zeros(x.shape[:3], np.uint8)
            m[:, 50:75, 180:395] = 255
            out = predict(model, x, m)
            self.assertEqual(
                out.shape,
                (3, 120 if name == AUTO else 240, 640 if name == AUTO else 432, 3),
            )
            self.assertLess(np.mean(np.abs(out.astype("f") - 88)), 25)
