"""Shot-local subtitle restoration. Offline inference for the two VSR STTN checkpoints."""

import hashlib
import io
import math
from pathlib import Path

import cv2 as cv
import numpy as np

AUTO = "sttn-auto"
DET = "sttn-det"
DIGESTS = {
    DET: "25b0c2c30042d82efd1893bd42ec726764262d94115393a1718f8d65d2a7817b",
    AUTO: "c8408c9dd1300bd7000ea3a81b8236db89d9c0f185837781e38283c1e464675b",
}


def status(root, name):
    path = Path(root) / (name + ".pth")
    if not path.is_file():
        return "missing"
    try:
        if (
            path.stat().st_size > 80 * 1024**2
            or hashlib.sha256(path.read_bytes()).hexdigest() != DIGESTS[name]
        ):
            return "invalid"
    except OSError:
        return "unreadable"
    return "ready"


class ModelSlot:
    """Keep at most one accelerator model, including the legacy repair paths."""

    def __init__(self, low=False):
        self.low = low
        self.active = None
        self.name = None
        self.loads = 0
        self.cleanups = 0
        self.driver = 0
        self.after = 0
        self.live = 0
        self.last = 0
        self.max_batch = 0

    def acquire(self, name, factory):
        if self.name != name:
            self.release()
            self.name = name
            try:
                self.active = factory()
                self.loads += 1
            except Exception:
                self.release()
                raise
        return self.active

    def sample(self):
        import sys

        torch = sys.modules.get("torch")
        if torch is None or not torch.backends.mps.is_available():
            return None
        mps = torch.mps
        self.driver = max(self.driver, mps.driver_allocated_memory())
        self.live = max(self.live, mps.current_allocated_memory())
        return mps

    def flush(self):
        mps = self.sample()
        if mps is not None:
            mps.synchronize()
            mps.empty_cache()
            self.after = mps.driver_allocated_memory()
            self.last = mps.current_allocated_memory()
        self.cleanups += 1

    def release(self):
        if self.name is None:
            return
        self.sample()
        self.active = None
        self.name = None
        import gc

        gc.collect()
        self.flush()

    def report(self):
        return {
            "lowMemory": self.low,
            "maxBatchFrames": self.max_batch,
            "modelLoads": self.loads,
            "cleanupCount": self.cleanups,
            "sampledDriverMaxBytes": self.driver,
            "sampledTensorMaxBytes": self.live,
            "lastDriverBytes": self.after,
            "lastTensorBytes": self.last,
        }


