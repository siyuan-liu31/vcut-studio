"""Verify and install local CLIP and YOLOX files. Never fetch weights."""
import argparse
import hashlib
import os
from pathlib import Path
import shutil
import tempfile

MODELS = {
    "clip.onnx": "0ab0c1b3ace708e539633af1744d5a95247fe4e14d3e08ff197ef82a6cb9bd93",
    "det.onnx": "427cc366d34e27ff7a03e2899b5e3671425c262ea2291f88bb942bc1cc70b0f7",
}


def check(path, expected):
    with path.open("rb") as f:
        if hashlib.file_digest(f, "sha256").hexdigest() != expected:
            raise ValueError(f"SHA-256 mismatch: {path}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("clip", type=Path)
    parser.add_argument("det", type=Path)
    args = parser.parse_args()
    home = Path(os.environ.get("VCUT_VISION_HOME") or Path.home()/".local/share/vcut/vision")
    sources = dict(zip(MODELS, (args.clip, args.det)))
    home.mkdir(parents=True, exist_ok=True)
    for name, sha in MODELS.items():
        check(sources[name], sha)
        if (home/name).exists():
            check(home/name, sha)
    for name, sha in MODELS.items():
        dest = home/name
        if not dest.exists():
            # Verify the copy before exposing it. Interruptions leave the
            # final name free for a retry. A concurrent install cannot clobber it.
            with tempfile.TemporaryDirectory(dir=home) as tmp:
                staged = Path(tmp)/name
                with sources[name].open("rb") as src, staged.open("xb") as out:
                    shutil.copyfileobj(src, out)
                check(staged, sha)
                try:
                    os.link(staged, dest)
                except FileExistsError:
                    check(dest, sha)
        print(dest)
