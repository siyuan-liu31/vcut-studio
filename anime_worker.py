"""Isolated, offline worker. Only the network definition and weights live outside VCut."""
import csv
import hashlib
import importlib.util
import json
import math
from pathlib import Path
import subprocess as sp
import sys
import time
from fractions import Fraction

# Pin the specific files used for the reference run. Never import from the video directory.
FILES = {
    "r426/flownet.pkl": "45c7f74156704769dc9f85cfcaf8552e1e926f9399dcfa3a553dee88fac6f53f",
    "r426/IFNet_HDv3.py": "655b4c772b037967b86c2dd31c8fa3b5323b79dd9a0e0088708d89149bbc8a32",
    "anime.pth": "b8a8376811077954d82ca3fcf476f1ac3da3e8a68a4f4d71363008000a18b75d",
}


def checked(home, name):
    src = (home / name).read_bytes()
    if hashlib.sha256(src).hexdigest() != FILES[name]:
        raise ValueError("Unexpected model file: " + name)
    return src


def check(home, op):
    for module in ("torch", "cv2", "numpy"):
        if importlib.util.find_spec(module) is None:
            raise ValueError("Missing Python module: " + module)
    if op == "resize":
        return
    for name in FILES:
        if name == "anime.pth" and op == "interpolate":
            continue
        if name != "anime.pth" and op == "upscale":
            continue
        checked(home, name)


def models(config, home, work):
    import torch
    from torch import nn
    import torch.nn.functional as F

    torch.set_grad_enabled(False)
    torch.set_num_threads(2)
    device = "cuda" if torch.cuda.is_available() else "mps" if torch.backends.mps.is_available() else "cpu"
    dtype = torch.float32 if device == "cpu" else torch.float16

    def tensor(img):
        return torch.from_numpy(img[:, :, ::-1].copy()).permute(2, 0, 1)[None].to(device, torch.float32).div_(255).to(dtype)

    def image(t):
        return (t[0].permute(1, 2, 0).float().clamp(0, 1) * 255).round().byte().cpu().numpy()[:, :, ::-1].copy()

    def params(name):
        import io
        return torch.load(io.BytesIO(checked(home, name)), map_location="cpu", weights_only=True)

    stages = config["Stages"] or []
    if "RIFE 4.26" in stages:
        from functools import lru_cache
        from types import ModuleType

        @lru_cache(maxsize=8)
        def origin(h, w):
            y, x = torch.meshgrid(torch.linspace(-1, 1, h, device=device),
                                  torch.linspace(-1, 1, w, device=device), indexing="ij")
            return torch.stack((x, y), dim=-1)

        def warp(img, velocity):
            h, w = img.shape[-2:]
            dx, dy = velocity.float().unbind(dim=1)
            delta = torch.stack((dx / ((w-1)/2), dy / ((h-1)/2)), dim=-1)
            return F.grid_sample(img.float(), origin(h, w) + delta,
                                 padding_mode="border", align_corners=True).to(dtype)

        # Supply only the warp function expected by the pinned RIFE network.
        module = ModuleType("model.warplayer")
        module.warp = warp
        sys.modules[module.__name__] = module
        source = work / "IFNet_HDv3.py"
        source.write_bytes(checked(home, "r426/IFNet_HDv3.py"))
        spec = importlib.util.spec_from_file_location("IFNet_HDv3", source)
        net = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(net)
        flow = net.IFNet()
        state = {k.removeprefix("module."): v for k, v in params("r426/flownet.pkl").items()}
        missing, extra = flow.load_state_dict(state, strict=False)
        if missing or any(not k.startswith(("teacher.", "caltime.")) for k in extra):
            raise ValueError("RIFE weight mismatch")
        flow.eval().to(device, dtype)

    if "AnimeVideo V3" in stages:
        layers = []
        for i in range(17):
            layers.extend([nn.Conv2d(3 if not i else 64, 64, 3, padding=1), nn.PReLU(64)])
        body = nn.Sequential(*layers, nn.Conv2d(64, 48, 3, padding=1))
        body.load_state_dict({k.removeprefix("body."): v for k, v in params("anime.pth")["params"].items()})
        body.eval().to(device, dtype)

    def interpolate(first, last, t):
        h, w = first.shape[:2]
        batch = F.pad(torch.cat([tensor(first), tensor(last)], dim=1), (0, -w % 64, 0, -h % 64))
        return image(flow(batch, t, [16, 8, 4, 2, 1])[-1][-1][:, :, :h, :w])

    def upscale(frame):
        import numpy as np
        h, w = frame.shape[:2]
        result = np.empty((4*h, 4*w, 3), np.uint8)
        for top in range(0, h, 480):
            for left in range(0, w, 640):
                y, x = max(top-24, 0), max(left-24, 0)
                end, right = min(h, top+480), min(w, left+640)
                patch = tensor(frame[y:end+24, x:right+24])
                pred = F.pixel_shuffle(body(patch), 4) + F.interpolate(patch, scale_factor=4, mode="nearest")
                result[4*top:4*end, 4*left:4*right] = image(
                    pred[:, :, 4*(top-y):4*(end-y), 4*(left-x):4*(right-x)])
        return result

    return device, interpolate, upscale


