"""VCut offline MADO portrait worker. JSON via stdin, one verified result via stdout."""
import base64
import hashlib
import io
import json
import os
from pathlib import Path
import sys


os.environ.update(HF_HUB_OFFLINE="1", HF_HUB_DISABLE_TELEMETRY="1")
from PIL import Image, ImageOps
import numpy as np
import onnxruntime as ort
import torch
from anime_face_detector import LandmarkDetector
from playwright.sync_api import sync_playwright

WEIGHTS = {
    "yolov3.safetensors": "23bbc708146bcbc1c910f00fe152adbc70d7658d875a0121eaf4ee61d978b2c4",
    "hrnetv2.safetensors": "e71271376406a743c01528a0460637fcc06e72aeeea583f85007cc72dc8b7a4a",
    "isnet-anime.onnx": "f15622d853e8260172812b657053460e20806f04b9e05147d49af7bed31a6e99",
}


def rig(points):
    eyes = []
    for i in (11, 17):
        a, top, b, _, bottom, _ = points[i:i+6]
        width, height = b[0]-a[0], bottom[1]-top[1]
        slope = (b[1]-a[1])/max(width, 1)
        visible = np.mean(points[i:i+6, 2]) > .68 and min(width, height) > 7 and abs(slope) < .48
        eyes.append([(a[0]+b[0])/2, (top[1]+bottom[1])/2, width*.57,
                     max(height*.57, 2), slope, int(visible)])
    if min(e[2] for e in eyes) < 2 or eyes[0][0] >= eyes[1][0]:
        raise ValueError("五官定位不稳定，请使用清晰正脸")
    left, up, right, down = points[24:]
    mouth = [up[0], (up[1]+down[1])/2, (right[0]-left[0])/2, max(down[1]-up[1], 1)]
    return {"eyes": np.array(eyes, float).round(3).tolist(),
            "mouth": np.array(mouth, float).round(2).tolist()}


def analyse(path, weights):
    with Image.open(path, formats=["JPEG", "PNG", "WEBP"]) as im:
        if im.width*im.height > 30000000 or getattr(im, "n_frames", 1) != 1:
            raise ValueError("仅支持单张静态图，最多 3000 万像素")
        if max(im.size) > 8192:
            raise ValueError("长边超过 8192 像素，已停止，未缩小原图")
        frame = ImageOps.exif_transpose(im).convert("RGBA")
    alpha = frame.getchannel("A")
    rgb = Image.new("RGB", frame.size, "white")
    rgb.paste(frame, mask=alpha)
    torch.set_num_threads(3)
    detector = LandmarkDetector(weights/"hrnetv2.safetensors", "yolov3",
                                weights/"yolov3.safetensors", device="cpu")
    faces = detector(np.ascontiguousarray(np.asarray(rgb)[:, :, ::-1]))
    faces = [face for face in faces if face["bbox"][4] > .65]
    if len(faces) != 1:
        raise ValueError("请使用仅一张清晰动漫人脸的图片")
    geometry = rig(faces[0]["keypoints"])
    del detector
    if np.mean(np.asarray(alpha) < 10) < .05:
        scaled = np.array(rgb.resize((1024, 1024), Image.Resampling.LANCZOS), np.float32)
        scaled /= max(scaled.max(), 1.)
        scaled -= [.485, .456, .406]
        opts = ort.SessionOptions()
        opts.intra_op_num_threads = 3
        net = ort.InferenceSession(str(weights/"isnet-anime.onnx"), opts, providers=["CPUExecutionProvider"])
        pred = net.run([net.get_outputs()[0].name],
                       {net.get_inputs()[0].name: scaled.transpose(2, 0, 1)[None]})[0][0, 0]
        mask = (pred-pred.min())/max(np.ptp(pred), 1e-6)
        alpha = Image.fromarray(np.uint8(255*np.clip((mask-.06)/.90, 0, 1))).resize(
            frame.size, Image.Resampling.LANCZOS)
    return frame, alpha, geometry


def inline(im):
    buf = io.BytesIO()
    im.save(buf, "PNG")
    return "data:image/png;base64," + base64.b64encode(buf.getvalue()).decode("ascii")


