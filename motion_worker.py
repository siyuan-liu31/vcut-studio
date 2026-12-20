"""Local motion analysis and camera renderer for VCut's isolated anime worker."""

import hashlib
import json
import math
import subprocess as sp
import sys
from pathlib import Path

import cv2 as cv
import numpy as np

YUNET = "8f2383e4dd3cfbb4553ea8718107fc0423210dc964f9f4280604804ed2552fa4"


def proxies(source, rotate, size):
    filters = {"none": "", "cw": "transpose=clock,", "ccw": "transpose=cclock,"}
    w, h = size
    cmd = [
        "ffmpeg",
        "-v",
        "error",
        "-nostdin",
        "-threads",
        "2",
        "-protocol_whitelist",
        "file",
        "-i",
        source,
        "-map",
        "0:v:0",
        "-an",
        "-vf",
        filters[rotate] + f"scale={w}:{h}:flags=area",
        "-fps_mode",
        "passthrough",
        "-pix_fmt",
        "bgr24",
        "-f",
        "rawvideo",
        "-",
    ]
    with sp.Popen(cmd, stdout=sp.PIPE) as proc:
        while True:
            raw = proc.stdout.read(w * h * 3)
            if not raw:
                break
            yield np.frombuffer(raw, np.uint8).reshape(h, w, 3)
        if proc.wait():
            raise ValueError("Motion proxy decode failed")


def near_duplicate(diff):
    """Reject coherent local motion even when most of the frame is static."""
    if diff.mean() > 1.05 or (diff > 14).mean() > 0.018:
        return False
    # 160x90 thumbnail. A single noisy pixel cannot fill this neighbourhood.
    local = cv.boxFilter(diff, cv.CV_32F, (5, 5), borderType=cv.BORDER_CONSTANT)
    return local.max() <= 14


def signature(frame):
    a = cv.resize(frame, (40, 24), interpolation=cv.INTER_AREA)
    x = a.astype(np.float32).ravel()
    x -= x.mean()
    return a, x / max(1.0, float(np.linalg.norm(x)))


def is_cut(prev, curr):
    a, b = prev[0], curr[0]
    delta = cv.absdiff(a, b)
    corr = float(prev[1] @ curr[1])
    return (
        delta.mean() > 55
        and (delta > 30).mean() > 0.55
        or corr < 0.70
        and delta.mean() > 23
        or corr < 0.18
        and delta.mean() > 13
    )


