"""Run with the isolated repair interpreter via python -m unittest repair_video_test."""

import os
import unittest
from pathlib import Path

import av
import cv2 as cv
import numpy as np

from repair_video import (
    PixelSpace,
    Restorer,
    Sample,
    Timeline,
    align,
    borrow,
    classify,
    cut,
    detect,
    planes,
    regions_mask,
)


class VideoTest(unittest.TestCase):
    def test_targets(self):
        rows = [
            {"text": text, "box": box, "confidence": 1}
            for text, box in [
                ("对白", [0.3, 0.85, 0.4, 0.08]),
                ("图标", [0.02, 0.01, 0.17, 0.06]),
                ("AI生成", [0.85, 0.01, 0.10, 0.03]),
                ("墙上文字", [0.35, 0.36, 0.2, 0.05]),
            ]
        ]
        for name, n in [("watermark", 1), ("subtitles", 1), ("both", 2)]:
            hits = classify(rows, 720, 1280, name)
            self.assertEqual(len(hits), n)
            if n == 1:
                self.assertEqual(hits[0][0], name)
        self.assertEqual(
            detect(lambda _: [{"text": "抖音搜索"}], np.zeros((12, 12)), "both", []), []
        )

    def test_auto_mask(self):
        g = np.full((120, 360), 150, "uint8")
        for thickness, color in [(9, 12), (2, 240)]:
            cv.putText(
                g, "TEST", (80, 87), cv.FONT_HERSHEY_SIMPLEX, 1.8, color, thickness
            )
        m = regions_mask(
            g,
            [("subtitles", (70, 35, 235, 96))],
            {"Mask": "text", "ROI": None, "Protect": None},
        )
        self.assertGreater((m[g != 150] > 0).mean(), 0.99)
        self.assertLess((m > 0).mean(), 0.4)

    def test_protect_and_interval(self):
        cfg = {
            "ROI": [0, 0, 64, 56],
            "Mask": "box",
            "Protect": [4, 6, 20, 20],
            "Start": 1,
            "End": 2,
            "SampleFPS": 4,
            "Target": "subtitles",
        }
        tr = Timeline(cfg, {})
        tr.times = [0, 1, 2]
        g = np.zeros((70, 86), "uint8")
        self.assertFalse(tr.regions(0, g))
        self.assertFalse(tr.regions(2, g))
        m = regions_mask(g, tr.regions(1, g), cfg)
        self.assertEqual(np.count_nonzero(m), 64 * 56 - 400)
        self.assertFalse(m[6:26, 4:24].any())

    def test_yuv(self):
        for fmt, val in [("yuv420p", 128), ("yuv420p10le", 512)]:
            frame = av.VideoFrame(80, 56, fmt)
            for p in planes(frame):
                p.fill(val)
            space = PixelSpace({"pix_fmt": fmt})
            mask = np.zeros((56, 80), "uint8")
            mask[10:20, 14:34] = 255
            box = 0, 0, 80, 56
            img = space.read(frame, box)
            img[mask > 0] = (40, 130, 220)
            space.paste(frame, box, img, mask)
            self.assertTrue(np.all(planes(frame)[0][mask == 0] == val))
            self.assertLess(
                np.max(
                    np.abs(space.read(frame, box)[14, 20].astype(int) - [40, 130, 220])
                ),
                4,
            )

    def test_align(self):
        base = np.random.default_rng(6).integers(0, 255, (200, 320, 3), dtype=np.uint8)
        base = cv.GaussianBlur(base, (5, 5), 1)
        other = cv.warpAffine(base, np.float32([[1, 0, 4], [0, 1, 3]]), (320, 200))
        a = base.copy()
        a[90:110, 110:180] = 255
        m = np.zeros(a.shape[:2], "uint8")
        m[90:110, 110:180] = 255
        score, b, valid = align(a, other, m, np.zeros_like(m))
        self.assertLess(score, 3)
        self.assertLess(cv.absdiff(b, base)[valid].mean(), 3)
        self.assertIsNone(align(a, other, m, np.full_like(m, 255)))
        self.assertTrue(cut(m, 255 - m))

    def test_reject_contaminated(self):
        frame = av.VideoFrame(140, 110, "yuv420p")
        sample = Sample(0, 0, frame, [("watermark", (20, 20, 101, 100))])
        m = np.zeros((110, 140), "uint8")
        m[24:85, 24:85] = 255
        self.assertIsNone(borrow(None, m, (0, 0, 140, 110), [sample], None))

    @unittest.skipUnless(os.getenv("VCUT_TEST_REPAIR") == "1", "local model")
    def test_lama_mask_normalization(self):
        sample = np.full((112, 190, 3), 94, "uint8")
        sample[30:70, 68:100] = 255
        mask = np.zeros(sample.shape[:2], "uint8")
        mask[25:75, 60:110] = 255
        w = Restorer(Path.home() / ".local/share/vcut/repair/big-lama.pt", "lama")
        fixed = w.paint(sample, mask)
        self.assertLess(abs(fixed[40:60, 70:90].astype(float) - 94).mean(), 20)
        np.testing.assert_array_equal(fixed[mask == 0], sample[mask == 0])


