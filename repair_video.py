"""Local, shot-bounded subtitle and corner mark repair for VCut."""

import bisect
import hashlib
import io
import json
import re
import subprocess as sp
import sys
from collections import Counter, deque
from contextlib import contextmanager
from dataclasses import dataclass
from fractions import Fraction
from pathlib import Path

import av
import cv2 as cv
import numpy as np

cv.setNumThreads(1)
ROOT = Path(__file__).resolve().parent


def probe(path):
    return json.loads(
        sp.check_output(
            [
                "ffprobe",
                "-v",
                "error",
                "-protocol_whitelist",
                "file",
                "-show_streams",
                "-of",
                "json",
                str(path),
            ]
        )
    )["streams"]


def check_stream(meta, cfg):
    videos = [
        v
        for v in meta
        if v["codec_type"] == "video" and not v["disposition"]["attached_pic"]
    ]
    if len(videos) != 1:
        raise ValueError("需要一条主视频流")
    v = videos[0]
    w, h = v["width"], v["height"]
    if (
        w % 2
        or h % 2
        or v.get("pix_fmt") not in ("yuv420p", "yuv420p10le")
        or v.get("color_transfer") in ("smpte2084", "arib-std-b67")
        or v.get("color_space") not in (None, "bt709", "bt470bg", "smpte170m")
        or any(r.get("rotation") for r in v.get("side_data_list", []))
        or v.get("field_order") not in ("progressive", "unknown", None)
    ):
        raise ValueError("需要未旋转的偶数尺寸逐行 SDR yuv420p 或 yuv420p10le")
    for name in ("ROI", "Protect"):
        if cfg[name]:
            x, y, r, b = cfg[name]
            if x + r > w or y + b > h:
                raise ValueError(f"{name} 超出画面")
    return v


def frames(path, idx):
    with av.open(path, options={"protocol_whitelist": "file"}) as container:
        stream = container.streams[idx]
        for f in container.decode(stream):
            if f.pts is None:
                raise ValueError("缺少视频时间戳")
            yield f


def planes(f):
    dtype = np.uint16 if f.format.name == "yuv420p10le" else np.uint8
    return [
        np.frombuffer(p, dtype).reshape(p.height, -1)[:, : p.width] for p in f.planes
    ]


def gray(f):
    y = planes(f)[0]
    return y if y.dtype == np.uint8 else (y >> 2).astype(np.uint8)


def rect(x, y, r, b, w, h):
    return (
        max(0, int(x)),
        max(0, int(y)),
        min(w, int(np.ceil(r))),
        min(h, int(np.ceil(b))),
    )


def expand(box, margin, w, h):
    x, y, r, b = box
    return rect(x - margin, y - margin, r + margin, b + margin, w, h)


def crop(box):
    x, y, r, b = box
    return np.s_[y:b, x:r]


def inside(x, y, w, h):
    return x, y, x + w, y + h


def overlap(a, b):
    return a[0] < b[2] and b[0] < a[2] and a[1] < b[3] and b[1] < a[3]


def union(a, b):
    return min(a[0], b[0]), min(a[1], b[1]), max(a[2], b[2]), max(a[3], b[3])


def merge(boxes, margin=0):
    out = []
    for a in boxes:
        for b in out[:]:
            if overlap((a[0] - margin, a[1] - margin, a[2] + margin, a[3] + margin), b):
                a = union(a, b)
                out.remove(b)
        out.append(a)
    return sorted(out)


def classify(rows, w, h, target):
    captions, marks = [], {}
    for hit in rows:
        x, y, tw, th = hit["box"]
        text = hit["text"].strip()
        mid = x + tw / 2
        if (
            not text
            or re.search(
                r"AI.{0,3}(生成|创作|制作)|人工智能生成|AI.generated",
                text,
                re.IGNORECASE,
            )
            or th <= 0
            or tw <= 0
        ):
            continue
        box = rect(x * w, y * h, (x + tw) * w, (y + th) * h, w, h)
        corner = (x + tw < 0.48 or x > 0.52) and (y + th < 0.23 or y > 0.78)
        if corner and (x < 0.145 or x + tw > 0.855 or "抖音" in text) and th < 0.14:
            if target != "subtitles":
                marks.setdefault((mid > 0.5, y > 0.5), []).append((box, text))
        elif (
            target != "watermark"
            and 0.58 < y + th / 2 < 0.99
            and abs(mid - 0.5) < 0.19
            and th < 0.14
            and tw < 0.97
            and hit["confidence"] >= 0.2
            and not re.search("抖音号|抖音搜索|更多创作者", text)
        ):
            captions.append((box, text))
    result = []
    for b, t in captions:
        result.append(("subtitles", b, t))
    for (right, bottom), group in marks.items():
        box = group[0][0]
        for b, t in group:
            box = union(box, b)
        line = " ".join(t for _, t in group)
        # The musical note and search glyph can be separate from the OCR text.
        if "抖音" in line:
            x, y, r, b = box
            box = rect(
                min(x, w * 0.60 if right else w * 0.016),
                min(y, h * 0.865 if bottom else h * 0.009),
                max(r, w * 0.985 if right else w * 0.39),
                max(b, h * 0.99 if bottom else h * 0.13),
                w,
                h,
            )
        if box[2] - box[0] < 0.5 * w and box[3] - box[1] < 0.25 * h:
            result.append(("watermark", box, line))
    return result


@contextmanager
def vision(enabled):
    if not enabled:
        yield None
        return
    with sp.Popen(
        ["swift", str(ROOT / "scan.swift")], stdin=sp.PIPE, stdout=sp.PIPE
    ) as proc:

        def scan(img):
            scale = min(1, 1920 / max(img.shape))
            if scale < 1:
                img = cv.resize(
                    img, None, fx=scale, fy=scale, interpolation=cv.INTER_AREA
                )
            ok, buf = cv.imencode(".bmp", cv.cvtColor(img, cv.COLOR_GRAY2BGR))
            if not ok:
                raise ValueError("OCR 画面转换失败")
            proc.stdin.write(buf)
            proc.stdin.flush()
            row = proc.stdout.readline()
            if not row:
                raise ValueError("本机 Vision OCR 中断")
            return json.loads(row)

        try:
            yield scan
        finally:
            proc.stdin.close()
            if proc.wait():
                raise ValueError("Vision OCR 未完成")


def same_row(a, b):
    # OCR rectangles of two stacked subtitle rows may overlap at their edges.
    return overlap(a, b) and min(a[3], b[3]) - max(a[1], b[1]) > 0.5 * min(
        a[3] - a[1], b[3] - b[1]
    )