def timeline(source):
    """Use actual presentation times, including fractional and nonuniform inputs."""
    probe = sp.check_output(["ffprobe", "-v", "error", "-protocol_whitelist", "file",
                             "-select_streams", "v:0", "-show_entries",
                             "frame=best_effort_timestamp_time,width,height", "-of", "json", source])
    frames = json.loads(probe)["frames"]
    sizes = {(f["width"], f["height"]) for f in frames}
    if len(sizes) != 1:
        raise ValueError("Expected a single frame size")
    start = float(frames[0]["best_effort_timestamp_time"])
    times = [float(f["best_effort_timestamp_time"]) - start for f in frames]
    if not all(math.isfinite(t) for t in times) or any(t >= u for t, u in zip(times, times[1:])):
        raise ValueError("Invalid input timestamps")
    return sizes.pop(), times


def render(home, cfg, source, path):
    import cv2 as cv
    import numpy as np
    cv.setNumThreads(2)
    work = path.parent
    (w, h), times = timeline(source)
    rate = Fraction(cfg["FPS"]).limit_denominator(1001000)
    stages = cfg["Stages"] or []
    vfi = "RIFE 4.26" in stages
    sr = "AnimeVideo V3" in stages
    motion = cfg.get("Motion") or cfg.get("Bidirectional") or cfg.get("Draft")
    if not vfi and not motion and (len(times) != cfg["Frames"] or
                    any(abs(i / float(rate) - t) > .002 for i, t in enumerate(times))):
        raise ValueError("Without interpolation, use a constant frame rate source")
    positions = None
    if cfg.get("Curve"):
        with (work / "curve.csv").open(encoding="utf-8", newline="") as f:
            positions = [float(row["source_seconds"]) for row in csv.DictReader(f)]
        if (not (vfi or cfg.get("Draft")) or len(positions) != cfg["Frames"]
                or any(not math.isfinite(t) or t < 0 for t in positions)
                or (not cfg.get("Bidirectional") and any(t > u for t, u in zip(positions, positions[1:])))):
            raise ValueError("Invalid time map")
    # Source-only sampling needs neither Torch startup nor a RIFE inference.
    interpolate = None
    device = "cpu"
    if sr:
        device, interpolate, upscale = models(cfg, home, work)
    metrics = dict(device=device, inputFrames=len(times), inserted=0, upscaled=0,
                   skippedDuplicates=0, sceneHolds=0, interpolationSeconds=0., upscaleSeconds=0.)
    if positions is not None:
        metrics.update(reusedFrames=0, sourceFramesKept=0, curve=cfg["Curve"])
    width, height = cfg["Width"], cfg["Height"]
    tw, th = cfg["ContentWidth"], cfg["ContentHeight"]
    dx, dy = (width-tw)//2, (height-th)//2
    alpha = cfg["Strength"]/100

    def finish(img):
        if not sr and (w, h) == (width, height):
            return img
        start = time.perf_counter()
        if sr:
            enhanced = cv.resize(upscale(img), (tw, th),
                                 interpolation=cv.INTER_AREA if tw <= 4*w else cv.INTER_LANCZOS4)
            metrics["upscaled"] += 1
        if alpha < 1 or not sr:
            base = cv.resize(img, (tw, th), interpolation=cv.INTER_LANCZOS4)
            enhanced = cv.addWeighted(enhanced, alpha, base, 1-alpha, 0) if sr else base
        output = cv.copyMakeBorder(enhanced, dy, height-th-dy, dx, width-tw-dx, cv.BORDER_CONSTANT)
        metrics["upscaleSeconds"] += time.perf_counter() - start
        return output

    decode = ["ffmpeg", "-v", "error", "-nostdin", "-threads", "2", "-protocol_whitelist", "file",
              "-i", source, "-map", "0:v:0", "-an", "-fps_mode", "passthrough",
              "-pix_fmt", "bgr24", "-f", "rawvideo", "-"]
    encode = ["ffmpeg", "-v", "error", "-nostdin", "-f", "rawvideo", "-s", f"{width}x{height}",
              "-framerate", str(rate), "-pix_fmt", "bgr24", "-i", "-", "-an",
              "-filter_threads", "1", "-vf", "scale=out_color_matrix=bt709,format=yuv420p",
              "-colorspace", "bt709", "-color_trc", "bt709", "-color_primaries", "bt709",
              "-c:v", "libx264", "-threads", "3", "-preset", "veryfast", "-crf", "16",
              "-g", "24", "-movflags", "+faststart", str(path)]
    if positions is not None:
        # Integer ticks per output frame prevent sub-millisecond edit-list truncation.
        encode[-1:-1] = ["-movie_timescale", str(rate.numerator)]
    with sp.Popen(decode, stdout=sp.PIPE) as reader, sp.Popen(encode, stdin=sp.PIPE) as writer:
        def emit(frame):
            writer.stdin.write(memoryview(frame))

        def read():
            return np.frombuffer(reader.stdout.read(w*h*3), np.uint8).reshape(h, w, 3)

        if motion or (vfi and cfg["Style"] == "2d"):
            import runpy
            worker = runpy.run_path(str(work/"motion_worker.py"))

        if motion:

            def infer(a,b,f):
                nonlocal interpolate
                if interpolate is None:
                    metrics["device"], interpolate, _ = models(cfg, home, work)
                now = time.perf_counter()
                frame = interpolate(a,b,f)
                metrics["interpolationSeconds"] += time.perf_counter()-now
                metrics["inserted"] += 1
                return frame

            worker["render_motion"](cfg, work, source, (w,h), times, positions, float(rate),
                                    metrics, read, emit, finish, infer)
        elif not vfi:
            for _ in times:
                emit(finish(read()))
        else:
            # Only 2D opts into de-duplication. Bound interpolation across long holds.
            def thumb(img):
                return cv.resize(img, (160, 90), interpolation=cv.INTER_AREA)
            def source_time(i):
                return positions[i] if positions is not None else i / float(rate)

            left = read()
            small = thumb(left)
            n, start = 0, 0.
            for j in range(1, len(times)+1):
                stop = times[j] if j < len(times) else float("inf")
                cut = False
                if j < len(times):
                    right = read()
                    other = thumb(right)
                    diff = cv.absdiff(small, other)
                    if cfg["Style"] == "2d" and worker["near_duplicate"](diff):
                        metrics["skippedDuplicates"] += 1
                        continue
                    cut = diff.mean() > 55 and (diff > 30).mean() > .55
                    metrics["sceneHolds"] += int(cut)
                begin = start
                # Only cap motion across merged duplicates. Distant but adjacent
                # source frames (e.g. 2 fps) still span the full time interval.
                if (cfg["Style"] == "2d" and j < len(times)
                        and times[j-1] > start and stop-start > .167):
                    begin = times[j-1] if positions is not None else max(start, stop-.167)
                held = None
                while n < cfg["Frames"] and source_time(n) < stop - 1e-6:
                    pos = source_time(n)
                    if cut or j == len(times) or pos <= begin + 1e-6:
                        if held is None:
                            held = finish(left)
                            if positions is not None:
                                metrics["sourceFramesKept"] += 1
                        elif positions is not None:
                            metrics["reusedFrames"] += 1
                        output = held
                    else:
                        if interpolate is None:
                            metrics["device"], interpolate, _ = models(cfg, home, work)
                        now = time.perf_counter()
                        frame = interpolate(left, right, (pos-begin)/(stop-begin))
                        metrics["interpolationSeconds"] += time.perf_counter() - now
                        metrics["inserted"] += 1
                        output = finish(frame)
                    emit(output)
                    n += 1
                    # A freeze on an interpolated image must not trigger multiple passes.
                    while positions is not None and n < cfg["Frames"] and positions[n] == pos:
                        emit(output)
                        metrics["reusedFrames"] += 1
                        n += 1
                    del output
                if j < len(times):
                    start, left, small = stop, right, other
        writer.stdin.close()
        if reader.stdout.read(1) or reader.wait() or writer.wait():
            raise ValueError("FFmpeg decode or encode failed")
    (work/"metrics.json").write_text(json.dumps(metrics), encoding="utf-8")


if __name__ == "__main__":
    root, command, value = sys.argv[1:4]
    if command == "check":
        try:
            check(Path(root), value)
        except (OSError, ValueError) as error:
            sys.exit(str(error))
    else:
        render(Path(root), json.loads(value), sys.argv[4], Path(sys.argv[5]))
