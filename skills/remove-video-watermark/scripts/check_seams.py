#!/usr/bin/env python3
"""Compare the change in mean RGB across a repair patch in aligned videos."""
import argparse
import json
import math
from pathlib import Path
import re
import subprocess
import tempfile


def probe(path):
    data = subprocess.check_output([
        "ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries",
        "stream=width,height,color_space,color_range,color_transfer,color_primaries",
        "-of", "json", str(path),
    ])
    streams = json.loads(data)["streams"]
    if not streams:
        raise ValueError(f"No video in {path}")
    return streams[0]


def strips(width, height, roi, band, gap):
    x, y, w, h = roi
    if min(x, y) < 0 or min(w, h) <= 0 or x + w > width or y + h > height:
        raise ValueError("ROI is outside the coded frame")
    pad = band + gap
    if band < 1 or gap < 0 or min(w, h) <= 2 * pad:
        raise ValueError("Use a smaller band or gap for this ROI")
    areas = {}
    for name, pos, sign, room in (
        ("left", x, 1, x), ("right", x+w, -1, width-x-w),
        ("top", y, 1, y), ("bottom", y+h, -1, height-y-h),
    ):
        if room < pad:
            continue
        pair = []
        for direction in (sign, -sign):
            start = pos + gap if direction == 1 else pos - pad
            if name in ("left", "right"):
                pair.append((start, y+pad, band, h-2*pad))
            else:
                pair.append((x+pad, start, w-2*pad, band))
        areas[name] = pair
    if not areas:
        raise ValueError("No exterior strip is available around this ROI")
    return areas


def measure(path, areas, limit):
    # Decode just the enclosing patch to RGB. Keep chroma-aligned crop origins.
    boxes = [box for pair in areas.values() for box in pair]
    x0 = min(x for x, _, _, _ in boxes) // 2 * 2
    y0 = min(y for _, y, _, _ in boxes) // 2 * 2
    w = max(x+dx for x, _, dx, _ in boxes) - x0
    h = max(y+dy for _, y, _, dy in boxes) - y0

    def mean(frame, box):
        x, y, dx, dy = box
        start = 3 * ((y-y0)*w + x-x0)
        pixels = b"".join(frame[i:i+3*dx] for i in range(start, start+3*w*dy, 3*w))
        return [sum(pixels[c::3]) / (dx*dy) for c in range(3)]

    vf = f"crop={w}:{h}:{x0}:{y0}:exact=1,format=rgb24,settb=AVTB,showinfo=checksum=0"
    cmd = ["ffmpeg", "-hide_banner", "-nostdin", "-nostats", "-v", "info", "-xerror",
           "-threads", "4", "-noautorotate", "-i", str(path), "-map", "0:v:0",
           "-an", "-sn", "-dn", "-vf", vf, "-fps_mode", "passthrough"]
    if limit:
        cmd += ["-frames:v", str(limit)]
    cmd += ["-f", "rawvideo", "-pix_fmt", "rgb24", "pipe:1"]
    values = []
    with tempfile.TemporaryFile() as log:
        with subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=log) as proc:
            try:
                while frame := proc.stdout.read(3*w*h):
                    if len(frame) != 3*w*h:
                        raise ValueError("Incomplete raw frame")
                    colors = [mean(frame, box) for box in boxes]
                    values.append([a-b for left, right in zip(colors[::2], colors[1::2])
                                   for a, b in zip(left, right)])
            finally:
                proc.stdout.close()
        log.seek(0)
        if proc.returncode:
            raise ValueError(log.read()[-500:].decode(errors="replace"))
        pts = [int(m[1]) for line in log
               if b"showinfo" in line and (m := re.search(rb"\bn:\s*\d+\s+pts:\s*(-?\d+)", line))]
    if not values or len(pts) < len(values) or (limit and len(values) != limit):
        raise ValueError("Missing timestamps or fewer frames than requested")
    return values, [p-pts[0] for p in pts[:len(values)]]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--roi", type=int, nargs=4, required=True, metavar=("X","Y","W","H"))
    parser.add_argument("--band", type=int, default=12, help="width of each strip in pixels")
    parser.add_argument("--gap", type=int, default=2, help="pixels skipped on each side")
    parser.add_argument("--frames", type=int, help="compare only the first N frames")
    args = parser.parse_args()
    if args.frames is not None and args.frames <= 0:
        parser.error("--frames must be positive")
    try:
        src, dst = args.source.resolve(strict=True), args.output.resolve(strict=True)
        a, b = probe(src), probe(dst)
        if (a["width"], a["height"]) != (b["width"], b["height"]):
            raise ValueError("Coded dimensions differ")
        areas = strips(a["width"], a["height"], args.roi, args.band, args.gap)
        original, ta = measure(src, areas, args.frames)
        repaired, tb = measure(dst, areas, args.frames)
        if len(ta) != len(tb) or any(abs(t-u) > 1000 for t,u in zip(ta,tb)):
            raise ValueError("Frame counts differ or relative PTS differ by over 1 ms")
    except (OSError, ValueError, subprocess.CalledProcessError) as exc:
        parser.error(str(exc))
    stats = [[abs(i-j) for i,j in zip(p,q)] for p,q in zip(original,repaired)]
    scores = [sum(row)/len(row) for row in stats]
    n = len(scores)
    summary = {
        "frames": n, "roi": args.roi, "band": args.band, "gap": args.gap,
        "mean_rgb_step_change": round(sum(scores)/n, 4),
        "p95": round(sorted(scores)[math.ceil(0.95*n)-1], 4),
        "worst_frame_zero_based": max(range(n), key=scores.__getitem__),
        "mean_by_edge": {edge: round(sum(sum(r[3*i:3*i+3]) for r in stats)/(3*n), 4)
                         for i, edge in enumerate(areas)},
        "different_color_tags": {k:[a.get(k), b.get(k)] for k in a.keys() | b.keys()
                                 if a.get(k) != b.get(k)},
    }
    print(json.dumps(summary, ensure_ascii=False))


if __name__ == "__main__":
    main()