def detect(scan, img, target, protected):
    h, w = img.shape
    rows = scan(img)
    for row in rows:
        if re.search(
            "AI.{0,3}(生成|制作|创作)|人工智能生成", row["text"], re.IGNORECASE
        ):
            x, y, r, b = row["box"]
            protected.append(rect(x * w, y * h, (x + r) * w, (y + b) * h, w, h))
    if any(re.search("抖音搜索|更多创作者", r["text"]) for r in rows):
        return []
    hits = classify(rows, w, h, target)
    if target == "watermark":
        return hits
    lines = [b for k, b, _ in hits if k == "subtitles"]
    # A high-contrast second pass can recover small white strokes on bright scenery.
    small = w >= h and h < 850
    partial = any(abs((left + r) / 2 - w / 2) > 0.025 * w for left, _, r, _ in lines)
    if not lines or small and partial:
        y = h - round(h * 2 / 9) if small else int(h * (0.82 if w >= h else 0.64))
        strip = img[y:]
        if small:
            smooth = cv.GaussianBlur(strip, (0, 0), 3)
            strip = cv.addWeighted(strip, 3, smooth, -3, 110)
            strip = cv.resize(strip, None, fx=1.5, fy=1.5)
        for row in scan(strip):
            a, b, c, d = row["box"]
            row["box"] = [a, (b * (h - y) + y) / h, c, d * (h - y) / h]
            for _, box, text in classify([row], w, h, "subtitles"):
                if lines and not any(
                    same_row(box, old)
                    and box[2] - box[0] > 1.12 * (old[2] - old[0])
                    and abs(box[2] + box[0] - w) < 0.05 * w
                    for old in lines
                ):
                    continue
                hits = [
                    t
                    for t in hits
                    if not (
                        t[0] == "subtitles"
                        and same_row(t[1], box)
                        and t[1][2] - t[1][0] < box[2] - box[0]
                    )
                ]
                hits.insert(0, ("subtitles", box, text))
    return hits


def signature(p, kind="subtitles"):
    # Remove slow illumination changes. Texture alone must not hold a vanished caption.
    if kind == "subtitles":
        scaled = cv.resize(p, (144, 28), interpolation=cv.INTER_AREA)
        low = cv.GaussianBlur(scaled, (0, 0), 1.6)
        return cv.addWeighted(scaled, 1, low, -1, 128)

    return cv.resize(p, (72, 20), interpolation=cv.INTER_AREA)


def cut(a, b):
    if a is None:
        return True
    delta = cv.absdiff(a, b)
    return delta.mean() > 22 or (
        (delta > 33).mean() > 0.13
        and cv.matchTemplate(a, b, cv.TM_CCOEFF_NORMED)[0, 0] < 0.76
    )


@dataclass
class Anchor:
    time: float
    kind: str
    box: tuple
    template: np.ndarray
    text: str
    work: tuple = ()


class Timeline:
    def __init__(self, cfg, v):
        self.cfg, self.v = cfg, v
        self.times, self.cuts, self.anchors, self.sampled = [], [], [], 0
        self.period = 1 / cfg["SampleFPS"]
        self.motion = set()
        self.manual = inside(*cfg["ROI"]) if cfg["ROI"] else None

    def selected(self, time):
        return self.cfg["Start"] <= time and (
            not self.cfg["End"] or time < self.cfg["End"]
        )

    def analyze(self):
        cfg, v = self.cfg, self.v
        protected = []
        prev = None
        chroma = None
        forced = set(cfg.get("Cuts") or [])
        due = cfg["Start"]
        pending = None
        with vision(not self.manual) as scan:

            def sample(t, img):
                self.sampled += 1
                for kind, box, text in detect(scan, img, cfg["Target"], protected):
                    if box[2] > box[0] and box[3] > box[1]:
                        self.anchors.append(
                            Anchor(t, kind, box, signature(img[crop(box)], kind), text)
                        )

            for i, f in enumerate(frames(cfg["Source"], v["index"])):
                if (
                    f.width != v["width"]
                    or f.height != v["height"]
                    or f.format.name != v["pix_fmt"]
                ):
                    raise ValueError("不支持中途改变尺寸或格式")
                if not i:
                    self.origin = f.pts * f.time_base
                t = float(f.pts * f.time_base - self.origin)
                if i and t <= self.times[-1]:
                    raise ValueError("源视频 PTS 不递增")
                self.times.append(t)
                img = gray(f)
                thumb = cv.resize(img, (96, 54), interpolation=cv.INTER_AREA)
                uv = np.stack(
                    [
                        cv.resize(a, (24, 14), interpolation=cv.INTER_AREA)
                        for a in planes(f)[1:]
                    ]
                ).astype("f")
                if f.format.name == "yuv420p10le":
                    uv /= 4
                boundary = (
                    i in forced
                    or cut(prev, thumb)
                    or chroma is not None
                    and np.abs(uv - chroma).mean() > 16
                )
                if (
                    prev is not None
                    and not boundary
                    and np.percentile(cv.absdiff(prev, thumb), 90) > 30
                ):
                    self.motion.update((i - 1, i))
                chroma = uv
                if boundary:
                    self.cuts.append(i)
                prev = thumb
                if self.manual or not self.selected(t):
                    continue
                if boundary and pending:
                    sample(*pending)
                    pending = None
                if t + 1e-6 < due and not boundary:
                    pending = (t, img)
                    continue
                due = t + self.period - 0.001
                sample(t, img)
                pending = None
            if pending:
                sample(*pending)
        if forced and max(forced) >= len(self.times):
            raise ValueError("人工切点超出帧数")
        if not any(self.selected(t) for t in self.times):
            raise ValueError("没有选中视频帧")
        blocks = merge(protected)
        self.anchors = [
            a for a in self.anchors if not any(overlap(a.box, b) for b in blocks)
        ]
        self.keys = [a.time for a in self.anchors]
        self.cuts = set(self.cuts)
        self.index_shots()

    def index_shots(self):
        self.boundaries = sorted(self.cuts) + [len(self.times)]
        self.anchor_shots = [
            bisect.bisect_right(self.boundaries, bisect.bisect_left(self.times, t)) - 1
            for t in self.keys
        ]
        # Stabilize small OCR jitter only for geometrically similar runs inside one shot.
        groups = []
        for a, shot in zip(self.anchors, self.anchor_shots):
            groups = [
                g
                for g in groups
                if g[0] == shot and a.time - g[1][-1].time <= 2 * self.period + 0.02
            ]
            for _, group in groups:
                old = group[0]
                tol = max(4, min(10, 0.2 * (old.box[3] - old.box[1])))
                if (
                    a.kind == old.kind
                    and max(abs(u - v) for u, v in zip(a.box, old.box)) <= tol
                ):
                    group.append(a)
                    break
            else:
                group = [a]
                groups.append((shot, group))
            if len(group) > 1:
                joint = union(group[-2].work or group[-2].box, a.box)
                if not group[-2].work or joint != group[-2].work:
                    for item in group:
                        item.work = joint
                a.work = joint

    def regions(self, i, img):
        t = self.times[i]
        if not self.selected(t):
            return []
        if self.manual:
            return [(self.cfg["Target"], self.manual)]
        extension = self.period * 1.65 + 0.04
        choices = []
        shot = bisect.bisect_right(self.boundaries, i) - 1
        for k in range(
            bisect.bisect_left(self.keys, t - extension),
            bisect.bisect_right(self.keys, t + extension),
        ):
            if self.anchor_shots[k] != shot:
                continue
            anchor = self.anchors[k]
            key = signature(img[crop(anchor.box)], anchor.kind)
            score = float(
                cv.matchTemplate(key, anchor.template, cv.TM_CCOEFF_NORMED)[0, 0]
            )
            delta = abs(t - anchor.time)
            if (
                score < (0.46 if anchor.kind == "watermark" else 0.58)
                and delta > 0.0001
            ):
                continue
            choices.append(
                (
                    score - 0.20 * delta / self.period,
                    anchor.kind,
                    anchor.work or anchor.box,
                    key,
                    anchor,
                )
            )
        # Recover missed observations on intricate backgrounds only with strong,
        # nonconstant lettering in this shot. Never use this for a watermark.
        if not any(c[1] == "subtitles" for c in choices) and extension < 1.5:
            best = None
            for k in range(
                bisect.bisect_left(self.keys, t - 1.5),
                bisect.bisect_right(self.keys, t + 1.5),
            ):
                a = self.anchors[k]
                if (
                    self.anchor_shots[k] != shot
                    or a.kind != "subtitles"
                    or abs(t - a.time) <= extension
                    or a.template.std() < 8
                ):
                    continue
                key = signature(img[crop(a.box)])
                score = float(
                    cv.matchTemplate(key, a.template, cv.TM_CCOEFF_NORMED)[0, 0]
                )
                if score >= 0.85 and (best is None or score > best[0]):
                    best = (score, a.kind, a.work or a.box, key, a)
            if best:
                choices.append(best)
        out = []
        # If one OCR result missed the start or end, only extend it when the
        # extra characters themselves are still visible in this exact frame.
        for _, kind, box, key, anchor in sorted(
            choices, key=lambda item: item[0], reverse=True
        ):
            if kind == "subtitles":
                for _, candidate, larger, current, ref in choices:
                    if candidate != kind or not same_row(box, larger):
                        continue
                    left, _, right, _ = ref.box
                    width = right - left
                    if (
                        width <= 1.04 * (box[2] - box[0])
                        or abs(left + right - img.shape[1]) > 0.05 * img.shape[1]
                    ):
                        continue
                    if not (
                        left <= box[0] + width * 0.04 and right >= box[2] - width * 0.04
                    ):
                        continue
                    before = round((box[0] - left) / width * current.shape[1])
                    after = round((right - box[2]) / width * current.shape[1])
                    extra = [
                        part
                        for length, part in (
                            (before, slice(None, before)),
                            (after, slice(-after, None)),
                        )
                        if length >= 6
                    ]
                    if extra and all(
                        ref.template[:, part].std() > 8
                        and cv.matchTemplate(
                            current[:, part], ref.template[:, part], cv.TM_CCOEFF_NORMED
                        )[0, 0]
                        > 0.72
                        for part in extra
                    ):
                        box = larger
            if not any(
                overlap(box, b)
                and (kind != "subtitles" or k != kind or same_row(box, b))
                for k, b in out
            ):
                out.append((kind, box))
        return out

    def report(self):
        spans = []
        active = []
        for a in self.anchors:
            active = [s for s in active if a.time - s["last"] <= 2 * self.period + 0.05]
            for s in reversed(active):
                if a.kind == s["kind"] and overlap(a.box, s["xyxy"]):
                    s["last"] = round(a.time, 4)
                    s["xyxy"] = union(a.box, s["xyxy"])
                    break
            else:
                spans.append(
                    {
                        "first": round(a.time, 4),
                        "last": round(a.time, 4),
                        "kind": a.kind,
                        "xyxy": a.box,
                    }
                )
                active.append(spans[-1])
        return {
            "frames": len(self.times),
            "shots": len(self.cuts),
            "cutFrames": self.boundaries[1:-1][:100],
            "samples": self.sampled,
            "ranges": spans[:100],
            "totalRanges": len(spans),
        }