SETUP = """async ({src,mask,rig,settings,width,height})=>{
  const images=await Promise.all([src,mask].map(async url=>{
    const img=new Image();img.src=url;await img.decode();return img
  }));
  const canvas=document.createElement('canvas'),fx=document.createElement('canvas');
  const draw=player(canvas,fx,...images,rig,settings);
  const ctx=canvas.getContext('webgl2');
  const output=document.createElement('canvas');output.width=width;output.height=height;
  const composite=output.getContext('2d',{alpha:false});
  window.nextFrame=([time,blink])=>{
    draw.render(time,null,false,blink,true);
    if(ctx.isContextLost()||ctx.drawingBufferWidth!==width||ctx.drawingBufferHeight!==height)
      throw Error('WebGL 未能按原始尺寸渲染');
    if(!settings.effect)return canvas.toDataURL('image/png').split(',')[1];
    composite.drawImage(canvas,0,0);composite.drawImage(fx,0,0);
    return output.toDataURL('image/png').split(',')[1];
  };
}"""


def render(page, plan):
    n, fps = plan["frames"], plan["fps"]
    bpm = plan["motion"]["blink"]
    blinks = max(1, int(bpm * plan["seconds"] / 60 + .5)) if bpm else 0
    for i in range(n):
        blink = 0.
        if blinks:
            distance = abs((i*blinks/n-.17+.5) % 1 - .5)*n/blinks
            x = max(0., 1-distance/max(1., .146*fps))
            blink = x*x*(3-2*x)
        data = page.evaluate("args=>nextFrame(args)", [5*i/n, blink])
        with Image.open(io.BytesIO(base64.b64decode(data, validate=True)), formats=["PNG"]) as frame:
            yield frame.convert("RGB").tobytes()


def main(cfg):
    home = Path(cfg["home"])
    weights = home/"weights"
    for name, digest in WEIGHTS.items():
        if not (weights/name).is_file():
            print(f"缺少模型 {name}", file=sys.stderr)
            sys.exit(9)
        with (weights/name).open("rb") as f:
            if hashlib.file_digest(f, "sha256").hexdigest() != digest:
                print(f"模型校验失败 {name}", file=sys.stderr)
                sys.exit(9)
    check = cfg.get("check")
    if not check:
        plan = cfg["plan"]
        src, mask, geometry = analyse(plan["input"], weights)
        size = src.size
    with sync_playwright() as pw:
        executable = home/("chromium.exe" if os.name == "nt" else "chromium")
        browser = pw.chromium.launch(executable_path=str(executable.resolve()) if executable.exists() else None,
                                     args=["--enable-unsafe-swiftshader", "--disable-background-networking"])
        try:
            page = browser.new_page(offline=True)
            if not page.evaluate("!!document.createElement('canvas').getContext('webgl2')"):
                raise ValueError("Chromium 无法使用 WebGL 2")
            if check:
                return {"ready": True}
            page.add_script_tag(content=cfg["player"])
            settings = dict(plan["motion"], scene=["original", "city", "green"].index(plan["background"]),
                            effect=["none", "fireflies", "rain"].index(plan["effect"]),
                            bpm=plan["motion"]["blink"],choke=plan.get("choke", 0),soft=plan.get("soft", 20))
            page.evaluate(SETUP, dict(src=inline(src), mask=inline(mask), rig=geometry, settings=settings,
                                      width=size[0], height=size[1]))
            dest = Path(cfg["stage"])
            sys.path.insert(0, str(dest.parent))
            from animate_video import encode_video
            result = encode_video(dest, render(page, plan), plan["fps"], plan["frames"], size, plan["lossless"])
            result["eyesEnabled"] = [bool(e[5]) for e in geometry["eyes"]]
            result["sourceSize"] = list(size)
            return result
        finally:
            browser.close()


if __name__ == "__main__":
    try:
        print(json.dumps(main(json.load(sys.stdin))))
    except Exception as exc:
        sys.exit(f"{type(exc).__name__}: {exc}")