def movement(old, cur):
    """Separate robust global displacement from local residual motion."""
    h, w = cur.shape
    pts = cv.goodFeaturesToTrack(old, 120, 0.012, max(3, w // 56))
    empty = (0.0, 0.0, 0.0, 0.0)
    diff = cv.absdiff(old, cur)
    if pts is None or len(pts) < 5:
        return empty, float(diff.mean() / 4), None
    dst, status, error = cv.calcOpticalFlowPyrLK(old, cur, pts, None, winSize=(17, 17), maxLevel=2)
    good = (status.ravel() == 1) & (error.ravel() < 32)
    a, b = pts[good, 0], dst[good, 0]
    if len(a) < 5:
        return empty, float(diff.mean() / 4), None
    matrix, inliers = cv.estimateAffinePartial2D(a, b, ransacReprojThreshold=2.0)
    if matrix is None or inliers.mean() < 0.35:
        matrix = np.eye(2, 3)
    center = np.array([w / 2, h / 2])
    dx, dy = (matrix @ np.r_[center, 1] - center) / [w, h]
    cos, sin = matrix[:, 0]
    residual = np.linalg.norm(b - (a @ matrix[:, :2].T + matrix[:, 2]), axis=1)
    speed = float(np.percentile(np.linalg.norm(b - a, axis=1), 70))
    mask = residual > max(0.8, np.percentile(residual, 67))
    anchor = None
    if mask.sum() >= 3:
        anchor = np.median(b[mask], axis=0) / [w, h]
    return (
        (float(dx), float(dy), float(math.hypot(cos, sin) - 1), math.degrees(math.atan2(sin, cos))),
        speed,
        anchor,
    )


def reversals(features):
    """Trace a run of decreasing nearest neighbours in a recent, same-shot window."""
    n = len(features)
    if n < 9:
        return []
    x = np.array(features, dtype=np.float32)
    events = []
    # Search near a turn only. Require recognizable, changing content on both sides.
    i = 4
    while i <= n - 5:
        if np.dot(x[i - 1], x[i + 1]) < 0.91 or np.dot(x[i], x[max(0, i - 12)]) > 0.9999:
            i += 1
            continue
        base = max(0, i - 72)
        left = x[base:i]
        right = x[i + 1 : min(n, i + 73)]
        scores = np.einsum("ik,jk->ij", right, left)
        match = np.argmax(scores, axis=1)
        prev, used, length = i, 0, 0
        for k, j in enumerate(match):
            source = int(j) + base
            if scores[k, j] < 0.955 or source > prev or prev - source > 4:
                break
            used += int(source < prev)
            prev = source
            length = k + 1
        if used >= 4 and length >= 4 and x[i] @ x[prev] < 0.945:
            confidence = float(scores[np.arange(length), match[:length]].mean())
            events.append(
                {"turn": i, "end": i + length, "returnTo": prev, "confidence": round(confidence, 4)}
            )
            i += length + 1
        else:
            i += 1
    return events


def speed_segments(speed, events):
    """Label apparent motion, including holds and changes of playback direction."""
    ranges = []
    for i, v in enumerate(speed):
        if any(e["turn"] < i <= e["end"] for e in events):
            label = "replay"
        elif v < 0.08:
            label = "still"
        elif v < 0.6:
            label = "slow"
        elif v > 1.45:
            label = "fast"
        else:
            label = "normal"
        if not ranges or ranges[-1]["kind"] != label:
            ranges.append({"start": i, "kind": label})
        ranges[-1]["end"] = i + 1
    return ranges


def shot(start, features, energy, camera):
    s = np.array(energy, dtype=float)
    if len(s) > 1:
        s[0] = s[1]
        s = np.convolve(np.pad(s, 2, mode="edge"), [0.08, 0.22, 0.4, 0.22, 0.08], mode="valid")
    speed = s / max(0.05, s.mean())
    pos = np.r_[0.0, np.cumsum(speed[1:])]
    events = reversals(features)
    # A decelerating turn is visually almost stationary. Refine the endpoints
    # against local speed minima rather than trusting the first acceptable match.
    prev_end = 0
    for ev in events:
        a, b, c = ev["turn"], ev["end"], ev["returnTo"]

        def settle(j):
            if j == len(s) - 1:
                return j
            lo, hi = max(1, j - 3), min(len(s) - 1, j + 4)
            v = (s[lo:hi] + s[lo + 1 : hi + 1]) / 2
            k = int(v.argmin())
            return lo + k if v[k] < 0.7 * v.mean() else j

        left, right = settle(a), settle(b)
        if right - left >= 4 and left > max(prev_end, c):
            a, b = left, right
            ev.update(turn=a, end=b)
        prev_end = b
        # Offset later samples by the signed displacement of the retraced interval.
        delta = pos[b] - pos[a]
        decrease = max(0.0, pos[a] - pos[c])
        if delta > 0:
            pos[a : b + 1] = pos[a] - (pos[a : b + 1] - pos[a]) * decrease / delta
            pos[b + 1 :] -= delta + decrease
    extent = float(np.ptp(pos))
    progress = (pos - pos.min()) / extent if extent > 0.01 else np.linspace(0, 1, len(s))
    return {
        "start": start,
        "end": start + len(s),
        "reversals": events,
        "peak": int(np.argmax(s)),
        "speed": speed.round(4).tolist(),
        "segments": speed_segments(speed, events),
        "progress": progress.round(6).tolist(),
        "camera": np.asarray(camera).round(6).tolist(),
    }


def group_bursts(shots):
    """Keep hard-cut evidence. Do not treat flash trains as independent action beats."""
    out = []
    j = 0
    while j < len(shots):
        k = j
        while k < len(shots) and shots[k]["end"] - shots[k]["start"] <= 3:
            k += 1
        if k - j >= 2:
            start, end = shots[j]["start"], shots[k - 1]["end"]
            n = end - start
            out.append(
                {
                    "start": start,
                    "end": end,
                    "unstable": True,
                    "peak": 0,
                    "reversals": [],
                    "speed": [1.0] * n,
                    "progress": np.linspace(0.0, 1.0, n).round(6).tolist(),
                    "camera": [[0.0, 0.0, 0.0, 0.0]] * n,
                }
            )
            j = k
        else:
            out.append(shots[j])
            j += 1
    return out


def analyze(source, rotate, fps):
    cv.setNumThreads(2)
    shots, desc, speed, camera = [], [], [], []
    start = 0
    old = prev = None
    for i, frame in enumerate(proxies(source, rotate, (224, 126))):
        if i >= 18000:
            raise ValueError("Reference too long")
        curr = signature(frame)
        gray = cv.cvtColor(frame, cv.COLOR_BGR2GRAY)
        if prev is not None and is_cut(prev, curr):
            shots.append(shot(start, desc, speed, camera))
            start, desc, speed, camera, old = i, [], [], [], None
        if old is None:
            delta, energy = (0.0, 0.0, 0.0, 0.0), 0.0
        else:
            delta, energy, _ = movement(old, gray)
        speed.append(energy)
        camera.append(delta)
        desc.append(curr[1])
        prev, old = curr, gray
    if desc:
        shots.append(shot(start, desc, speed, camera))
    raw = [s["start"] for s in shots[1:]]
    shots = group_bursts(shots)
    return {
        "version": 1,
        "fps": fps,
        "frames": start + len(desc),
        "rawCuts": raw,
        "cuts": [s["start"] for s in shots[1:]],
        "shots": shots,
    }


if __name__ == "__main__":
    print(json.dumps(analyze(sys.argv[1], sys.argv[2], float(sys.argv[3])), allow_nan=False))


def detector(home, track, size):
    if track not in ("auto", "eye", "face"):
        return None
    model = Path(home) / "yunet.onnx"
    if not model.is_file() and track == "auto":
        return None
    if not model.is_file() or hashlib.sha256(model.read_bytes()).hexdigest() != YUNET:
        raise ValueError("Install pinned yunet.onnx in VCUT_MOTION_HOME for face or eye tracking")
    return cv.FaceDetectorYN.create(str(model), "", size, 0.58)


def find_face(net, frame, last, eye):
    faces = net.detect(frame)[1]
    if faces is None:
        return None
    dims = np.array(frame.shape[1::-1])
    candidates = []
    for row in faces:
        if row[2] < dims.min() * 0.08:
            continue
        point = ((row[4:6] + row[6:8]) / 2 if eye else row[:2] + row[2:4] / 2) / dims
        distance = np.linalg.norm(point - last) if last is not None else 0.0
        if distance < 0.20 and np.all((point >= 0) & (point <= 1)):
            candidates.append((row[-1] * row[2] / (1 + distance * 18), point))
    return max(candidates, key=lambda item: item[0])[1] if candidates else None


def follow(old, cur, point):
    """Propagate the last detection with forward/backward-checked local features."""
    h, w = old.shape
    mask = np.zeros_like(old)
    cv.circle(mask, tuple(np.round(point * [w, h]).astype(int)), max(8, int(h * 0.14)), 255, -1)
    p = cv.goodFeaturesToTrack(old, 28, 0.015, 4, mask=mask)
    if p is None or len(p) < 3:
        return None
    q, ok, _ = cv.calcOpticalFlowPyrLK(old, cur, p, None)
    r, valid, _ = cv.calcOpticalFlowPyrLK(cur, old, q, None)
    good = (ok[:, 0] > 0) & (valid[:, 0] > 0) & (np.linalg.norm(p[:, 0] - r[:, 0], axis=1) < 1.5)
    if good.sum() < 3:
        return None
    return np.clip(point + np.median((q - p)[good, 0], axis=0) / [w, h], 0, 1)


def scan(source, size, plan, home, metrics, dedup=False):
    duplicates = set()
    prior = None
    track = plan.get("Track") or "none"
    scale = 416 / max(size)
    dims = tuple(max(16, round(x * scale)) for x in size)
    net = detector(home, track, dims)
    metrics.update(
        faceFrames=0,
        flowFrames=0,
        subjectFrames=0,
        centerFrames=0,
        faceModel=net is not None,
        track=track,
    )
    cuts = set(plan.get("Cuts") or [])
    anchors = []
    prev = old = last = None
    age = 0
    for i, frame in enumerate(proxies(source, "none", dims)):
        curr = signature(frame)
        if prev is not None and is_cut(prev, curr):
            cuts.add(i)
        if dedup:
            small = cv.resize(frame, (160, 90), interpolation=cv.INTER_AREA)
            if prior is not None and i not in cuts:
                diff = cv.absdiff(small, prior)
                if near_duplicate(diff):
                    duplicates.add(i)
            prior = small
        prev = curr
        if i in cuts:
            old = last = None
            age = 0
        point = None
        kind = "center"
        if track != "none":
            cur = cv.cvtColor(frame, cv.COLOR_BGR2GRAY)
            if net is not None and (last is None or i % 3 == 0 or age >= 3):
                point = find_face(net, frame, last, track != "face")
                if point is not None:
                    age, kind = 0, "face"
            if point is None and last is not None and age < 8:
                point = follow(old, cur, last)
                age += 1
                if point is not None:
                    kind = "flow"
            if point is None and old is not None and track in ("subject", "auto"):
                point = movement(old, cur)[2]
                if point is not None:
                    kind, age = "subject", 0
            last, old = point, cur
        metrics[kind + "Frames"] += 1
        anchors.append(point if point is not None else [0.5, 0.5])
    metrics["cuts"] = sorted(cuts)
    # Smooth independently per shot, including the ends of each partial window.
    path = np.asarray(anchors)
    for a, b in zip([0] + sorted(cuts), sorted(cuts) + [len(path)]):
        for xy in path[a:b].T:
            xy[:] = np.convolve(
                np.pad(xy, 2, mode="edge"), [1 / 9, 2 / 9, 3 / 9, 2 / 9, 1 / 9], mode="valid"
            )
    return cuts, path, duplicates


def pose(frame, p, t, fps):
    x, y, z, r = (frame[k] for k in ("X", "Y", "Zoom", "Rotation"))
    seconds = (t - p["Impact"]) / fps
    if seconds >= 0:
        decay = math.exp(-seconds * 16)
        x += p["Shake"] * decay * math.cos(101 * seconds)
        y += p["Shake"] * decay * math.sin(79 * seconds + 0.6)
        r += p["Shake"] * 62 * decay * math.sin(92 * seconds)
    dt = seconds - p["Lag"] / fps
    if dt >= 0:
        z += p["Overshoot"] * math.exp(-dt * 11) * math.sin(38 * dt) * 1.5
    if p["Spin"]:
        u = min(abs(seconds) / 0.19, 1)
        pulse = 1 - u * u * (3 - 2 * u)
        z += abs(p["Spin"]) * 0.013 * pulse
        r += p["Spin"] * pulse * (1 if seconds < 0 else -1)
    return np.array([x, y, max(1, z), r])


def matrix(w, h, anchor, pose, aim):
    """Clamp the inverse viewport in source space so rotated corners stay inside."""
    x, y, zoom, deg = pose
    theta = math.radians(deg)
    c, s = math.cos(theta), math.sin(theta)
    rot = np.array([[c, s], [-s, c]])
    mid = (np.array([w, h]) - 1) * 0.5
    extent = np.abs(rot.T) @ mid
    zoom = max(zoom, float(np.max(extent / mid)))
    half = extent / zoom
    center = mid + 2 * mid * ((anchor - 0.5) - (aim - 0.5) / zoom) + np.array([x * w, y * h])
    center = np.clip(center, half, 2 * mid - half)
    return np.column_stack((rot * zoom, mid - rot @ center * zoom))


def camera_renderer(data, anchors, indices, cuts, times, positions, fps, metrics):
    p, keys = data["Plan"], data["Camera"]
    poses = [pose(k, p, i, fps) for i, k in enumerate(keys)]
    source = np.arange(len(times))
    coord = np.interp(positions, times, source)
    track = np.empty((len(coord), 2))
    for i, v in enumerate(coord):
        j = indices[i]
        weight = 0.0 if j + 1 in cuts or j + 1 == len(times) else max(0.0, v - j)
        track[i] = anchors[j] + weight * (anchors[min(j + 1, len(times) - 1)] - anchors[j])
    # Stabilize relative to the first visible anchor in each shot, never
    # follow the previous subject through a cut.
    shot_ids = np.searchsorted(sorted(cuts), indices, side="right")
    aim = track.copy()
    for i in range(1, len(aim)):
        if shot_ids[i] == shot_ids[i - 1]:
            aim[i] = aim[i - 1]
    metrics.update(blurFrames=0, cameraFrames=0, cameraSeconds=0.0)
    metrics["anchorRange"] = [track.min(axis=0).tolist(), track.max(axis=0).tolist()]
    from time import perf_counter

    def render(img, i):
        now = perf_counter()
        h, w = img.shape[:2]
        current = matrix(w, h, track[i], poses[i], aim[i])
        mats = [current]
        if p["Shutter"]:
            for side in (-1, 1):
                j = i + side
                if not 0 <= j < len(keys) or poses[i][3] * poses[j][3] < 0 and p["Spin"]:
                    continue
                if shot_ids[i] != shot_ids[j]:
                    continue
                adjacent = matrix(w, h, track[j], poses[j], aim[j])
                delta = (adjacent - current) * (p["Shutter"] / 720)
                travel = np.max(np.abs(delta @ np.array([[0, w, 0, w], [0, 0, h, h], [1, 1, 1, 1]])))
                samples = min(5, math.ceil(travel)) if travel > 0.3 else 0
                mats.extend(current + delta * (a / samples) for a in range(1, samples + 1))
        if len(mats) == 1 and np.allclose(current, np.eye(2, 3)):
            return img
        metrics["cameraFrames"] += 1
        metrics["blurFrames"] += int(len(mats) > 1)
        result = None
        for n, mat in enumerate(mats):
            warped = cv.warpAffine(
                img, mat, (w, h), flags=cv.INTER_LINEAR, borderMode=cv.BORDER_REFLECT_101
            )
            result = warped if n == 0 else cv.addWeighted(result, n / (n + 1), warped, 1 / (n + 1), 0)
        metrics["cameraSeconds"] += perf_counter() - now
        return result

    return render


def render_motion(cfg, work, source, size, times, positions, fps, metrics, read, emit, finish, infer):
    """Decode forward once. Store only pending out-of-order samples, before camera FX."""
    import tempfile
    from bisect import bisect_right
    from collections import Counter

    data = json.loads((work / "motion.json").read_text()) if cfg.get("Motion") else None
    cuts, anchors, duplicates = scan(
        source,
        size,
        data["Plan"] if data else {},
        data["Home"] if data else "",
        metrics,
        cfg.get("Style") == "2d",
    )
    metrics["skippedDuplicates"] = len(duplicates)
    if len(anchors) != len(times):
        raise ValueError("Motion analysis clock mismatch")
    indices = [max(0, bisect_right(times, t + 1e-6) - 1) for t in positions]
    # Check the entire skipped interval even on very fast reversals.
    scene = np.searchsorted(sorted(cuts), indices, side="right")
    if (np.diff(scene) < 0).any():
        raise ValueError("Reverse motion crosses a cut. Trim to one shot.")
    camera = None
    if data:
        if data["Plan"]["Spin"] and len(cuts) == 1 and not cfg.get("Bidirectional"):
            boundary = int(np.searchsorted(indices, next(iter(cuts))))
            if 0 < boundary < len(indices):
                data["Plan"]["Impact"] = boundary
                metrics["spinFrame"] = boundary
        camera = camera_renderer(data, anchors, indices, cuts, times, positions, fps, metrics)
    requests = []
    for j, t in zip(indices, positions):
        k = j + 1
        # ffprobe reports microseconds. Snap both sides of an exact source PTS
        # so a fraction of a microsecond does not trigger neural interpolation.
        f = 0.0
        if k not in cuts and k < len(times) and t > times[j] + 1e-6:
            f = (t - times[j]) / (times[k] - times[j])
        if k in cuts and t > times[j] + 1e-6:
            metrics["sceneHolds"] += 1
        if cfg["Draft"] or k in duplicates:
            requests.append((j + int(f >= 0.5), 0.0))
        else:
            requests.append((j, round(f, 8)))
    # Reuse exact subframe requests for freezes and retraced steps. Bound disk usage,
    # recycle slots as soon as the last consumer has passed.
    counts = Counter(requests)
    slots, free = {}, []
    metrics["peakPendingFrames"] = 0
    pending_bytes = cfg["Width"] * cfg["Height"] * 3
    if pending_bytes > 1 << 30:
        raise ValueError("Input too large")
    n = 0
    left = None
    right = read()
    index = -1
    dx = (cfg["Width"] - cfg["ContentWidth"]) // 2
    dy = (cfg["Height"] - cfg["ContentHeight"]) // 2

    def send(img, i):
        if camera:
            roi = img[dy : dy + cfg["ContentHeight"], dx : dx + cfg["ContentWidth"]]
            rendered = camera(roi, i)
            if rendered is not roi:
                if roi.shape == img.shape:
                    img = rendered
                else:
                    img = img.copy()
                    img[dy : dy + len(roi), dx : dx + roi.shape[1]] = rendered
        emit(img)

    with tempfile.TemporaryFile(dir=work) as spool:
        for key in sorted(counts):
            j, f = key
            while index < j:
                index += 1
                left, right = right, read() if index + 1 < len(times) else None
            if f:
                base = infer(left, right, f)
            else:
                base = left
                metrics["sourceFramesKept"] += 1
            result = finish(base)
            metrics["reusedFrames"] += counts[key] - 1
            while n < len(requests) and (requests[n] == key or requests[n] in slots):
                want = requests[n]
                if want == key:
                    img = result
                else:
                    spool.seek(slots[want] * pending_bytes)
                    img = np.frombuffer(spool.read(pending_bytes), np.uint8).reshape(result.shape)
                send(img, n)
                counts[want] -= 1
                if not counts[want] and want in slots:
                    free.append(slots.pop(want))
                n += 1
            if counts[key]:
                slot = free.pop() if free else len(slots)
                if (slot + 1) * pending_bytes > 8 << 30:
                    raise ValueError("Replay exceeds 8 GiB temporary storage limit")
                slots[key] = slot
                spool.seek(slot * pending_bytes)
                spool.write(memoryview(result))
                metrics["peakPendingFrames"] = max(metrics["peakPendingFrames"], len(slots))
    if n != len(positions):
        raise ValueError("Incomplete replay")
    for _ in range(index + 2, len(times)):
        read()
