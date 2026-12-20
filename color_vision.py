"""Read RGB keyframes from FFmpeg. Return compact features, never pixels."""
import base64
import json
from pathlib import Path
import sys

import numpy as np
import onnxruntime as ort
from PIL import Image, ImageOps

home, mode, width, height = sys.argv[1:]
width, height = int(width), int(height)


def model(name):
    opts = ort.SessionOptions()
    opts.intra_op_num_threads = 3
    opts.inter_op_num_threads = 1
    return ort.InferenceSession(str(Path(home)/name), opts, providers=["CPUExecutionProvider"])


def normalize(rgb, mean, std):
    x = (np.asarray(rgb, np.float32)/255 - np.float32(mean))/np.float32(std)
    return np.ascontiguousarray(x.transpose(2, 0, 1)[None])


def encode(x):
    return base64.b64encode(np.rint(x).astype(np.int8).tobytes()).decode("ascii")


def features(im):
    # Keep off-centre content in wide and portrait shots.
    tile = ImageOps.pad(im, (224, 224), Image.Resampling.BICUBIC, color=(123, 117, 104))
    x = normalize(tile, (.48145466, .45782750, .40821073), (.26862954, .26130258, .27577711))
    vec = clip.run(["image_embeds"], {"pixel_values": x})[0][0]
    row = {"embedding": encode(127 * vec/np.linalg.norm(vec))}
    if mode == "full":
        gray = np.asarray(im.convert("L").resize((96, 96)), np.float32)
        dy, dx = np.gradient(gray)
        mass = np.hypot(dx, dy) + .15*np.abs(gray-gray.mean()) + 1
        cells = mass.reshape(4, 24, 4, 24).sum((1, 3))
        row["layout"] = encode(127*cells/cells.sum())
        box = person(im)
        if box:
            row["person"] = box
    return row


def person(im):
    # The pinned YOLOX-Tiny export takes raw BGR and top-left padding.
    tile = Image.new("RGB", (416, 416), (114, 114, 114))
    tile.paste(im)
    x = np.ascontiguousarray(np.asarray(tile,np.float32)[:,:,::-1].transpose(2,0,1)[None])
    out = det.run(["output"], {"images": x})[0][0]
    scores = out[:, 4]*out[:, 5]
    best, box = 0, None
    # Only one primary person is needed. Rank overlapping proposals together.
    for i in np.flatnonzero(scores >= .35):
        cx, cy = (out[i, :2]+grid[i])*stride[i]
        w, h = np.exp(out[i, 2:4])*stride[i]
        l, r = np.clip([(cx-w/2)/width, (cx+w/2)/width], 0, 1)
        t, b = np.clip([(cy-h/2)/height, (cy+h/2)/height], 0, 1)
        rank = scores[i]*np.sqrt((r-l)*(b-t))
        if rank > best:
            best = rank
            box = [round(float(a), 5) for a in ((l+r)/2, (t+b)/2, r-l, b-t, scores[i])]
    return box


clip = model("clip.onnx")
if mode == "full":
    det = model("det.onnx")
    grid = np.concatenate([np.indices((n, n))[::-1].reshape(2, -1).T for n in (52, 26, 13)])
    stride = np.repeat([8, 16, 32], [52**2, 26**2, 13**2])
while data := sys.stdin.buffer.read(width*height*3):
    print(json.dumps(features(Image.frombytes("RGB", (width, height), data))), flush=True)