class Network:
    """Run the generator only. Checkpoints provide tensors, never executable modules."""

    def __init__(self, root, name):
        import torch

        path = Path(root) / (name + ".pth")
        raw = path.read_bytes()
        if hashlib.sha256(raw).hexdigest() != DIGESTS[name]:
            raise ValueError(f"{name} 权重摘要不符")
        self.device = "mps" if torch.backends.mps.is_available() else "cpu"
        tensors = torch.load(io.BytesIO(raw), map_location="cpu", weights_only=True)[
            "netG"
        ]
        self.weights = {k: v.to(self.device) for k, v in tensors.items()}
        self.auto = name == AUTO

    def __call__(self, images, masks):
        import torch
        import torch.nn.functional as F

        weights = self.weights

        def conv(x, key, step=1, dilation=1):
            w = weights[key + ".weight"]
            return F.conv2d(
                x,
                w,
                weights[key + ".bias"],
                step,
                (w.shape[2] // 2) * dilation,
                dilation,
            )

        def activate(x):
            return F.leaky_relu(x, 0.2)

        with torch.inference_mode():
            x = (
                torch.from_numpy(images[:, :, :, ::-1].copy())
                .permute(0, 3, 1, 2)
                .contiguous()
                .to(self.device)
                .float()
                / 127.5
                - 1
            )
            if not self.auto:
                mask = torch.from_numpy(masks > 0).to(self.device)
                x = x.masked_fill(mask[:, None], 0)
            for i in range(4):
                x = activate(conv(x, f"encoder.{2 * i}", 2 if i % 2 == 0 else 1))
            count, _, height, width = x.shape
            sizes = (
                ((15, 80), (6, 32), (5, 10), (3, 5))
                if self.auto
                else ((60, 108), (20, 36), (10, 18), (5, 9))
            )
            for i in range(8):
                layer = f"transformer.{i}."
                attn = layer + "attention."
                heads = [
                    conv(x, attn + k + "_embedding").chunk(4, 1)
                    for k in ("query", "key", "value")
                ]
                parts = []
                for (h, w), *channels in zip(sizes, *heads):
                    ny, nx = height // h, width // w
                    tokens = count * ny * nx

                    def flatten(z, ny=ny, h=h, nx=nx, w=w, tokens=tokens):
                        return (
                            z.reshape(count, 64, ny, h, nx, w)
                            .permute(0, 2, 4, 1, 3, 5)
                            .reshape(1, tokens, -1)
                        )

                    q, k, v = map(flatten, channels)
                    similarity = torch.bmm(q, k.transpose(1, 2)) / math.sqrt(
                        q.shape[-1]
                    )
                    result = torch.bmm(similarity.softmax(-1), v)
                    parts.append(
                        result.reshape(count, ny, nx, 64, h, w)
                        .permute(0, 3, 1, 4, 2, 5)
                        .reshape(count, 64, height, width)
                    )
                    del q, k, v, similarity, result
                del heads, channels
                x = x + activate(conv(torch.cat(parts, 1), attn + "output_linear.0"))
                del parts
                ff = layer + "feed_forward.conv."
                x = x + activate(
                    conv(activate(conv(x, ff + "0", dilation=2)), ff + "2")
                )
            for i in range(4):
                up = i % 2 == 0
                if up:
                    x = F.interpolate(
                        x, scale_factor=2, mode="bilinear", align_corners=True
                    )
                x = conv(x, f"decoder.{2 * i}" + (".conv" if up else ""))
                if i < 3:
                    x = activate(x)
            result = x.tanh().permute(0, 2, 3, 1).cpu().numpy()
            if not np.isfinite(result).all():
                raise ValueError("STTN 推理输出无效")
            return np.rint((result + 1) * 127.5).astype("uint8")[:, :, :, ::-1]


def predict(network, images, masks, slot=None):
    """Use a bounded overlapping temporal neighbourhood plus sparse shot references."""
    size = (640, 120) if network.auto else (432, 240)
    small = np.stack([cv.resize(x, size, interpolation=cv.INTER_AREA) for x in images])
    labels = np.stack([cv.resize(x, size, interpolation=cv.INTER_AREA) for x in masks])
    # Preserve subpixel strokes when downsampling a high resolution mask.
    if not network.auto:
        for i, mask in enumerate(masks):
            if mask.any() and not labels[i].any():
                labels[i] = cv.resize(
                    cv.dilate(mask, np.ones((5, 5), np.uint8)),
                    size,
                    interpolation=cv.INTER_AREA,
                )
    total = np.zeros_like(small, dtype="f")
    weights = np.zeros(len(images), dtype="f")
    step, halo, nref = (3, 1, 1) if slot and slot.low else (6, 3, 3)
    for center in range(0, len(images), step):
        group = list(range(max(0, center - halo), min(len(images), center + step)))
        if not any(masks[i].any() for i in group):
            continue
        refs = [i for i in range(0, len(images), 12) if i not in group][:nref]
        ids = group + refs
        prediction = network(small[ids], labels[ids])
        if slot:
            slot.max_batch = max(slot.max_batch, len(ids))
            slot.flush()
        for i, value in zip(group, prediction):
            w = min(
                1,
                (halo + 1 + i - center) / (halo + 1),
                (center + step - i) / (halo + 1),
            )
            total[i] += value * w
            weights[i] += w
    return np.rint(total / np.maximum(weights, 0.01)[:, None, None, None]).astype(
        "uint8"
    )


def evidence(src, result, mask):
    """Correlation with high-frequency lettering, over the line and individual clusters."""

    def detail(img):
        gray = cv.cvtColor(img, cv.COLOR_BGR2GRAY)
        return gray.astype("f") - cv.GaussianBlur(gray, (0, 0), 1.55)

    left, _, width, _ = cv.boundingRect(mask)
    x = detail(src)
    y = detail(result)
    valid = mask > 0

    def corr(a, b):
        return float((a * b).sum() / (0.001 + (a * a).sum()))

    scores = []
    for j in range(left, left + width, 24):
        part = np.s_[:, j : j + 24]
        u = x[part][valid[part]]
        if len(u) > 80 and u.std() > 14:
            scores.append(corr(u, y[part][valid[part]]))
    return corr(x[valid], y[valid]), max(scores, default=0.0)


def select(model, length, clean, risk, available, caption=True):
    if model in DIGESTS:
        return model, "forced"
    if length < 5:
        return "base", "short-shot"
    if not caption:
        return (DET, "masked-overlay") if DET in available else ("base", "no-det")
    if risk is None:
        return (
            (DET, "masked-only")
            if DET in available and clean
            else ("base", "no-verified-candidate")
        )
    line, local = risk
    if not clean and (line > 0.05 or local > 0.10):
        return "base", "no-clean-reference"
    if line < 0.10 and local < 0.40:
        return AUTO, "low-residual"
    if clean and line < 0.36 and DET in available:
        return DET, "masked-recovery"
    return "base", "residual-risk"


def shift_reference(image, mask, refs, rapid):
    """Find a reliable translation of line art. Never wrap off-screen pixels."""
    left, y, width, height = cv.boundingRect(mask)
    if width < 70 or y < 32 or height > 96 or not refs:
        return None
    top = max(0, y - 70)
    area = np.s_[
        top : y - 2, max(0, left - 48) : min(image.shape[1], left + width + 48)
    ]
    gray = cv.cvtColor(image, cv.COLOR_BGR2GRAY)
    tile = gray[area]
    if tile.std() < 12:
        return None
    rim = (cv.dilate(mask, np.ones((25, 25), np.uint8)) > 0) & (mask == 0)
    if rim.sum() < 80:
        return None
    best = None
    for ref in refs:
        start = max(0, top - 12)
        search = cv.cvtColor(ref[start : y + 10], cv.COLOR_BGR2GRAY)
        _, strength, _, (u, v) = cv.minMaxLoc(
            cv.matchTemplate(search, tile, cv.TM_CCOEFF_NORMED)
        )
        dx, dy = u - area[1].start, v + start - top
        if (
            strength < 0.94
            or left + dx < 0
            or left + width + dx > image.shape[1]
            or y + dy < 0
            or y + height + dy > len(image)
        ):
            continue
        shifted = cv.warpAffine(
            ref, np.float32([[1, 0, -dx], [0, 1, -dy]]), image.shape[1::-1]
        )
        err = cv.absdiff(shifted, image).mean(2)
        score = err[rim].mean() + 0.15 * np.percentile(err[rim], 90)
        if score > (3.5 if rapid else 5.0) or best is not None and score >= best[0]:
            continue

        def smooth(a):
            return cv.blur(a.astype("f").sum(0)[None], (13, 1))[0]

        support = smooth(rim)
        column = smooth(err * rim) / np.maximum(1, support)
        weight = np.clip((16 - column) / 10, 0, 1) * (support >= 5)
        if (weight[left : left + width] > 0.6).mean() >= 0.72:
            best = score, shifted, weight[None, :, None]
    return best


def local_reference(image, mask, refs, fill):
    """Check small independent motions when no single camera translation fits."""
    left, top, width, height = cv.boundingRect(mask)
    if height > 70 or width < 70 or top < 36 or not refs:
        return fill, False
    a, b = top - 24, min(top + height + 20, len(image))
    selected = mask[a:b] > 0
    cost = np.full(image.shape[1], np.inf)
    candidate = np.zeros_like(image[a:b])
    tile = cv.cvtColor(image[top - 29 : top - 2], cv.COLOR_BGR2GRAY)

    def support(x):
        return cv.blur(x.astype("f").sum(0)[None], (17, 1))[0]

    for other in refs:
        gray = cv.cvtColor(other, cv.COLOR_BGR2GRAY)
        motions = {(0, 0)}
        for center in range(left, left + width, 16):
            x0 = max(0, center - 27)
            x1 = min(len(cost), center + 27)
            template = tile[:, x0:x1]
            if template.std() < 9:
                continue
            x = max(0, x0 - 30)
            y = max(0, top - 57)
            search = gray[y : top + 23, x : x1 + 30]
            _, score, _, (u, v) = cv.minMaxLoc(
                cv.matchTemplate(search, template, cv.TM_CCOEFF_NORMED)
            )
            if score > 0.82:
                motions.add((u + x - x0, v + y - top + 29))
        for dx, dy in sorted(motions):
            if top + height + dy > len(image) or a + dy < 0:
                continue
            rows = min(b, len(image) - dy) - a
            low = max(0, -dx)
            high = min(len(cost), len(cost) - dx)
            if high <= low:
                continue
            area = np.s_[:rows, low:high]
            moved = other[a + dy : a + dy + rows, low + dx : high + dx]
            good = ~selected[area]
            n = support(good)
            diff = support(
                cv.absdiff(image[a:b][area], moved).mean(2) * good
            ) / np.maximum(1, n)
            change = (
                support(cv.absdiff(fill[a:b][area], moved).mean(2) * ~good) / height
            )
            score = diff + 0.055 * change
            ok = (n > 26) & (diff < 7) & (change < 57) & (score < cost[low:high])
            candidate[area][:, ok] = moved[:, ok]
            cost[low:high][ok] = score[ok]
    weight = np.clip((9 - cost) / 6, 0, 1).astype("f")
    weight = cv.GaussianBlur(weight[None], (13, 1), 2)[0] * (weight > 0)
    alpha = weight[None, :, None] * selected[:, :, None]
    if alpha.mean() < 0.01:
        return fill, False
    out = fill.copy()
    out[a:b] = np.rint(fill[a:b] * (1 - alpha) + candidate * alpha).astype("uint8")
    return out, True


def block_size(width, height, low):
    # Keep clean references in small frames. Accelerator batches are capped separately.
    budget = 96 if low else 256
    return max(5, min(48, budget * 1024**2 // (width * height * 4)))


def blocks(samples, limit, key=lambda s: s.shot):
    """Only emit the centre once. Keep neighbouring context across long-shot blocks."""
    from itertools import groupby, islice

    overlap = min(6, limit // 4)
    for _, group in groupby(samples, key=key):
        buf = []
        start = 0
        while True:
            buf.extend(islice(group, limit + 1 - len(buf)))  # noqa: B031 - resume the same iterator
            last = len(buf) <= limit
            end = len(buf) if last else limit - overlap
            yield buf[:limit], range(start, end)
            if last:
                break
            buf = buf[end - overlap :]
            start = overlap


def rect_for(region, frame, wide):
    x, y, w, h = region
    scale = max(1, min(frame.width, frame.height) / 540)
    rw = min(
        frame.width, max(round((640 if wide else 432) * scale), w + round(50 * scale))
    )
    rh = min(
        frame.height, max(round((120 if wide else 240) * scale), h + round(36 * scale))
    )
    rw += rw % 2
    rh += rh % 2
    left = min(frame.width - rw, max(0, x + w // 2 - rw // 2)) // 2 * 2
    top = min(frame.height - rh, max(0, y + h // 2 - rh // 2)) // 2 * 2
    return left, top, left + rw, top + rh


class Router:
    def __init__(self, cfg, root):
        self.model = cfg.get("Model", "auto")
        self.root = root
        self.forced = self.model in DIGESTS
        self.enabled = (
            cfg["Method"] == "auto"
            and cfg.get("Flow", "auto") == "auto"
            and self.model != "base"
        )
        self.health = {
            key: status(root, key) if self.enabled else "disabled" for key in DIGESTS
        }
        if self.forced and self.health[self.model] != "ready":
            raise ValueError(self.model + " 缺失或损坏")
        self.slot = ModelSlot(cfg.get("LowMemory", False))
        self.warnings = {}
        self.ranges = []
        self.total = 0
        self.counts = {}

    def record(self, s, model, reason):
        self.counts[model] = self.counts.get(model, 0) + 1
        if self.ranges:
            last = self.ranges[-1]
            if (last["end"], last["shot"], last["model"], last["reason"]) == (
                s.n,
                s.shot,
                model,
                reason,
            ):
                last["end"] += 1
                return
        self.total += 1
        if len(self.ranges) < 160:
            self.ranges.append(
                {
                    "start": s.n,
                    "end": s.n + 1,
                    "shot": s.shot,
                    "model": model,
                    "reason": reason,
                }
            )

    def report(self):
        return {
            "memory": self.slot.report(),
            "modelStatus": self.health,
            "modelWarnings": self.warnings,
            "modelCounts": self.counts,
            "modelRanges": self.ranges,
            "modelRangeCount": self.total,
        }

    def run(self, name, images, masks):
        if self.health[name] != "ready":
            return None
        try:
            self.slot.acquire(name, lambda: Network(self.root, name))
            return predict(self.slot.active, images, masks, self.slot)
        except (
            ImportError,
            RuntimeError,
            ValueError,
            OSError,
            MemoryError,
            cv.error,
        ) as error:
            if self.forced:
                raise RuntimeError(f"{name} 推理失败: {error}") from error
            self.health[name] = "failed"
            self.warnings[name] = str(error)[:220]
            return None
        finally:
            self.slot.release()

    def plans(self, tr, space, source, regions_mask, patches, crop, soften):
        if not self.enabled or "ready" not in self.health.values():
            for i in range(len(tr.times)):
                yield i, {}
            return
        # Limit buffered YUV surfaces and temporary crops for HD and UHD decoding.
        limit = block_size(tr.v["width"], tr.v["height"], self.slot.low)
        for samples, emit in blocks(
            source, limit, lambda s: (s.shot, tr.selected(tr.times[s.n]))
        ):
            groups = {}
            result = {j: {} for j in emit}
            for i, s in enumerate(samples):
                if not s.regions:
                    continue
                mask = regions_mask(s)
                for box in patches(mask):
                    x, y, r, b = box
                    caption = all(
                        kind == "subtitles"
                        for kind, area in s.regions
                        if area[0] < r and x < area[2] and area[1] < b and y < area[3]
                    )
                    key = (
                        "caption"
                        if caption
                        else ("mark", x + r >= s.frame.width, y + b >= s.frame.height)
                    )
                    group = groups.setdefault(key, {})
                    group.setdefault(i, []).append((box, mask[crop(box)].copy()))
            for key, group in groups.items():
                if not any(i in group for i in emit):
                    continue
                decisions = self.decide(
                    samples, group, emit, space, tr, key == "caption", soften
                )
                for i, (name, reason, patch, region, detail) in decisions.items():
                    for box, mask in group[i]:
                        if patch is None:
                            result[i][box] = (name, reason, None, detail)
                        else:
                            # Store only the intersection, never a view retaining a whole crop.
                            x, y, r, b = box
                            l, t, right, bottom = region
                            area = np.s_[
                                max(0, t - y) : min(b, bottom) - y,
                                max(0, l - x) : min(r, right) - x,
                            ]
                            part = patch[
                                max(0, y - t) : min(b, bottom) - t,
                                max(0, x - l) : min(r, right) - l,
                            ]
                            if np.count_nonzero(mask[area]) != np.count_nonzero(mask):
                                raise ValueError("模型区域未覆盖遮罩")
                            result[i][box] = (name, reason, (area, part.copy()), detail)
            for i in emit:
                yield samples[i].n, result.pop(i)

    def decide(self, samples, group, emit, space, tr, caption, soften):
        def fallback(reason):
            return {i: ("base", reason, None, None, None) for i in emit if i in group}

        if not self.forced and len(samples) < 5:
            return fallback("short-shot")
        bounds = []
        for entries in group.values():
            for (x, y, _, _), mask in entries:
                u, v, w, h = cv.boundingRect(mask)
                bounds.append((x + u, y + v, x + u + w, y + v + h))
        x, y = np.min(bounds, axis=0)[:2].tolist()
        right, bottom = np.max(bounds, axis=0)[2:].tolist()
        region = x, y, right - x, bottom - y
        ids = sorted(group)
        clean = [i for i in range(len(samples)) if not samples[i].regions]
        if (
            not self.forced
            and caption
            and sum(1 for k, a in samples[ids[0]].regions if k == "subtitles") > 1
            and not clean
        ):
            return fallback("stacked-lines")

        # One ROI per model and region, held fixed inside the block.
        def prepare(wide):
            rect = rect_for(region, samples[0].frame, wide)
            l, t, r, b = rect
            images = [space.read(s.frame, rect) for s in samples]
            masks = np.zeros((len(samples), b - t, r - l), np.uint8)
            for i, entries in group.items():
                for (left, top, _, _), m in entries:
                    yy, xx = np.nonzero(m)
                    masks[i, yy + top - t, xx + left - l] = 255
            return rect, images, masks

        if not self.forced and caption and clean:
            # A genuinely static clean plate is preferable to synthesis.
            check = rect_for(region, samples[0].frame, True)
            origin = space.read(samples[clean[0]].frame, check)
            if (
                all(
                    cv.absdiff(origin, space.read(samples[k].frame, check)).mean() < 0.6
                    for k in clean[1:]
                )
                and all(not samples[i].rapid for i in ids)
                and len(clean) > 1
            ):
                tx, ty, _, _ = check
                outside = np.ones(origin.shape[:2], bool)
                outside[y - ty : bottom - ty, x - tx : right - tx] = False
                if outside.any() and all(
                    cv.absdiff(origin, space.read(samples[i].frame, check))[
                        outside
                    ].mean()
                    < 0.7
                    for i in ids
                ):
                    return fallback("static-plate")

        # Retain no second stack of full-resolution input frames during inference.
        def infer(name):
            if self.health[name] != "ready":
                return None
            rect, images, masks = prepare(name == AUTO)
            values = self.run(name, images, masks)
            if values is None:
                return None
            l, t, r, b = rect
            predictions = {}
            for i in ids:
                pred = cv.resize(values[i], (r - l, b - t))
                predictions[i] = pred[y - t : bottom - t, x - l : right - l].copy()
            return predictions

        auto = infer(AUTO) if caption and self.model != DET else None
        if auto is None and self.forced and self.model == AUTO:
            raise ValueError("sttn-auto 只适用于对白")
        rect, images, masks = prepare(False)
        l, t, r, b = rect
        band = np.s_[y - t : bottom - t, x - l : right - l]
        risk = {}
        if auto is not None:
            for i in ids:
                risk[i] = evidence(images[i][band], auto[i], masks[i][band])
        scores = np.percentile(list(risk.values()), 90, axis=0) if risk else None
        route, why = select(
            self.model,
            len(samples),
            clean,
            scores,
            {k for k, v in self.health.items() if v == "ready"},
            caption,
        )
        if route == "base":
            return fallback(why)
        det = None
        if not self.forced or route == DET:
            det = self.run(DET, images, masks)
            if det is None and route == DET:
                return fallback("no-det")
        proposals = {}
        for i in emit:
            if i not in group:
                continue
            s = samples[i]
            warn = i in risk and (risk[i][0] > 0.19 or risk[i][1] > 0.64)
            if route == AUTO and warn and not self.forced:
                proposals[i] = ("base", "residual-risk", None, None, None)
                continue
            det_band = None if det is None else cv.resize(det[i], (r - l, b - t))[band]
            value = auto[i] if route == AUTO else det_band
            if not self.forced and route == AUTO and det_band is not None:
                delta = cv.absdiff(value, det_band).mean(2).astype("f")
                weight = (0.18 * np.clip(1 - cv.blur(delta, (7, 7)) / 28, 0, 1))[
                    :, :, None
                ]
                value = np.rint(value * (1 - weight) + det_band * weight).astype(
                    "uint8"
                )
            fill = images[i].copy()
            fill[band] = value
            detail = None
            if not self.forced and caption and clean:
                indices = sorted(
                    (
                        j
                        for j in clean
                        if abs(tr.times[samples[j].n] - tr.times[s.n])
                        < (0.19 if s.rapid or samples[j].rapid else 3.01)
                    ),
                    key=lambda j: abs(samples[j].n - s.n),
                )[:6]
                refs = [images[j] for j in indices]
                shift = shift_reference(images[i], masks[i], refs, s.rapid)
                if shift is not None:
                    _, other, weight = shift
                    fill = np.rint(other * weight + fill * (1 - weight)).astype("uint8")
                    detail = "aligned"
                elif not s.rapid:
                    fill, used = local_reference(images[i], masks[i], refs[:5], fill)
                    if used:
                        detail = "local"
            blended = (
                fill
                if tr.cfg["Mask"] == "box"
                else soften(images[i], fill, masks[i], 5)
            )
            proposals[i] = (
                route,
                "forced-residual-risk" if route == AUTO and warn else why,
                blended[band].copy(),
                (x, y, right, bottom),
                detail,
            )
        return proposals
