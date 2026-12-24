"""H.264 delivery for local generated frames and fixed-rate animated WebP."""
import base64
from fractions import Fraction
import io
import json
from pathlib import Path
import subprocess
import sys
from PIL import Image


def render(page, plan):
    n, fps = plan["frames"], plan["fps"]
    bpm = plan["motion"]["blink"]
    blinks = (bpm * plan["seconds"] + 30) // 60
    for i in range(n):
        blink = 0.
        if blinks:
            distance = abs((i*blinks/n-.17+.5) % 1 - .5)*n/blinks
            x = max(0., 1-distance/max(1., .146*fps))
            blink = x*x*(3-2*x)
        data = page.evaluate("args=>nextFrame(args)", [i/fps, blink])
        with Image.open(io.BytesIO(base64.b64decode(data, validate=True)), formats=["PNG"]) as frame:
            yield frame.convert("RGB").tobytes()


def encode_video(path, frames, fps, count, size, lossless):
    width, height = size
    # Repeat the outer pixel on odd dimensions instead of adding a black strip.
    pad = "pad=ceil(iw/2)*2:ceil(ih/2)*2"
    if width%2 or height%2:
        pad += f",fillborders=right={width%2}:bottom={height%2}:mode=smear"
    codec = (["-c:v", "libx264rgb", "-qp", "0", "-pix_fmt", "rgb24"] if lossless else
             ["-vf", pad+",scale=out_color_matrix=bt709,format=yuv420p",
              "-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709",
              "-c:v", "libx264", "-crf", "6"])
    args = ["ffmpeg", "-nostdin", "-v", "error", "-n", "-f", "rawvideo",
            "-pix_fmt", "rgb24", "-s", f"{width}x{height}", "-framerate", str(fps),
            "-i", "pipe:0", "-an", *codec, "-preset", "fast", "-movflags", "+faststart", str(path)]
    with subprocess.Popen(args, stdin=subprocess.PIPE) as proc:
        for frame in frames:
            if len(frame) != width*height*3:
                raise ValueError("RGB 帧尺寸不匹配")
            proc.stdin.write(frame)
        proc.stdin.close()
        if proc.wait():
            raise ValueError("FFmpeg 编码失败")
    probe = ["ffprobe", "-v", "error", "-count_frames", "-show_entries",
             "stream=codec_name,width,height,pix_fmt,nb_read_frames,avg_frame_rate", "-of", "json", str(path)]
    stream, = json.loads(subprocess.check_output(probe))["streams"]
    pixel_format = "gbrp" if lossless else "yuv420p"
    if not lossless:
        width += width % 2
        height += height % 2
    if (stream["codec_name"] != "h264" or stream["pix_fmt"] != pixel_format or
            int(stream["nb_read_frames"]) != count or Fraction(stream["avg_frame_rate"]) != fps or
            stream["width"] != width or stream["height"] != height):
        raise ValueError("MP4 帧数、帧率、尺寸或编码校验失败")
    return dict(width=stream["width"], height=stream["height"], verifiedFrames=count,
                fps=float(fps), seconds=float(count/fps), codec="h264", pixelFormat=pixel_format)


def convert_webp(plan, dest):
    with Image.open(plan["input"], formats=["WEBP"]) as im:
        if not 2 <= im.n_frames <= 1800 or max(im.size) > 4096:
            raise ValueError("需要 2 至 1800 帧、长边不超过 4096 的动态 WebP")
        im.seek(im.n_frames-1)
        im.load()
        total = im.info["timestamp"] + im.info["duration"]
        if not total:
            raise ValueError("动图缺少帧时长")
        fps = Fraction(1000*im.n_frames, total)
        if not 1 <= fps <= 120:
            raise ValueError("帧率超出范围")

        def frames():
            # WebP uses integer milliseconds. A constant interval may round
            # to two adjacent integers, but cumulative drift alone is insufficient.
            lower = total // im.n_frames
            upper = (total + im.n_frames - 1) // im.n_frames
            for index in range(im.n_frames):
                im.seek(index)
                im.load()
                duration = im.info["duration"]
                if not lower <= duration <= upper or abs(im.info["timestamp"] - 1000*index/fps) > 1:
                    raise ValueError("仅支持恒定帧率 WebP，保留原有变速时序请另行处理")
                yield im.convert("RGB").tobytes()

        return encode_video(dest, frames(), fps, im.n_frames, im.size, plan["lossless"])


if __name__ == "__main__":
    try:
        config = json.load(sys.stdin)
        print(json.dumps(convert_webp(config["plan"], Path(config["stage"]))))
    except Exception as exc:
        sys.exit(f"{type(exc).__name__}: {exc}")
