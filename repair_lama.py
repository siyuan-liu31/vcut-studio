"""Offline LaMa fallback for manually approved residual masks."""
import hashlib
import io
import json
import os
from pathlib import Path
import sys
import tempfile

import cv2
import numpy as np
import torch

SHA256 = '7ba7aa7ac37a4d41fdbbeba3a2af7ead18058552997e3a3cd1a3b2210c9e6b4c'


def inputs(frame, mask):
    if frame.is_file() and mask.is_file():
        return [(frame, mask)]
    if not frame.is_dir() or not mask.is_dir():
        raise ValueError('提供一对 PNG 或两个有同名 PNG 的目录')
    names = sorted(p.name for p in frame.glob('*.png') if p.is_file())
    if not names or names != sorted(p.name for p in mask.glob('*.png') if p.is_file()):
        raise ValueError('帧和遮罩目录中的 .png 名称需一一对应')
    return [(frame/n, mask/n) for n in names]


def read_pair(f, m):
    def png(p):
        with p.open('rb') as src:
            if src.read(8) != b'\x89PNG\r\n\x1a\n':
                raise ValueError('需要 PNG')
        return cv2.imread(str(p), cv2.IMREAD_UNCHANGED)
    img, mask = png(f), png(m)
    if (img is None or mask is None or img.ndim != 3 or img.shape[2] != 3
            or mask.shape != img.shape[:2] or img.dtype != np.uint8 or mask.dtype != np.uint8):
        raise ValueError(f'{f.name} 需要 8 位 RGB 画面和同尺寸灰度遮罩')
    return img, (mask >= 128).astype(np.uint8)


def bounds(mask):
    x,y,w,h = cv2.boundingRect(mask)
    if w*h == 0:
        return None
    if w*h == mask.size and mask.all():
        raise ValueError('整帧均被遮挡，缺少上下文')
    roi = np.s_[max(0,y-64):y+h+64, max(0,x-64):x+w+64]
    if mask[roi].size > 2100000:
        raise ValueError('请按字幕行分块，含四周 64 像素的上下文不超过 210 万像素')
    return roi


def render(img, mask, model, device):
    roi = bounds(mask)
    if roi is None:
        return img
    h,w = mask[roi].shape
    def padded(arr):
        return cv2.copyMakeBorder(arr, 0, -h%8, 0, -w%8, cv2.BORDER_REFLECT)
    x = torch.from_numpy(padded(img[roi][:,:,::-1])).permute(2,0,1)[None].float().div_(255)
    y = torch.from_numpy(padded(mask[roi]))[None,None].float()
    with torch.inference_mode():
        out = model(x.to(device), y.to(device))[0,:,:h,:w].cpu()
    if out.shape != (3,h,w) or not torch.isfinite(out).all():
        raise ValueError('模型输出错误')
    bgr = out.permute(1,2,0).mul(255).round().clamp(0,255).byte().numpy()[:,:,::-1]
    selected = mask[roi].astype(bool)
    img[roi][selected] = bgr[selected]
    return img


def run(args):
    weights = Path(args[0]).read_bytes()
    if hashlib.sha256(weights).hexdigest() != SHA256:
        raise ValueError('big-lama.pt SHA-256 不符')
    if len(args) == 1:
        return dict(ready=True)
    frame, mask, dst = map(Path,args[1:4])
    pairs = inputs(frame,mask)
    batch = frame.is_dir()
    if not batch and dst.suffix.lower() != '.png':
        raise ValueError('输出须为 PNG')
    if os.path.lexists(dst):
        raise FileExistsError(dst)
    masked = 0
    for f, m in pairs:
        _, area = read_pair(f, m)
        bounds(area)
        masked += int(area.sum())
    result = dict(frames=len(pairs), maskedPixels=masked, output=str(dst), run=args[4]=='run')
    if not result['run']:
        return result
    device = 'mps' if torch.backends.mps.is_available() else 'cpu'
    model = torch.jit.load(io.BytesIO(weights), map_location='cpu').eval().to(device)
    if batch:
        dst.mkdir(mode=0o700)
    created = []
    try:
        with tempfile.TemporaryDirectory(dir=dst.parent) as tmp:
            for f,m in pairs:
                img = render(*read_pair(f,m), model, device)
                output = dst/f.name if batch else dst
                part = Path(tmp)/'frame.png'
                if not cv2.imwrite(str(part), img):
                    raise OSError('写入失败')
                os.link(part,output)
                created.append(output)
                part.unlink()
    except Exception:
        for p in created:
            p.unlink(missing_ok=True)
        if batch:
            dst.rmdir()
        raise
    return dict(result,device=device)


if __name__ == '__main__':
    try:
        print(json.dumps(run(sys.argv[1:])))
    except Exception as exc:
        sys.exit(str(exc))