class BoundaryTest(unittest.TestCase):
    def test_cut_keeps_matching_text_on_its_own_side(self):
        from repair_video import Anchor, signature

        cfg = {"Start": 0, "End": 0, "SampleFPS": 4, "ROI": None}
        tr = Timeline(cfg, {})
        img = np.random.default_rng(42).integers(0, 255, (50, 160), dtype="uint8")
        tr.times = [0, 0.04, 0.08, 0.12]
        tr.cuts = {0, 2}
        tr.keys = [0.04]
        tr.anchors = [
            Anchor(0.04, "subtitles", (0, 0, 160, 50), signature(img), "字幕")
        ]
        tr.index_shots()
        self.assertTrue(tr.regions(0, img))
        self.assertFalse(tr.regions(2, img))

    def test_directional_references(self):
        from unittest.mock import patch

        from repair_video import window

        tr = Timeline(
            {"Start": 0, "End": 0, "SampleFPS": 4, "ROI": None, "Method": "auto"},
            {"width": 1280, "height": 720},
        )
        tr.times = [i / 25 for i in range(10)]
        samples = [
            Sample(i, 0 if i < 5 else 1, None, [], True, False) for i in range(10)
        ]
        with patch("repair_video.sequence", side_effect=lambda _: iter(samples)):
            rows = list(window(tr))
        for j in [0, 4, 5, 9]:
            s, refs = rows[j]
            self.assertTrue(refs)
            self.assertTrue(all(r.shot == s.shot for r in refs))
            self.assertTrue(all((r.n > j) == (j in (0, 5)) for r in refs))

    def test_reject_bad_flow(self):
        from repair_video import flow_patch, uncertain_context

        im = np.full((120, 230, 3), 97, np.uint8)
        mask = np.zeros(im.shape[:2], np.uint8)
        mask[45:76, 50:150] = 255
        zero = np.zeros_like(mask)
        flow = np.zeros((*mask.shape, 2), "f")
        self.assertIsNotNone(flow_patch(im, im, mask, zero, flow, flow))
        self.assertIsNone(flow_patch(im, im, mask, zero, flow, flow + 5))
        self.assertIsNone(flow_patch(im, im, mask, mask, flow, flow))
        self.assertIsNone(flow_patch(im, im, mask, zero, flow + 120, flow - 120))
        other = im.copy()
        other[37:45, 60:80] = 230
        self.assertTrue(uncertain_context(im, other, mask))
        self.assertFalse(uncertain_context(im, im, mask))

    def test_stationary_text_and_fast_motion(self):
        from repair_video import text_mask

        frame = np.full((72, 245), 64, np.uint8)
        for thick, col in [(11, 6), (2, 230)]:
            cv.putText(
                frame, "test", (38, 50), cv.FONT_HERSHEY_SIMPLEX, 1.5, col, thick
            )
        m = text_mask(frame, "subtitles")
        self.assertTrue(np.all(m[frame == 6]))
        self.assertFalse(m[:, 2].any())

    @unittest.skipUnless(os.getenv("VCUT_TEST_RAFT") == "1", "local RAFT")
    def test_real_flow(self):
        from repair_video import DenseFlow

        model = DenseFlow(Path.home() / ".local/share/vcut/repair/raft-small.pth")
        a = np.random.default_rng(4).integers(0, 255, (160, 224, 3), dtype=np.uint8)
        b = np.roll(a, 4, axis=1)
        f, r = model.predict(a, b)
        self.assertLess(abs(np.median(f[30:-30, 30:-30, 0]) - 4), 1)
        self.assertLess(abs(np.median(r[30:-30, 30:-30, 0]) + 4), 1)


