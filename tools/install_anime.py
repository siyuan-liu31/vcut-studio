"""Offline, non-destructive installer for the two VCut anime model downloads."""
import argparse
import hashlib
import os
from pathlib import Path
import sys
from zipfile import BadZipFile, ZipFile

RIFE_ZIP = "c2452dd2b244947d4be580156bbead60d6b72af5736860f7d6b3f99648c9c4cc"
ANIME_PTH = "b8a8376811077954d82ca3fcf476f1ac3da3e8a68a4f4d71363008000a18b75d"


def verify(data, expected, path):
    if hashlib.sha256(data).hexdigest() != expected:
        raise ValueError(f"SHA-256 mismatch: {path}. Check the version and original download.")


def install(home, rife, anime):
    from io import BytesIO

    if not home.is_absolute():
        raise ValueError("Use an absolute VCUT_ANIME_HOME path.")
    archive = rife.read_bytes()
    verify(archive, RIFE_ZIP, rife)
    weights = anime.read_bytes()
    verify(weights, ANIME_PTH, anime)
    # Never unpack paths or import Python modules from the supplied archive.
    with ZipFile(BytesIO(archive)) as z:
        targets = {
            home / "r426/flownet.pkl": z.read("train_log/flownet.pkl"),
            home / "r426/IFNet_HDv3.py": z.read("train_log/IFNet_HDv3.py"),
            home / "anime.pth": weights,
        }
    if (home / "r426").is_symlink():
        raise ValueError("Refusing to write through an r426 symlink.")
    pending = []
    for path, data in targets.items():
        if path.is_symlink() or (path.exists() and (not path.is_file() or path.read_bytes() != data)):
            raise ValueError(f"Refusing to replace {path}. Use a new VCUT_ANIME_HOME.")
        if not path.exists():
            pending.append(path)
    for path in pending:
        path.parent.mkdir(parents=True, exist_ok=True)
        with path.open("xb") as output:
            output.write(targets[path])
    print(f"Verified 3 files in {home}, added {len(pending)}. Next: vcut deps anime")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("rife", type=Path, help="Original RIFEv4.26_0921.zip")
    parser.add_argument("anime", type=Path, help="Original realesr-animevideov3.pth")
    args = parser.parse_args()
    root = os.environ.get("VCUT_ANIME_HOME") or Path.home() / ".local/share/vcut/anime"
    try:
        install(Path(root), args.rife, args.anime)
    except (OSError, ValueError, BadZipFile, KeyError) as exc:
        sys.exit(f"Installation stopped: {exc}")