def dilate(mask, n):
    return cv.dilate(mask, cv.getStructuringElement(cv.MORPH_ELLIPSE, (2 * n + 1,) * 2))


def text_mask(img, kind):
    # Pick the dominant stroke polarity, then include outlines and coding halos.
    h, w = img.shape
    size = max(2, min(h // (5 if kind == "watermark" else 2), w // 3))
    k = max(3, min(39, size // 2 * 2 + 1))
    low = cv.erode(img, np.ones((k, k), np.uint8))
    high = cv.dilate(img, np.ones((k, k), np.uint8))
    bright = (img >= max(158, np.percentile(img, 96) - 30)) & (img - low > 34)
    dark = (img <= min(85, np.percentile(img, 4) + 24)) & (high - img > 45)
    if bright.mean() > 0.004:
        strokes = bright
    elif dark.mean() > 0.003:
        strokes = dark
    else:
        strokes = (high - low > 22) & (
            cv.absdiff(img, cv.GaussianBlur(img, (0, 0), 2)) > 10
        )
    radius = max(5, min(20, round(size * 0.26) + (4 if kind == "watermark" else 2)))
    m = dilate(strokes.astype("uint8") * 255, radius)
    m = cv.morphologyEx(m, cv.MORPH_CLOSE, np.ones((radius + 1, radius + 1), np.uint8))
    if kind == "subtitles":
        # Complete the outline of dense text. Keep spaces between separate runs.
        for contour in cv.findContours(m, cv.RETR_EXTERNAL, cv.CHAIN_APPROX_SIMPLE)[0]:
            x, y, w, h = cv.boundingRect(contour)
            if w > 1.7 * h and cv.contourArea(contour) > 0.78 * w * h:
                m[y : y + h, x : x + w] = 255
    return m


def caption_mask(img, box):
    # Work from the bright stroke cores. A tight halo leaves context below low subtitles.
    x, y, r, b = box
    h = b - y
    if h < 13 or r - x < 2 * h:
        return None
    ink = img[y:b, x:r]
    k = max(5, min(31, round(h * 0.27) | 1))
    contrast = cv.morphologyEx(ink, cv.MORPH_TOPHAT, np.ones((k, k), np.uint8))
    bright = (ink >= max(170, np.percentile(ink, 96) - 38)) & (contrast > 28)
    occupied = np.any(bright, axis=0)
    if bright.mean() < 0.045 or occupied.mean() < 0.56:
        return None
    # A wide dark outline is still part of the subtitle. Do not feed it to LaMa.
    distance = cv.distanceTransform((~bright).astype("uint8"), cv.DIST_L2, 5)
    probe = max(5, min(10, round(0.115 * h)))
    near = ink[(distance > 1.5) & (distance <= 3)]
    far = ink[(distance > probe - 1) & (distance <= probe)]
    if (
        len(near) > 10
        and len(far) > 10
        and (near < 29).mean() > 0.65
        and (far < 60).mean() > 0.68
    ):
        return None
    # Trim sparse rows outside the continuous run of strokes, not the descenders.
    density = bright.mean(1)
    rows = np.flatnonzero(density >= max(0.09, 0.55 * np.percentile(density, 80)))
    if len(rows) and rows[-1] - rows[0] >= 0.44 * h:
        margin = max(2, h // 16)
        bright[: max(0, rows[0] - margin)] = False
        bright[rows[-1] + margin + 1 :] = False
    m = np.zeros_like(img)
    m[y:b, x:r] = bright.astype("uint8") * 255
    radius = max(5, min(16, round(h * 0.17)))
    return cv.morphologyEx(dilate(m, radius), cv.MORPH_CLOSE, np.ones((5, 5), np.uint8))


def regions_mask(img, regions, cfg):
    h, w = img.shape
    out = np.zeros_like(img)
    for kind, box in regions:
        pad = 0 if cfg["ROI"] else max(5, min(22, round((box[3] - box[1]) * 0.17)))
        if not cfg["ROI"] and kind == "subtitles":
            pad = max(pad, 10)
        area = crop(expand(box, pad, w, h))
        if cfg["Mask"] == "box":
            out[area] = 255
        else:
            local = None
            if kind == "subtitles" and not cfg["ROI"]:
                ay, ax = area
                x, y, r, b = box
                local = caption_mask(
                    img[area], (x - ax.start, y - ay.start, r - ax.start, b - ay.start)
                )
            if local is None:
                local = text_mask(img[area], kind)
                if kind == "subtitles":
                    local = dilate(local, 3)
            out[area] = np.maximum(out[area], local)
    if cfg["Protect"]:
        out[crop(inside(*cfg["Protect"]))] = 0
    return out


def patches(mask):
    h, w = mask.shape
    boxes = [
        inside(*cv.boundingRect(c))
        for c in cv.findContours(mask, cv.RETR_EXTERNAL, cv.CHAIN_APPROX_SIMPLE)[0]
    ]
    for b in merge(boxes, 48):
        x, y, r, bottom = expand(b, 64, w, h)
        yield x // 2 * 2, y // 2 * 2, (r + 1) // 2 * 2, (bottom + 1) // 2 * 2


def yuv_patch(f, box):
    x, y, r, b = box
    yst = crop(box)
    cst = crop((x // 2, y // 2, r // 2, b // 2))
    yy, u, v = planes(f)
    return yy[yst], u[cst], v[cst]


class PixelSpace:
    def __init__(self, v):
        self.factor = 4 if v["pix_fmt"] == "yuv420p10le" else 1
        self.limited = v.get("color_range") != "pc"
        self.kr, self.kb = (
            (0.2126, 0.0722) if v.get("color_space") == "bt709" else (0.299, 0.114)
        )
        self.kg = 1 - self.kr - self.kb

    def read(self, f, box):
        y, u, v = yuv_patch(f, box)
        y = y.astype("f") / self.factor

        def up(c):
            a = c.astype("f") / self.factor - 128
            return cv.resize(a, y.shape[::-1]) * (255 / 224 if self.limited else 1)

        if self.limited:
            y = (y - 16) * (255 / 219)
        b = y + 2 * (1 - self.kb) * up(u)
        r = y + 2 * (1 - self.kr) * up(v)
        g = (y - self.kb * b - self.kr * r) / self.kg
        return np.clip(cv.merge((b, g, r)) + 0.5, 0, 255).astype("uint8")

    def paste(self, f, box, data, mask):
        y, u, v = yuv_patch(f, box)
        b, g, r = cv.split(data.astype("f"))
        lum = self.kb * b + self.kg * g + self.kr * r
        yy = lum * (219 / 255) + 16 if self.limited else lum
        alpha = mask.astype("f") / 255

        def write(dst, values, a):
            np.copyto(
                dst,
                np.clip(values * self.factor + 0.5, 0, 256 * self.factor - 1).astype(
                    dst.dtype
                ),
                where=a > 0,
            )

        write(y, yy, alpha)

        def down(a):
            return cv.resize(a, u.shape[::-1], interpolation=cv.INTER_AREA)

        ca = down(alpha)
        for dst, diff, k in [(u, b - lum, self.kb), (v, r - lum, self.kr)]:
            chroma = diff * (224 / 255 if self.limited else 1) / (2 * (1 - k)) + 128
            values = down(chroma * alpha) + dst.astype("f") / self.factor * (1 - ca)
            write(dst, values, ca)


def align(current, other, mask, invalid):
    """Estimate motion from clean context, with a forward/backward rejection."""
    a = cv.cvtColor(current, cv.COLOR_BGR2GRAY)
    b = cv.cvtColor(other, cv.COLOR_BGR2GRAY)
    context = dilate(mask, 25) > 0
    clean = (dilate(mask, 3) == 0) & context
    if clean.sum() < 80:
        return None

    def quality(ref, bad):
        good = clean & (bad == 0)
        valid = (mask > 0) & (bad == 0)
        if valid.sum() < 0.95 * (mask > 0).sum() or good.sum() < 0.8 * clean.sum():
            return None
        delta = cv.absdiff(current, ref)[good]
        score = delta.mean() + 0.35 * np.percentile(delta, 90)
        return (float(score), ref, valid)

    best = quality(other, invalid)
    if (
        best is not None
        and best[0] < 2.2
        and not uncertain_context(current, other, mask)
    ):
        return best
    if best and best[0] < 16 and not np.any(invalid):
        # A pan across line art often leaves too few corners for feature tracking.
        # Estimate translation only, excluding all subtitle strokes from the fit.
        try:
            score, shift = cv.findTransformECC(
                b,
                a,
                np.eye(2, 3, dtype="f"),
                cv.MOTION_TRANSLATION,
                (cv.TERM_CRITERIA_EPS | cv.TERM_CRITERIA_COUNT, 22, 0.001),
                255 - dilate(mask, 5),
                5,
            )
            if score > 0.8 and np.abs(shift[:, 2]).max() < min(a.shape) * 0.22:
                moved = cv.warpAffine(other, shift, a.shape[::-1])
                bad = cv.warpAffine(invalid, shift, a.shape[::-1], borderValue=255)
                trial = quality(moved, bad)
                if (
                    trial
                    and trial[0] < best[0]
                    and not uncertain_context(current, moved, mask)
                ):
                    best = trial
        except cv.error:
            pass
    points = cv.goodFeaturesToTrack(
        a, 180, 0.012, 5, mask=255 - dilate(mask, 5), blockSize=5
    )
    if points is None or len(points) < 5:
        return best

    def flow(a, b, p):
        return cv.calcOpticalFlowPyrLK(a, b, p, None, winSize=(19, 19), maxLevel=3)

    q, ok, _ = flow(a, b, points)
    back, rev, _ = flow(b, a, q)
    keep = (ok & rev).ravel().astype(bool) & (
        np.linalg.norm((points - back)[:, 0], axis=1) < 1.5
    )
    if keep.sum() < 5:
        return best
    mat, inliers = cv.estimateAffinePartial2D(
        q[keep], points[keep], method=cv.RANSAC, ransacReprojThreshold=2
    )
    if (
        mat is None
        or inliers.sum() < max(4, 0.6 * keep.sum())
        or not 0.85 < mat[0, 0] < 1.15
        or abs(mat[1, 0]) > 0.18
        or np.abs(mat[:, 2]).max() > 90
    ):
        return best
    ref = cv.warpAffine(other, mat, a.shape[::-1])
    bad = cv.warpAffine(invalid, mat, a.shape[::-1], borderValue=255)
    match = quality(ref, bad)
    return match if match and (not best or match[0] < best[0]) else best


@dataclass
class Sample:
    n: int
    shot: int
    frame: object
    regions: list
    edge: bool = False
    rapid: bool = False


def sequence(tr):
    shot = -1
    for i, f in enumerate(frames(tr.cfg["Source"], tr.v["index"])):
        if i in tr.cuts:
            shot += 1
        if (
            i >= len(tr.times)
            or abs(float(f.pts * f.time_base - tr.origin) - tr.times[i]) > 1e-5
        ):
            raise ValueError("两次读取时间戳不一致")
        start, end = tr.boundaries[shot : shot + 2]
        edge = min(i - start, end - i - 1) < 2
        yield Sample(i, shot, f, tr.regions(i, gray(f)), edge, i in tr.motion)


def window(tr):
    # Sparse lookahead from a separate decoder, bounded by both time and memory.
    if (
        tr.cfg["Method"] in ("lama", "spatial")
        or tr.cfg.get("Flow") == "off"
        or tr.cfg.get("Model", "").startswith("sttn-")
    ):
        for s in sequence(tr):
            yield s, []
        return
    refs = sequence(tr)
    # Never keep an unbounded burst of full-resolution frames at rapid edits.
    budget = 120 if tr.cfg.get("LowMemory") else 420
    max_refs = max(4, budget * 1024**2 // (tr.v["width"] * tr.v["height"] * 3))
    queue = deque()
    pending = None
    step = max(0.11, 6 * tr.v["width"] * tr.v["height"] * 3 / (budget * 1024**2))
    sample = next(refs, None)
    due = -1
    last = None
    for s in sequence(tr):
        now = tr.times[s.n]
        while queue and (tr.times[queue[0].n] < now - 3 or queue[0].shot < s.shot):
            queue.popleft()
        while sample and sample.shot <= s.shot and tr.times[sample.n] <= now + 3:
            t = tr.times[sample.n]
            # Keep the exact last/first visible frame at caption boundaries.
            changed = (
                pending is not None
                and pending.shot == sample.shot
                and bool(pending.regions) != bool(sample.regions)
            )
            if changed and (not queue or queue[-1].n != pending.n):
                queue.append(pending)
            if t >= due or sample.shot != last or sample.edge or changed:
                queue.append(sample)
                due = t + step
                last = sample.shot
            pending = sample
            while len(queue) > max_refs:
                if abs(queue[0].n - s.n) > abs(queue[-1].n - s.n):
                    queue.popleft()
                else:
                    queue.pop()
            sample = next(refs, None)
        yield (
            s,
            sorted(
                (
                    r
                    for r in queue
                    if r.shot == s.shot
                    and r.n != s.n
                    and (not (s.rapid or r.rapid) or abs(tr.times[r.n] - now) < 0.19)
                ),
                key=lambda r: abs(tr.times[r.n] - now),
            ),
        )


RAFT_HASH = "01064c6dba73b0fc9fc8edf772248560a00a3acfd62ac6677e9eeebad9680e27"


class DenseFlow:
    """Offline bidirectional motion. The network estimates offsets, never replacement pixels."""

    def __init__(self, path):
        import torch
        from torchvision.models.optical_flow import raft_small

        raw = path.read_bytes()
        if hashlib.sha256(raw).hexdigest() != RAFT_HASH:
            raise ValueError("RAFT-Small 权重摘要不符")
        self.device = "mps" if torch.backends.mps.is_available() else "cpu"
        self.model = raft_small(weights=None)
        self.model.load_state_dict(
            torch.load(io.BytesIO(raw), map_location="cpu", weights_only=True)
        )
        self.model = self.model.eval().to(self.device)

    def predict(self, a, b):
        import torch

        h, w = a.shape[:2]
        # Bound the correlation volume. Use the same padding for both directions.
        scale = min(1, 480 / w, 320 / h)
        sw, sh = max(1, round(w * scale)), max(1, round(h * scale))
        tw, th = max(128, (sw + 31) // 32 * 32), max(128, (sh + 31) // 32 * 32)

        def pad(x):
            resized = cv.resize(x, (sw, sh), interpolation=cv.INTER_AREA)
            return cv.copyMakeBorder(
                resized, 0, th - sh, 0, tw - sw, cv.BORDER_REPLICATE
            )

        pair = np.stack([pad(a), pad(b)])[:, :, :, ::-1].copy()
        with torch.inference_mode():
            x = (
                torch.from_numpy(pair).permute(0, 3, 1, 2).to(self.device).float()
                / 127.5
                - 1
            )
            flow = (
                self.model(x, x.flip(0), num_flow_updates=8)[-1]
                .permute(0, 2, 3, 1)
                .cpu()
                .numpy()
            )
        return [
            cv.resize(f[:sh, :sw], (w, h)) * np.float32([w / sw, h / sh]) for f in flow
        ]


def local_mean(v, radius):
    return cv.blur(v.astype("f"), (radius * 2 + 1,) * 2)


def flow_patch(base, other, mask, invalid, forward, reverse):
    """Reject occlusion, off-screen sampling, ghost strokes and local edge mismatch."""
    h, w = mask.shape
    if not np.isfinite(forward).all() or not np.isfinite(reverse).all():
        return None
    y, x = np.indices((h, w), dtype="f")
    u = x + forward[:, :, 0]
    v = y + forward[:, :, 1]

    def warp(img):
        return cv.remap(img, u, v, cv.INTER_LINEAR, borderMode=cv.BORDER_CONSTANT)

    cycle = np.linalg.norm(forward + warp(reverse), axis=2)
    valid = (
        (u >= 2)
        & (v >= 2)
        & (u < w - 2)
        & (v < h - 2)
        & (warp(dilate(invalid, 3)) == 0)
    )
    valid &= (
        (cycle < 1.6)
        & (np.abs(forward[:, :, 0]) < 0.36 * w)
        & (np.abs(forward[:, :, 1]) < 0.4 * h)
    )
    ref = warp(other)
    error = cv.absdiff(base, ref).mean(axis=2)
    rim = (dilate(mask, 16) > 0) & (mask == 0)
    reliable = rim & valid
    if (
        reliable.sum() < max(60, 0.55 * rim.sum())
        or np.percentile(error[reliable], 85) > 14
    ):
        return None
    # Trust context on both sides of a line. Inpainted texture is a guide only.
    _, _, _, height = cv.boundingRect(mask)
    r = max(10, min(80, int(0.72 * height)))
    support = local_mean(reliable, r)
    residual = local_mean(error * reliable, r) / np.maximum(support, 0.001)
    confidence = (
        valid
        & (support > 0.055)
        & (residual < 8)
        & (local_mean(error, 3) < 22)
        & (error < 45)
    )
    confidence = cv.erode(confidence.astype("uint8"), np.ones((3, 3), np.uint8))
    weight = cv.GaussianBlur(confidence.astype("f"), (9, 9), 1.5) * valid * (mask > 0)
    if weight.sum() < max(20, np.count_nonzero(mask) * 0.12):
        return None
    return ref, weight


def uncertain_context(a, b, mask):
    """Never let a small moving foreground disappear into a patch-wide mean."""
    ring = (dilate(mask, 10) > 0) & (mask == 0)
    if not ring.any():
        return True
    delta = cv.absdiff(a, b).mean(2)
    context = local_mean(ring, 5)
    err = local_mean(delta * ring, 5) / np.maximum(0.001, context)
    return bool(
        ((err > 16) & (context > 0.25) & ring).sum() > max(6, 0.005 * ring.sum())
    )


def soften_join(src, filled, mask, width=3):
    # Feather only inside the clean outer margin. Never reintroduce caption strokes.
    edge = cv.distanceTransform(mask, cv.DIST_L2, 5)
    t = np.clip((edge - 0.5) / width, 0, 1)
    alpha = t * t * (3 - 2 * t)
    # Keep stark differences (ink and bright glyphs) away from the blend.
    if width > 3:
        delta = cv.absdiff(src, filled).max(2)
        alpha[(delta > 25) & (mask > 0)] = 1
    return np.rint(filled * alpha[:, :, None] + src * (1 - alpha[:, :, None])).astype(
        "uint8"
    )


def reference_mask(sample, box, shape):
    x, y, _, _ = box
    blocked = np.zeros(shape, np.uint8)
    for _, area in sample.regions:
        left, top, right, bottom = expand(
            area, 12, sample.frame.width, sample.frame.height
        )
        if overlap((left, top, right, bottom), box):
            blocked[max(0, top - y) : bottom - y, max(0, left - x) : right - x] = 255
    return blocked


def reject_candidate(a, b, m):
    aa = cv.cvtColor(a, cv.COLOR_BGR2GRAY)[m > 0]
    bb = cv.cvtColor(b, cv.COLOR_BGR2GRAY)[m > 0]
    return (
        aa.std() > 20
        and bb.std() > 20
        and cv.matchTemplate(aa, bb, cv.TM_CCOEFF_NORMED)[0, 0] > 0.68
    )


def exposed_pan(img, mask, box, refs, space):
    """A moving background can reveal a caption's footprint above or below the text."""
    _, y, w, h = cv.boundingRect(mask)
    height, width = mask.shape
    if not (16 <= h <= 144 and 2 * h < w <= 1400 and min(y, height - y - h) >= 32):
        return None
    gray = cv.cvtColor(img, cv.COLOR_BGR2GRAY)
    bands = [
        (gray[y - 32 : y - 4], -1, y - 32),
        (gray[y + h + 4 : y + h + 32], 1, y + h + 4),
    ]
    bands = [(a, d, t) for a, d, t in bands if a.std() > 7]
    if not bands:
        return None
    pad = min(240, max(100, 3 * h))
    left, top, right, bottom = box
    check = dilate(mask, 24) > 0
    ring = check & (mask == 0)
    need = dilate(mask, 5) > 0
    best = None
    for sample in refs[:10]:
        frame = sample.frame
        area = rect(
            left - 54, top - pad, right + 54, bottom + pad, frame.width, frame.height
        )
        dy = top - area[1]
        other = space.read(frame, area)
        bg = cv.cvtColor(other, cv.COLOR_BGR2GRAY)
        for band, d, t in bands:
            lo, hi = sorted((dy + d * h, dy + d * pad))
            lo, hi = max(0, lo), min(len(bg) - height, hi)
            if lo > hi:
                continue
            scores = cv.matchTemplate(
                bg[lo + t : hi + t + len(band)], band, cv.TM_CCOEFF_NORMED
            )
            _, score, _, (u, v) = cv.minMaxLoc(scores)
            if score < 0.76:
                continue
            v += lo
            moved = inside(area[0] + u, area[1] + v, width, height)
            blocked = reference_mask(sample, moved, mask.shape) > 0
            if (need & blocked).any():
                continue
            candidate = other[v : v + height, u : u + width]
            omit = cv.dilate(
                (blocked | (mask > 0)).astype("uint8"), np.ones((11, 11), np.uint8)
            )
            try:
                cc, mat = cv.findTransformECC(
                    gray,
                    cv.cvtColor(candidate, cv.COLOR_BGR2GRAY),
                    np.eye(2, 3, dtype="f"),
                    cv.MOTION_AFFINE,
                    (cv.TERM_CRITERIA_COUNT | cv.TERM_CRITERIA_EPS, 20, 0.0002),
                    1 - omit,
                    5,
                )
            except cv.error:
                continue
            if (
                not np.isfinite(cc)
                or not np.isfinite(mat).all()
                or np.max(np.abs(mat[:, :2] - np.eye(2))) > 0.14
                or cc < 0.85
            ):
                continue
            candidate = cv.warpAffine(
                candidate,
                mat,
                (width, height),
                flags=cv.WARP_INVERSE_MAP | cv.INTER_LINEAR,
            )
            blocked = (
                cv.warpAffine(
                    blocked.astype("f"),
                    mat,
                    (width, height),
                    flags=cv.WARP_INVERSE_MAP | cv.INTER_LINEAR,
                    borderValue=1,
                )
                > 0
            )
            if (need & blocked).any():
                continue
            valid = ring & ~blocked
            if valid.sum() < ring.sum() * 0.78:
                continue
            # Measure slow changes of exposure and tint on the unoccluded rim.
            offset = np.median(img[valid].astype("f") - candidate[valid], axis=0)
            if np.abs(offset).max() > 12:
                continue
            candidate = np.clip(candidate.astype("f") + offset, 0, 255).astype("uint8")
            diff = cv.absdiff(img, candidate)[valid]
            err = diff.mean() + 0.35 * np.percentile(diff, 90)
            if (
                err < 7
                and (best is None or best[0] > err)
                and not uncertain_context(img, candidate, mask)
            ):
                best = (err, candidate, mask > 0)
        if best and best[0] < 1.5:
            break
    return best


def borrow(img, m, box, refs, space):
    best = None
    tried = 0
    for sample in refs:
        blocked = reference_mask(sample, box, m.shape)
        if np.any((blocked > 0) & (m > 0)):
            continue
        other = space.read(sample.frame, box)
        if reject_candidate(img, other, m):
            continue
        tried += 1
        match = align(img, other, m, blocked)
        if (
            match
            and match[0] < 7
            and not uncertain_context(img, match[1], m)
            and (not best or match[0] < best[0])
        ):
            best = match
        if tried >= 6 or best and best[0] < 1:
            break
    return best


def steady_detail(img, result, mask, old, prior, old_mask):
    """Dampen reconstruction noise only where both the rim and the fill stay still."""
    common = (mask > 0) & (old_mask > 0)
    if common.sum() < 0.88 * max(np.count_nonzero(mask), np.count_nonzero(old_mask)):
        return result, 0
    _, _, _, height = cv.boundingRect(mask)
    # A mask near the edge may have no visible pixels below. Reject unsupported areas.
    support = (mask == 0) & (old_mask == 0)
    kh = 2 * min(120, height + 4) + 1

    def local(x):
        return cv.blur(x.astype("f"), (19, kh), borderType=cv.BORDER_CONSTANT)

    count = local(support)
    rim = local(cv.absdiff(img, old).mean(2) * support) / np.maximum(count, 0.001)
    delta = cv.absdiff(result, prior).mean(2)
    weight = np.clip(1 - rim / 6, 0, 1) * np.clip(1 - local_mean(delta, 4) / 20, 0, 1)
    weight *= common & (count > 0.20) & (delta < 26)
    if weight.sum() < 0.05 * common.sum():
        return result, 0
    weight = (0.65 * weight)[:, :, None]
    return np.rint(result * (1 - weight) + prior * weight).astype("uint8"), 1


class Restorer:
    def __init__(self, weights, method, flow="auto", slot=None):
        from repair_sttn import ModelSlot

        self.slot = slot or ModelSlot()
        self.weights = weights
        self.method = method
        self.counts = Counter()
        self.cache = {}
        self.flow = flow
        self.warnings = {}
        self.checks = {}
        self.shot = None

    def flag(self, s, reason):
        spans = self.checks.setdefault(reason, [])
        if not spans or s.n > spans[-1][1]:
            spans.append([s.n, s.n + 1])
        else:
            spans[-1][1] = s.n + 1

    def enhance_motion(self, s, box, m, refs, space, base):
        if self.flow not in ("auto", "raft") or not refs:
            return base
        weights = self.weights.with_name("raft-small.pth")
        if self.flow == "auto" and not weights.is_file():
            return base
        eligible = []
        for ref in refs:
            if ref.shot != s.shot or ref.n == s.n:
                continue
            blocked = reference_mask(ref, box, m.shape)
            if np.any((blocked > 0) & (m > 0)):
                continue
            other = space.read(ref.frame, box)
            if reject_candidate(base, other, m) and cv.absdiff(base, other).mean() < 2:
                continue
            # Do not register across a large change of background or a transition.
            diff = cv.absdiff(base, other).mean(2)
            ctx = diff[(m == 0) & (blocked == 0)]
            if len(ctx) < 80 or np.median(ctx) > 20 or np.percentile(ctx, 85) > 47:
                continue
            eligible.append((float(np.mean(ctx)), ref, other, blocked))
            if len(eligible) >= 5:
                break
        if not eligible:
            return base
        _, ref, other, blocked = min(eligible, key=lambda v: v[0])
        try:
            self.slot.acquire("raft", lambda: DenseFlow(weights))
            fwd, rev = self.slot.active.predict(base, other)
            self.slot.flush()
        except (
            RuntimeError,
            ValueError,
            ImportError,
            OSError,
            MemoryError,
            cv.error,
        ) as error:
            if self.flow == "raft":
                raise
            self.flow = "classic"
            self.warnings["raft"] = str(error)[:220]
            self.slot.release()
            return base
        patch = flow_patch(base, other, m, blocked, fwd, rev)
        if patch is None:
            self.counts["flowRejected"] += 1
            self.flag(s, "alignmentRejected")
            return base
        candidate, alpha = patch
        alpha = alpha[:, :, None]
        self.counts["raft"] += 1
        return np.rint(alpha * candidate + (1 - alpha) * base).astype("uint8")

    def paint(self, img, mask):
        import torch

        import repair_lama

        def load_lama():
            raw = self.weights.read_bytes()
            if hashlib.sha256(raw).hexdigest() != repair_lama.SHA256:
                raise ValueError("模型摘要不匹配")
            self.device = "mps" if torch.backends.mps.is_available() else "cpu"
            return (
                torch.jit.load(io.BytesIO(raw), map_location="cpu")
                .eval()
                .to(self.device)
            )

        self.slot.acquire("lama", load_lama)
        result = repair_lama.render(
            img.copy(), (mask > 0).astype("uint8"), self.slot.active, self.device
        )
        self.slot.flush()
        return result

    def fix(self, s, box, m, refs, space, caption=False):
        img = space.read(s.frame, box)
        choice = self.method
        if self.shot != s.shot:
            self.cache.clear()
            self.shot = s.shot
        if s.edge:
            self.flag(s, "shotEdge")
        if s.rapid:
            self.cache.clear()
            self.flag(s, "rapidMotion")
        refs = (
            [r for r in refs if r.shot == s.shot and r.n != s.n]
            if self.flow != "off"
            else []
        )
        key = (s.shot, box)
        previous = self.cache.get(key)
        if (
            choice == "auto"
            and previous is not None
            and not s.rapid
            and self.flow != "off"
        ):
            n, old, mask, prior = previous
            if (
                n + 1 == s.n
                and np.array_equal(mask, m)
                and cv.absdiff(old, img).mean() < 0.9
                and not uncertain_context(old, img, m)
            ):
                self.counts["reuse"] += 1
                self.cache[key] = (s.n, old, mask, prior)
                return prior
        residual = m.copy()
        result = img.copy()
        if choice in ("auto", "temporal"):
            match = borrow(img, m, box, refs, space)
            strategy = "temporal"
            if not match and caption and refs and not s.rapid:
                match = exposed_pan(img, m, box, refs, space)
                strategy = "pan"
            if match and match[0] < (3.5 if s.rapid else 7):
                _, ref, valid = match
                result[valid] = ref[valid]
                residual[valid] = 0
                self.counts[strategy] += 1
            if choice == "temporal" and residual.any():
                raise ValueError(f"第 {s.n} 帧缺少可靠底图，可改用 auto")
        if residual.any():
            if choice == "auto":
                band = (dilate(residual, 12) > 0) & (residual == 0)
                area = img[band]
                flat = len(area) > 0 and area.std(axis=0).max() < 7
                choice = "spatial" if flat else "lama"
            if choice == "spatial":
                result = cv.inpaint(result, residual, 4, cv.INPAINT_NS)
            else:
                result = self.paint(result, residual)
            self.counts[choice] += 1
            if self.method == "auto" and choice == "lama":
                result = self.enhance_motion(s, box, residual, refs, space, result)
            if choice == "lama" and (s.rapid or s.edge or not refs):
                self.flag(s, "estimatedDetail")
        if self.method == "auto" and (caption or residual.any()):
            # Use the spare margin provided by automatic caption segmentation only.
            width = (
                min(9, max(4, round(cv.boundingRect(m)[3] * 0.12))) if caption else 3
            )
            if (
                caption
                and residual.any()
                and previous is not None
                and not s.rapid
                and not s.edge
                and self.flow != "off"
                and previous[0] + 1 == s.n
            ):
                result, used = steady_detail(img, result, m, old, prior, mask)
                if used:
                    self.counts["stabilized"] += 1
            result = soften_join(img, result, m, width)
        if len(self.cache) >= 8:
            self.cache.pop(next(iter(self.cache)))
        if not s.rapid:
            self.cache[key] = (s.n, img, m, result)
        return result


def encode(tr, worker, path, router):
    space = PixelSpace(tr.v)
    changed = 0
    spans = []
    durations = {}
    with (
        av.open(tr.cfg["Source"], options={"protocol_whitelist": "file"}) as src,
        av.open(str(path), "w") as out,
    ):
        st = src.streams[tr.v["index"]]
        stream = out.add_stream(
            "libx264", rate=st.guessed_rate or st.average_rate or Fraction(25)
        )
        stream.width = st.width
        stream.height = st.height
        stream.pix_fmt = tr.v["pix_fmt"]
        stream.time_base = stream.codec_context.time_base = st.time_base
        stream.options = {"crf": "15", "preset": "veryfast", "bf": "0"}
        if st.sample_aspect_ratio:
            stream.codec_context.sample_aspect_ratio = st.sample_aspect_ratio
        for key in ("color_range", "colorspace", "color_primaries", "color_trc"):
            setattr(stream.codec_context, key, getattr(st.codec_context, key))

        def mux(packets):
            for packet in packets:
                d = durations.pop(packet.pts, 0)
                if d:
                    packet.duration = d
                out.mux(packet)

        plans = router.plans(
            tr,
            space,
            sequence(tr),
            lambda sample: regions_mask(gray(sample.frame), sample.regions, tr.cfg),
            patches,
            crop,
            soften_join,
        )
        for (s, refs), (index, proposals) in zip(window(tr), plans, strict=True):
            if s.n in tr.cuts or not s.regions:
                router.slot.release()
                worker.cache.clear()
            if index != s.n:
                raise ValueError("模型回贴帧号不一致")
            f = s.frame
            if s.regions:
                mask = regions_mask(gray(f), s.regions, tr.cfg)
                if mask.any():
                    changed += 1
                    if not spans or spans[-1][1] != s.n:
                        spans.append([s.n, s.n])
                    spans[-1][1] = s.n + 1
                    f.make_writable()
                    for box in patches(mask):
                        m = mask[crop(box)].copy()
                        caption = (
                            not tr.cfg["ROI"]
                            and tr.cfg["Mask"] == "text"
                            and all(
                                kind == "subtitles"
                                for kind, area in s.regions
                                if overlap(box, area)
                            )
                        )
                        name, reason, data, detail = proposals.get(
                            box,
                            (
                                "base",
                                "unavailable" if router.enabled else "disabled",
                                None,
                                None,
                            ),
                        )
                        if data is None:
                            if router.forced:
                                raise ValueError("指定模型没有返回修复结果")
                            before = worker.counts.copy()
                            result = worker.fix(s, box, m, refs, space, caption)
                            methods = worker.counts - before
                            name = next(
                                (
                                    key
                                    for key in (
                                        "raft",
                                        "temporal",
                                        "pan",
                                        "spatial",
                                        "lama",
                                        "reuse",
                                    )
                                    if methods[key]
                                ),
                                "base",
                            )
                        else:
                            if s.edge:
                                worker.flag(s, "shotEdge")
                            if s.rapid:
                                worker.flag(s, "rapidMotion")
                            if reason == "forced-residual-risk":
                                worker.flag(s, "residualRisk")
                            worker.counts[name] += 1
                            if detail:
                                worker.counts[detail] += 1
                            area, values = data
                            result = space.read(f, box)
                            result[area] = values
                        router.record(s, name, reason)
                        space.paste(f, box, result, m)
            duration = f.duration
            # An edit list can end the stream before the last decoded packet ends.
            if s.n == len(tr.times) - 1 and st.duration:
                remaining = (st.start_time or 0) + st.duration - f.pts
                if remaining > 0 and (not duration or remaining < duration):
                    duration = remaining
            durations[f.pts] = duration
            mux(stream.encode(f))
        mux(stream.encode())
    return {
        "editedFrames": changed,
        "frameRanges": spans[:120],
        "rangeCount": len(spans),
        "operations": dict(worker.counts),
        "reviewRanges": {k: v[:100] for k, v in worker.checks.items()},
        "reviewCounts": {k: len(v) for k, v in worker.checks.items()},
    }


def remux(src, video, dst, drop, v):
    same = Path(src) == Path(video)
    args = [
        "ffmpeg",
        "-nostdin",
        "-v",
        "error",
        "-xerror",
        "-n",
        "-copyts",
        "-protocol_whitelist",
        "file",
        "-i",
        src,
    ]
    if not same:
        args += ["-protocol_whitelist", "file", "-i", str(video)]
    args += ["-map", "0:V:0" if same else "1:V:0", "-map", "0:a?"]
    if not drop:
        args += ["-map", "0:s?", "-map", "0:t?"]
    if not same and v.get("color_range") in ("tv", "pc"):
        # x264 can omit a limited-range VUI if no other color tag is specified.
        args += [
            "-bsf:v:0",
            "h264_metadata=video_full_range_flag=" + str(int(v["color_range"] == "pc")),
        ]
    args += [
        "-map_metadata",
        "0",
        "-map_chapters",
        "0",
        "-c",
        "copy",
        "-avoid_negative_ts",
        "disabled",
        str(dst),
    ]
    sp.run(args, check=True)


def audio_digest(path):
    return sp.check_output(
        [
            "ffmpeg",
            "-v",
            "error",
            "-xerror",
            "-protocol_whitelist",
            "file",
            "-i",
            str(path),
            "-map",
            "0:a",
            "-c",
            "copy",
            "-f",
            "streamhash",
            "-hash",
            "sha256",
            "-",
        ]
    )


def verify(tr, src_meta, dst):
    meta = probe(dst)
    v = check_stream(meta, tr.cfg)
    if (v["width"], v["height"]) != (tr.v["width"], tr.v["height"]):
        raise ValueError("输出画幅变化")
    if (
        "duration" in v
        and "duration" in tr.v
        and abs(float(v["duration"]) - float(tr.v["duration"])) > 0.002
    ):
        raise ValueError("视频时长变化")
    count = 0
    for i, f in enumerate(frames(str(dst), v["index"])):
        if (
            i >= len(tr.times)
            or abs(float(f.pts * f.time_base - tr.origin) - tr.times[i]) > 0.0011
        ):
            raise ValueError(f"第 {i} 帧时间戳不符")
        count += 1
    if count != len(tr.times):
        raise ValueError("输出帧数不符")

    def tracks(metadata, kind):
        return [r for r in metadata if r["codec_type"] == kind]

    src_audio = tracks(src_meta, "audio")
    dst_audio = tracks(meta, "audio")
    if (
        len(src_audio) != len(dst_audio)
        or src_audio
        and audio_digest(tr.cfg["Source"]) != audio_digest(dst)
    ):
        raise ValueError("音轨内容不符")
    for a, b in zip(src_audio, dst_audio):
        if abs(float(a.get("start_time", 0)) - float(b.get("start_time", 0))) > 0.002:
            raise ValueError("音轨起点变化")
    if len(tracks(meta, "subtitle")) != (
        0 if tr.cfg["Tracks"] == "drop" else len(tracks(src_meta, "subtitle"))
    ):
        raise ValueError("字幕轨数量不符")
    return {
        "checkedFrames": count,
        "audioStreams": len(src_audio),
        "subtitleStreams": len(tracks(meta, "subtitle")),
    }


def main(cfg, weights, dst):
    from repair_sttn import Router

    router = Router(cfg, weights.parent)
    meta = probe(cfg["Source"])
    v = check_stream(meta, cfg)
    tr = Timeline(cfg, v)
    tr.analyze()
    report = tr.report()
    report.update(router.report())
    drop = cfg["Tracks"] == "drop"
    report["subtitleTracks"] = sum(t["codec_type"] == "subtitle" for t in meta)
    if not cfg["Run"]:
        return report
    if tr.anchors or tr.manual:
        video = dst.with_name("picture.mp4")
        worker = Restorer(weights, cfg["Method"], cfg.get("Flow", "auto"), router.slot)
        try:
            report.update(encode(tr, worker, video, router))
        finally:
            worker.cache.clear()
            router.slot.release()
        router.warnings.update(worker.warnings)
        report.update(router.report())
    else:
        report.update(editedFrames=0, operations={})
    if not report["editedFrames"]:
        if not drop or not report["subtitleTracks"]:
            raise ValueError("未定位到目标，没有输出。可指定 --roi 或提高 --sample-fps")
        video = cfg["Source"]
    remux(cfg["Source"], video, dst, drop, v)
    report["verification"] = verify(tr, meta, dst)
    return report


if __name__ == "__main__":
    sys.path.insert(0, str(ROOT))
    try:
        print(
            json.dumps(main(json.load(sys.stdin), Path(sys.argv[1]), Path(sys.argv[2])))
        )
    except (
        ValueError,
        RuntimeError,
        OSError,
        sp.SubprocessError,
        cv.error,
        av.error.FFmpegError,
        OverflowError,
    ) as exc:
        sys.exit(str(exc))