class MotionGuardTest(unittest.TestCase):
    def test_short_shot_and_caption_transition(self):
        from unittest.mock import patch

        from repair_video import window

        tr = Timeline(
            {"Start": 0, "End": 0, "ROI": None, "SampleFPS": 4, "Method": "auto"},
            {"width": 720, "height": 1280},
        )
        tr.times = [i / 60 for i in range(14)]
        frames = [
            Sample(
                i,
                int(i >= 13),
                None,
                [] if i < 5 or i >= 10 else [("subtitles", (8, 9, 80, 40))],
            )
            for i in range(14)
        ]
        with patch("repair_video.sequence", side_effect=lambda _: iter(frames)):
            rows = list(window(tr))
        self.assertTrue({4, 10}.issubset({r.n for r in rows[6][1]}))
        self.assertFalse(rows[13][1])
        tr.cfg["Flow"] = "off"
        with patch("repair_video.sequence", side_effect=lambda _: iter(frames)):
            self.assertTrue(all(not refs for _, refs in window(tr)))

    def test_no_cache_across_edits(self):
        class Pixels:
            def read(self, frame, box):
                return frame

        m = np.zeros((90, 180), "uint8")
        m[45:70, 30:130] = 255
        worker = Restorer(Path("unused"), "auto", "classic")
        a = np.full((*m.shape, 3), 70, "uint8")
        for i in range(4):
            worker.fix(
                Sample(i, int(i > 1), a, [], False, i == 3),
                (0, 0, 180, 90),
                m,
                [],
                Pixels(),
            )
        self.assertEqual(worker.counts["reuse"], 1)
        self.assertEqual(worker.counts["spatial"], 3)


class FeatherTest(unittest.TestCase):
    def test_subtitle_ink_and_outer_margin(self):
        from repair_video import soften_join

        m = np.zeros((90, 160), np.uint8)
        m[12:70, 20:145] = 255
        source = np.full((*m.shape, 3), 80, np.uint8)
        fill = np.full_like(source, 96)
        source[14, 40] = 255
        source[15, 45] = 0
        source[9, 25] = 0
        result = soften_join(source, fill, m, 7)
        np.testing.assert_array_equal(result[m == 0], source[m == 0])
        self.assertEqual(result[14, 40, 0], 96)
        self.assertEqual(result[15, 45, 0], 96)
        self.assertEqual(result[42, 60, 0], 96)
        transition = result[12:21, 61, 0].astype(int)
        self.assertTrue(np.all(np.diff(transition) >= 0))
        self.assertLess(transition[0], 82)
        self.assertGreater(len(np.unique(transition)), 5)

    def test_pan_past_fixed_caption(self):
        from repair_video import crop, exposed_pan

        class Pixels:
            def read(self, frame, area):
                return frame.image[crop(area)]

        class Frame:
            height, width = 500, 480

        clean = np.random.default_rng(22).integers(
            0, 255, (500, 480, 3), dtype=np.uint8
        )
        region = (180, 226, 304, 262)
        box = (110, 160, 374, 328)
        im = clean[crop(box)].copy()
        m = np.zeros(im.shape[:2], np.uint8)
        m[66:102, 70:194] = 255
        im[m > 0] = 255
        for dy in [-98, 98]:
            f = Frame()
            f.image = np.roll(clean, dy, axis=0)
            f.image[crop(region)] = 255
            sample = Sample(1, 0, f, [("subtitles", region)])
            result = exposed_pan(im, m, box, [sample], Pixels())
            self.assertIsNotNone(result)
            np.testing.assert_array_equal(result[1][m > 0], clean[crop(box)][m > 0])
            sample.regions.append(("watermark", (180, 226 + dy, 304, 262 + dy)))
            self.assertIsNone(exposed_pan(im, m, box, [sample], Pixels()))


