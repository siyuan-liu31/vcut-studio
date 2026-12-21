"""Offline cue detection and shot-specific motion design. Never edits the soundtrack."""

import json
import subprocess as sp
import sys
from bisect import bisect_right
from pathlib import Path

import cv2 as cv
import numpy as np

import motion_worker as motion

# Allow round-off in normalized landmark arithmetic, well below track precision.
RELAY_EPS = 1e-12


def compact_pivot(keys, frame):
    """A retained drawing covers every original frame up to the next key."""
    i = bisect_right(keys, frame) - 1
    # Interpolate only across a change between adjacent original frames.
    if i + 1 < len(keys):
        return i + max(0.0, frame - (keys[i + 1] - 1))
    return i


def spring(t, weight=0.62):
    """Distance from the still point. Tangent is zero there, steeper at the edges."""
    return t * t * (1 - weight + weight * t)


def mirror(n, pivot, start, end, power=0.62):
    d = np.arange(n) - pivot
    u = np.abs(d) / np.where(d < 0, pivot, n - 1 - pivot)
    return end + (start - end) * spring(u, power)


def inspect(source):
    # Decode the same proxies as the renderer, but compare to the last retained
    # drawing so slow cumulative changes do not disappear into adjacent near-holds.
    meta = json.loads(
        sp.check_output(
            [
                "ffprobe",
                "-v",
                "error",
                "-protocol_whitelist",
                "file",
                "-select_streams",
                "v:0",
                "-show_entries",
                "stream=width,height",
                "-of",
                "json",
                str(source),
            ]
        )
    )["streams"][0]
    w, h = meta["width"], meta["height"]
    dims = tuple(max(16, round(x * 416 / max(w, h))) for x in (w, h))
    keys, cuts, sharp = [], [], []
    prev = last = None
    frames = 0
    for i, frame in enumerate(motion.proxies(str(source), "none", dims)):
        if i >= 1800:
            raise ValueError("单镜超过 1800 源帧，请先裁切")
        curr = motion.signature(frame)
        if prev is not None and motion.is_cut(prev, curr):
            cuts.append(i)
        prev = curr
        small = cv.resize(frame, (160, 90), interpolation=cv.INTER_AREA)
        delta = cv.absdiff(small, last) if last is not None else None
        if delta is None or not motion.near_duplicate(delta):
            keys.append(i)
            last = small
            sharp.append(
                cv.Laplacian(cv.cvtColor(frame, cv.COLOR_BGR2GRAY), cv.CV_32F).var()
            )
        frames += 1
    if frames < 2:
        raise ValueError("需要至少两帧的素材")
    return {
        "width": w,
        "height": h,
        "frames": frames,
        "keys": keys,
        "cuts": cuts,
        "detail": round(float(np.median(sharp)), 2),
    }


def compact(source, keys, dest):
    # A derivative with uniform drawing intervals, only for opted-in animated actions.
    select = "select=" + "+".join(f"eq(n\\,{i})" for i in keys)
    sp.run(
        [
            "ffmpeg",
            "-v",
            "error",
            "-nostdin",
            "-n",
            "-protocol_whitelist",
            "file",
            "-i",
            str(source),
            "-map",
            "0:v:0",
            "-an",
            "-vf",
            # Reset both timestamps and frame durations. Output CFR sync can
            # otherwise repeat the first low-fps drawing and truncate the last.
            select + ",settb=expr=1/24,setpts=N,fps=24:eof_action=pass",
            "-fps_mode",
            "passthrough",
            "-frames:v",
            str(len(keys)),
            "-c:v",
            "libx264",
            "-crf",
            "0",
            "-preset",
            "veryfast",
            "-pix_fmt",
            "+",  # refuse implicit format conversions on the lossless path
            "-map_metadata",
            "-1",
            str(dest),
        ],
        check=True,
    )

    count = sp.check_output(
        [
            "ffprobe",
            "-v",
            "error",
            "-select_streams",
            "v:0",
            "-show_entries",
            "stream=nb_frames",
            "-of",
            "csv=p=0",
            str(dest),
        ]
    )
    if int(count) != len(keys):
        raise ValueError("关键画面提取帧数不符")


