"""Offline regressions for the animation clock and MP4 delivery. No models required."""
import base64
import io
from pathlib import Path
import subprocess
import tempfile
import unittest

from PIL import Image

from animate_video import convert_webp, render


class ClockTest(unittest.TestCase):
    def samples(self, seconds, fps, blink):
        plan = dict(frames=seconds*fps, fps=fps, seconds=seconds, motion=dict(blink=blink))
        buf = io.BytesIO()
        Image.new("RGB", (1, 1)).save(buf, "PNG")
        png = base64.b64encode(buf.getvalue())
        calls = []

        class Page:
            def evaluate(self, script, args):
                calls.append(args)
                return png

        self.assertEqual(len(list(render(Page(), plan))), seconds*fps)
        return calls

    def test_speed_independent_of_duration_and_fps(self):
        baseline = self.samples(5, 10, 0)
        self.assertEqual(self.samples(1, 10, 0), baseline[:10])
        self.assertEqual(self.samples(10, 20, 0)[:100:2], baseline)
        self.assertEqual(self.samples(30, 2, 0)[-1][0], 29.5)

    def test_round_blinks_for_whole_clip(self):
        for seconds, bpm, expected in [(1, 1, 0), (5, 0, 0), (5, 14, 1), (5, 30, 3), (30, 30, 15)]:
            active = [b > 0 for _, b in self.samples(seconds, 20, bpm)]
            self.assertEqual(sum(now and not prev for prev, now in zip(active[-1:]+active, active)), expected)


class WebPTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.src = Path(folder.name)/"旧 动图.webp"
        self.dst = self.src.with_suffix(".mp4")
        self.frames = [Image.new("RGB", (17, 15), c) for c in ("red", "lime", "blue")]

    def convert(self, durations, lossless=False):
        self.frames[0].save(self.src, save_all=True, append_images=self.frames[1:],
                            duration=durations, lossless=True)
        return convert_webp(dict(input=self.src, lossless=lossless), self.dst)

    def test_rgb_roundtrip(self):
        result = self.convert([50]*3, True)
        self.assertEqual((result["fps"], result["verifiedFrames"]), (20, 3))
        rgb = subprocess.check_output(["ffmpeg", "-v", "error", "-i", str(self.dst),
                                       "-pix_fmt", "rgb24", "-f", "rawvideo", "-"])
        self.assertEqual(rgb, b"".join(frame.tobytes() for frame in self.frames))

    def test_odd_edges_and_rounded_frame_delays(self):
        result = self.convert([33, 34, 33])
        self.assertEqual((result["width"], result["height"], result["pixelFormat"]), (18, 16, "yuv420p"))
        self.assertEqual((result["fps"], result["verifiedFrames"]), (30, 3))

    def test_reject_variable_timing(self):
        with self.assertRaisesRegex(ValueError, "恒定帧率"):
            self.convert([49, 52, 49])