class ComplexCaptionTest(unittest.TestCase):
    def test_two_rows_with_overlapping_ocr_bounds(self):
        from repair_video import Anchor, signature

        im = np.random.default_rng(43).integers(0, 255, (140, 240), dtype=np.uint8)
        tr = Timeline({"Start": 0, "End": 0, "SampleFPS": 4, "ROI": None}, {})
        tr.times = [0]
        tr.cuts = {0}
        tr.keys = [0, 0, 0]
        tr.anchors = [
            Anchor(0, "subtitles", box, signature(im[y:b, x:r]), "line")
            for box in [(76, 75, 139, 99), (30, 95, 208, 130), (31, 96, 209, 131)]
            for x, y, r, b in [box]
        ]
        tr.index_shots()
        self.assertEqual(len(tr.regions(0, im)), 2)

    def test_recover_centered_line(self):
        from unittest.mock import Mock

        scan = Mock(
            side_effect=[
                [
                    {
                        "text": "partial",
                        "box": [0.48, 0.92, 0.14, 0.06],
                        "confidence": 0.95,
                    }
                ],
                [
                    {
                        "text": "whole",
                        "box": [0.36, 0.64, 0.28, 0.26],
                        "confidence": 0.94,
                    }
                ],
            ]
        )
        hits = detect(scan, np.zeros((540, 960), np.uint8), "subtitles", [])
        self.assertEqual([hit[2] for hit in hits], ["whole"])
        self.assertAlmostEqual(hits[0][1][1], 497, delta=2)

    def test_background_does_not_extend_caption(self):
        from repair_video import signature

        back = np.tile(np.arange(240, dtype=np.uint8), (48, 1))
        one = back.copy()
        cv.putText(one, "SUBTITLE", (18, 34), 0, 1.1, 240, 2)
        score = cv.matchTemplate(signature(back), signature(one), cv.TM_CCOEFF_NORMED)
        self.assertLess(score.item(), 0.58)

    def test_thick_outline_needs_wider_mask(self):
        from repair_video import caption_mask

        g = np.full((108, 256), 120, np.uint8)
        for thick, ink in [(15, 16), (2, 235)]:
            cv.putText(g, "SUBTITLE", (20, 73), 0, 1.4, ink, thick)
        box = (15, 36, 225, 81)
        self.assertIsNone(caption_mask(g, box))
        m = regions_mask(
            g, [("subtitles", box)], {"Mask": "text", "ROI": None, "Protect": None}
        )
        self.assertTrue(m[g == 16].all())
        g[g == 16] = 85
        narrow = caption_mask(g, box)
        self.assertIsNotNone(narrow)
        self.assertLess(np.count_nonzero(narrow), np.count_nonzero(m))

    def test_static_noise_and_moving_edges(self):
        from repair_video import steady_detail

        m = np.zeros((150, 300), np.uint8)
        m[55:95, 30:270] = 255
        prev = np.full((*m.shape, 3), 100, np.uint8)
        now = prev.copy()
        now[:, 155:] = 180
        estimate = np.full_like(now, 109)
        out, used = steady_detail(now, estimate, m, prev, prev, m)
        self.assertTrue(used)
        self.assertLess(out[70, 60, 0], 109)
        np.testing.assert_array_equal(out[:, 190:], estimate[:, 190:])
        np.testing.assert_array_equal(out[m == 0], estimate[m == 0])
        self.assertFalse(
            steady_detail(now, estimate, m, prev, prev, np.roll(m, 35, 0))[1]
        )
        estimate[:] = 184
        self.assertFalse(steady_detail(now, estimate, m, prev, prev, m)[1])

    def test_extend_partial_only_with_visible_strokes(self):
        from repair_video import Anchor, crop, signature

        # Two adjacent recognitions of one line. The second misses its left end.
        im = np.random.default_rng(7).integers(15, 235, (120, 320), dtype=np.uint8)
        tr = Timeline({"Start": 0, "End": 0, "SampleFPS": 4, "ROI": None}, {})
        tr.times = [0, 0.25]
        tr.cuts = {0}
        tr.keys = [0, 0.25]
        wide, part = (40, 70, 280, 108), (84, 70, 280, 108)
        tr.anchors = [
            Anchor(t, "subtitles", box, signature(im[crop(box)]), "line")
            for t, box in zip(tr.keys, [wide, part])
        ]
        tr.index_shots()
        self.assertEqual(tr.regions(1, im), [("subtitles", wide)])
        im[:, :84] = 96
        self.assertEqual(tr.regions(1, im), [("subtitles", part)])