def onsets(audio, fps):
    raw = sp.check_output(
        [
            "ffmpeg",
            "-v",
            "error",
            "-nostdin",
            "-protocol_whitelist",
            "file",
            "-i",
            str(audio),
            "-map",
            "0:a:0",
            "-vn",
            "-t",
            "601",
            "-ac",
            "1",
            "-ar",
            "16000",
            "-f",
            "f32le",
            "-",
        ]
    )
    x = np.frombuffer(raw, "<f4")
    if not 1600 <= len(x) <= 600 * 16000 or not np.isfinite(x).all():
        raise ValueError("需要 0.1–600 秒有效音轨")
    # 10 ms hops, bounded FFT memory regardless of song length.
    blocks = np.lib.stride_tricks.sliding_window_view(np.pad(x, 512), 1024)[::160]
    flux = []
    last = np.zeros((1, 513))
    for j in range(0, len(blocks), 512):
        spectra = np.log1p(4 * abs(np.fft.rfft(blocks[j : j + 512] * np.hanning(1024))))
        delta = np.maximum(0, np.diff(spectra, axis=0, prepend=last))
        flux.append(
            [delta[:, a:b].mean(1) for a, b in ((2, 10), (10, 112), (112, 480))]
        )
        last = spectra[-1:]
    bands = np.hstack(flux)
    bands /= np.maximum(0.008, np.percentile(bands, 98, axis=1, keepdims=True))
    score = np.convolve(np.array([0.45, 0.35, 0.20]) @ bands, [0.2, 0.6, 0.2], "same")
    peaks = []
    baseline = np.convolve(score, np.ones(41) / 41, "full")[20 : 20 + len(score)]
    seen = np.zeros(len(score), bool)
    for j in np.argsort(-score):
        if score[j] < 0.26:
            break
        if j < 3 or j >= len(score) - 2 or score[j] < 1.45 * baseline[j] or seen[j]:
            continue
        seen[max(j - 10, 0) : j + 11] = True
        peaks.append(
            {
                "frame": round(int(j) * fps / 100),
                "strength": round(float(score[j]), 3),
                "band": ["low", "mid", "high"][int(bands[:, j].argmax())],
            }
        )
    frames = round(len(x) * fps / 16000)
    return frames, sorted(
        [p for p in peaks if p["frame"] < frames], key=lambda p: p["frame"]
    )


def brief(frames, fps, peaks):
    # Give search intentions even when no video is available. Do not invent shot boundaries.
    out = []
    for a in range(0, frames, fps * 2):
        b = min(a + fps * 2, frames)
        ps = [p for p in peaks if a <= p["frame"] < b]
        top = max(ps, key=lambda p: p["strength"], default=None)
        if not top or top["strength"] < 0.48:
            scene, fx = "留白、凝视、远景", ["hold", "push"]
        elif len(ps) >= 5 and sum(p["strength"] >= 0.6 for p in ps) >= 2:
            scene, fx = "旋身、追逐、回眸", ["orbit", "whip", "mirror"]
        elif top["band"] == "low":
            scene, fx = "落地、挥击", ["punch", "freeze"]
        else:
            scene, fx = "低头到抬眼、伸手", ["lift", "pull"]
        out.append(
            {"start": a, "end": b, "accent": top, "search": scene, "candidates": fx}
        )
    return out


def choose(s, q, cues, catalog, last, fps):
    scene = s["scene"]
    request = s.get("effect", "auto")
    if request != "auto" and request not in catalog:
        raise ValueError("未知效果 " + str(request))
    if q["cuts"]:
        return None, "检测到切镜或强闪，请先检查并分段"
    if request != "auto" and catalog[request]["mode"] == "composite":
        return None, "需要双镜合成和遮罩，未生成单镜曲线"
    if request == "hold":
        return "hold", "指定留白"
    if scene == "relay" and request in ("auto", "relay"):
        return "relay", "按跨人物动作锚点接续"
    if scene in ("quiet", "dialogue", "unknown") or s["end"] - s["start"] < 0.2 * fps:
        return "hold", "保护对白、留白、未知场景或极短镜"
    if len(q["keys"]) < 4 or scene == "still":
        return (
            "push" if cues and scene != "wide" else "hold"
        ), "有效姿态少，只保留轻运镜或留白"
    if request == "auto" and (not cues or max(c["strength"] for c in cues) < 0.44):
        return "hold", "弱起音，保留原动作"
    if request != "auto":
        options = [request]
    else:
        center = (s["end"] - s["start"] - 1) / 2  # cue frames are shot-relative
        middle = (
            abs(max(cues, key=lambda c: c["strength"])["frame"] - center)
            < (s["end"] - s["start"]) * 0.21
        )
        options = []
        if (
            len(cues) >= 2
            and s.get("reversible")
            and any(p["frame"] < (s["end"] - s["start"]) * 0.5 for p in cues)
            and any(p["frame"] >= (s["end"] - s["start"]) * 0.5 for p in cues)
        ):
            options.append("mirror-in" if middle else "mirror")
        if len(cues) >= 2 and scene == "hit":
            options.append("recoil")
        options += ["lift", "orbit", "punch", "whip", "pull", "push", "freeze"]
    for fx in options:
        card = catalog[fx]
        if scene not in card["scenes"] and fx != "hold":
            continue
        if card["reverse"] and (not s.get("reversible") or len(q["keys"]) < 5):
            continue
        if request == "auto" and last == fx and fx not in ("hold", "push", "pull"):
            continue
        return fx, card["cue"] if request == "auto" else "指定效果，镜头条件通过"
    return "hold", "场景不匹配、未确认可逆、姿态不足或连续重复强效果"


def relay(n, anchors, targets, limit=2.8):
    """Fit one continuous gesture across hard cuts using the same visible landmarks."""
    src, dst = [np.asarray(v, dtype=float) for v in (anchors, targets)]
    for a in (src, dst):
        if (
            a.shape != (2, 3)
            or not np.isfinite(a).all()
            or (a < 0).any()
            or (a > 1).any()
            or min(a[:, 2]) <= 0.01
        ):
            raise ValueError("接动作需首尾各一组归一化 x、y、宽度")
    result = {"x": [], "y": [], "zoom": []}
    for j, u in enumerate(np.linspace(0, 1, n)):
        a, b = (v[0] * (1 - u) + v[1] * u for v in (src, dst))
        z = b[2] / a[2]
        offset = a[:2] - 0.5 - (b[:2] - 0.5) / z
        if not 1 - RELAY_EPS <= z <= limit + RELAY_EPS:
            return None
        if np.max(abs(offset)) + 0.5 / z > 0.50001:
            return None
        for key, v in zip(result, (*offset, z)):
            result[key].append([j, round(float(v), 6)])
    return result


def design(
    fx,
    n,
    count,
    cues,
    side,
    gentle,
    reverse_first=False,
    pivot=None,
    source_pivot=None,
    amount=None,
):
    last = n - 1
    t = np.arange(n) / last
    end = count - 1
    peak = max(cues, key=lambda p: p["strength"], default={"frame": last * 0.5})
    accent = peak["frame"]
    inner = [p for p in cues if 0.27 * last <= p["frame"] <= 0.73 * last]
    mid = max(inner, key=lambda p: p["strength"], default={"frame": last * 0.5})[
        "frame"
    ]
    if len(cues) >= 2 and not inner:
        mid = np.clip(
            (cues[0]["frame"] + cues[-1]["frame"]) * 0.5, 0.34 * last, 0.66 * last
        )
    if pivot is not None:
        mid = pivot
    if pivot is None and mid % 1 == 0.5 and fx in ("mirror", "mirror-in"):
        mid -= 0.15
    event = (
        mid
        if fx in ("mirror", "mirror-in", "orbit", "recoil") or pivot is not None
        else accent
    )
    impact = int(np.clip(round(event), 1, last - 1))
    s = 0.48 if gentle else 1.0
    z, r = np.ones(n), np.zeros(n)
    pos = t * end
    plan = {"frames": n, "impact": impact}
    if fx in ("mirror", "mirror-in"):
        start, finish = (end, 0) if reverse_first else (0, end)
        pos = mirror(n, mid, start, finish, 0.34)
        distance = mirror(n, mid, 1.0, 0.0, 0.78)
        amount = amount if amount is not None else (0.46 if fx == "mirror" else 0.18)
        z += s * amount * (distance if fx == "mirror" else 1 - distance)
    elif fx in ("lift", "orbit"):
        x = np.arange(last) + 0.5

        def bell(at, width):
            return np.exp(-0.5 * ((x - at) / (last * width)) ** 2)

        if fx == "lift":
            w = 0.13 + 0.45 * np.exp(-x / (last * 0.105)) + 1.65 * bell(impact, 0.085)
            z += s * (
                0.05
                + 0.15 * t
                + 0.075 * np.exp(-0.5 * ((t - impact / last) / 0.075) ** 2)
            )
        else:
            w = (
                0.16 + np.exp(-x / (last * 0.16)) + np.exp((x - last) / (last * 0.16))
            ) * (1 - 0.72 * bell(mid, 0.16))
            z += s * (0.07 + 0.27 * ((1 - t) ** 5 + t**5))
            angular = 0.25 + bell(accent, 0.105) + 0.53 * bell(last * 0.91, 0.11)
            r = side * s * (-8 + 16 * np.r_[0, angular.cumsum()] / angular.sum())
        pos = end * np.r_[0, w.cumsum()] / w.sum()
    elif fx == "reverse":
        pos = end - pos
    elif fx in ("recoil", "freeze"):
        # Keep the hit on the requested frame. Reserve at least one interval
        # each for the hold / reversal and for forward motion afterwards.
        remaining = last - impact
        if remaining < 2:
            return None
        duration = min(max(1, round(last * 0.17)), remaining // 2)
        ang = 0.58 if fx == "freeze" else 0.77
        back = ang if fx == "freeze" else 0.47
        pos = end * np.interp(
            np.arange(n), [0, impact, impact + duration, last], [0, ang, back, 1]
        )
        m = impact / last
        z += s * (0.13 * t + 0.10 * np.exp(-0.5 * ((t - m) / 0.065) ** 2))
    elif fx == "punch":
        plan.update(overshoot=0.04 * s, shake=0.012 * s)
        z += s * 0.22 * np.exp(-0.5 * ((t - impact / last) / 0.086) ** 2)
    elif fx == "whip":
        z += 0.22 * s
        plan["x"] = [
            [i, round(float(side * s * 0.084 * np.tanh((u - impact / last) * 9)), 6)]
            for i, u in enumerate(t)
        ]
    elif fx == "pull":
        z += 0.32 * s * (1 - t) ** 3
    elif fx == "push":
        z += 0.13 * s * (1 - (1 - t) ** 3)
    if source_pivot is not None:
        if fx not in ("lift", "orbit", "punch", "whip") or not 0 < source_pivot < end:
            raise ValueError("sourcePivot 需要正向动作内部的有效源帧")
        # Monotonic rational warp fixes both ends and maps the selected pose
        # onto the accent without a derivative jump at the join.
        frac = pos / end
        anchor = frac[impact]
        scale = anchor * (end - source_pivot) / ((1 - anchor) * source_pivot)
        pos = end * frac / (frac + (1 - frac) * scale)

    def keys(v):
        return [[j, round(float(a), 6)] for j, a in enumerate(v)]

    plan["time"] = keys(np.clip(pos, 0, end))
    if fx != "hold":
        plan.update(zoom=keys(z), rotation=keys(r), shutter=165)
    return plan


def write_json(path, obj):
    with path.open("x", encoding="utf-8") as f:
        json.dump(obj, f, ensure_ascii=False, allow_nan=False, indent=2)


def plan(audio, manifest, folder, fps, cards):
    catalog = {c["id"]: c for c in cards}
    total, events = onsets(audio, fps)
    report = {
        "version": 1,
        "fps": fps,
        "frames": total,
        "cues": events,
        "brief": brief(total, fps, events),
        "shots": [],
    }
    if manifest:
        manifest = Path(manifest)
        if manifest.stat().st_size > 2**20:
            raise ValueError("镜头表过大")
        rows = json.loads(manifest.read_text(encoding="utf-8-sig"))
        if not isinstance(rows, list) or not 1 <= len(rows) <= 300:
            raise ValueError("需要含 1–300 镜的 JSON 数组")
        last, tail = None, 0
        fields = {
            "scene",
            "start",
            "end",
            "source",
            "effect",
            "reversible",
            "compact",
            "direction",
            "reverseFirst",
            "pivot",
            "sourcePivot",
            "anchors",
            "targets",
            "amount",
        }
        for i, row in enumerate(rows):
            if not isinstance(row, dict) or set(row) - fields:
                raise ValueError("镜头字段不正确")
            a, b = row["start"], row["end"]
            if (
                not isinstance(row["scene"], str)
                or not isinstance(row.get("effect", "auto"), str)
                or not isinstance(row["source"], str)
            ):
                raise TypeError("需用字符串给出 scene、effect 和 source")
            if (
                type(a) != int
                or type(b) != int
                or not tail <= a < b <= total
                or not 5 <= b - a <= 3600
            ):
                raise ValueError("按帧递增排镜，每镜 5–3600 帧，不可重叠或超出音轨")
            if row["scene"] not in {v for card in cards for v in card["scenes"]}:
                raise ValueError("未知场景，请查看 fx list")
            if any(
                type(row.get(k, False)) != bool
                for k in ("compact", "reversible", "reverseFirst")
            ):
                raise ValueError("开关需要 JSON 布尔值")
            if row.get("direction", "right") not in ("left", "right"):
                raise ValueError("direction 只接受 left 或 right")
            if "pivot" in row and (
                type(row["pivot"]) not in (float, int)
                or not 1 <= row["pivot"] <= b - a - 2
            ):
                raise ValueError("pivot 需要镜内帧号且避开首尾")
            source = (manifest.parent / row["source"]).resolve(strict=True)
            if not source.is_file():
                raise ValueError("请使用本地单镜文件")
            q = inspect(source)
            cues = [
                dict(p, frame=p["frame"] - a) for p in events if a <= p["frame"] < b
            ]
            fx, reason = choose(row, q, cues, catalog, last if a == tail else None, fps)
            last, tail = fx, b
            soft = min(q["width"], q["height"]) < 500 or q["detail"] < 25
            info = {
                "start": a,
                "end": b,
                "scene": row["scene"],
                "requested": row.get("effect", "auto"),
                "source": str(source),
                "analysis": q,
                "effect": fx,
                "reason": reason,
                "soft": soft,
            }
            report["shots"].append(info)
            if not fx:
                info["status"] = "review"
                continue
            count = q["frames"]
            name = f"shot-{i + 1:03}"
            if fx == "relay":
                if not row.get("anchors") or not row.get("targets"):
                    info.update(status="review", reason="需补充动作锚点和目标构图")
                    continue
                tracks = relay(
                    b - a, row["anchors"], row["targets"], 1.65 if soft else 2.8
                )
                if not tracks:
                    info.update(status="review", reason="锚点超出可裁切范围或放大过多")
                    continue
                info.update(anchors=row["anchors"], targets=row["targets"])
                if (
                    i
                    and report["shots"][-2].get("targets")
                    and report["shots"][-2]["end"] == a
                ):
                    step = np.subtract(
                        row["targets"][0], report["shots"][-2]["targets"][1]
                    )
                    if np.max(abs(step)) > 0.045 + RELAY_EPS:
                        info.update(status="review", reason="前后镜目标锚点或比例跳变")
                        continue
            use_compact = (
                row.get("compact")
                and fx not in ("hold", "push", "pull")
                and 4 <= len(q["keys"]) < count
            )
            if use_compact:
                count = len(q["keys"])
            if (row.get("reverseFirst") or "amount" in row) and fx not in (
                "mirror",
                "mirror-in",
            ):
                info.update(
                    status="review", reason="当前镜头未选中可应用指定参数的正倒放效果"
                )
                continue
            origin = row.get("sourcePivot")
            if "sourcePivot" in row:
                if type(origin) not in (int, float) or not 0 < origin < q["frames"] - 1:
                    raise ValueError("sourcePivot 应指向原片段内部的姿态帧")
                if use_compact:
                    origin = compact_pivot(q["keys"], origin)
                if not 0 < origin < count - 1 or fx not in (
                    "lift",
                    "orbit",
                    "punch",
                    "whip",
                ):
                    info.update(
                        status="review", reason="当前效果无法锁定正向姿态，请检查选镜"
                    )
                    continue
            if "amount" in row and (
                type(row["amount"]) not in (int, float)
                or not 0.02 <= row["amount"] <= 0.55
            ):
                raise ValueError("amount 仅用于两种微波炉，范围 0.02–0.55")
            data = design(
                fx,
                b - a,
                count,
                cues,
                -1 if row.get("direction") == "left" else 1,
                soft,
                row.get("reverseFirst", False),
                row.get("pivot"),
                origin,
                row.get("amount"),
            )
            if data is None:
                info.update(
                    status="review",
                    reason="重音后需留至少两帧才能恢复前进，请延长镜头或调整重音",
                )
                continue
            if use_compact:
                target = folder / (name + ".mp4")
                compact(source, q["keys"], target)
                info["compactSource"] = target.name
            if fx == "relay":
                data.update(tracks)
            info.update(
                status="planned",
                inputFrames=count,
                impact=a + data["impact"],
                motion=name + ".json",
                check=catalog[fx]["check"],
            )
            write_json(folder / info["motion"], data)
    write_json(folder / "plan.json", report)


if __name__ == "__main__":
    try:
        plan(
            Path(sys.argv[1]),
            sys.argv[2],
            Path(sys.argv[3]),
            int(sys.argv[4]),
            json.load(sys.stdin),
        )
    except (
        ValueError,
        OSError,
        KeyError,
        TypeError,
        IndexError,
        sp.CalledProcessError,
    ) as e:
        sys.exit("动效规划失败 " + str(e)[:280])
