"""Validate a previously downloaded Big-LaMa, RAFT-Small or STTN model before local installation."""

import argparse
import hashlib
import os
import tempfile
from pathlib import Path

DIGEST = "7ba7aa7ac37a4d41fdbbeba3a2af7ead18058552997e3a3cd1a3b2210c9e6b4c"


RAFT = "01064c6dba73b0fc9fc8edf772248560a00a3acfd62ac6677e9eeebad9680e27"


STTN = {
    "sttn-det": "25b0c2c30042d82efd1893bd42ec726764262d94115393a1718f8d65d2a7817b",
    "sttn-auto": "c8408c9dd1300bd7000ea3a81b8236db89d9c0f185837781e38283c1e464675b",
}


def install(src, raft=False, sttn=None):
    folder = Path.home() / ".local/share/vcut/repair"
    folder.mkdir(mode=0o700, parents=True, exist_ok=True)
    dst = folder / ("raft-small.pth" if raft else "big-lama.pt")
    expected = RAFT if raft else DIGEST
    if sttn:
        expected = STTN[sttn]
        dst = folder / (sttn + ".pth")
    digest = hashlib.sha256()
    with tempfile.TemporaryDirectory(dir=folder) as tmp:
        part = Path(tmp) / dst.name
        with src.open("rb") as f, part.open("xb") as out:
            while block := f.read(1024 * 1024):
                digest.update(block)
                out.write(block)
        if digest.hexdigest() != expected:
            raise ValueError("模型 SHA-256 不匹配")
        os.link(part, dst)
    return dst


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("weights", type=Path)
    choice = parser.add_mutually_exclusive_group()
    choice.add_argument("--sttn", choices=STTN)
    choice.add_argument("--raft", action="store_true", help="install RAFT-Small")
    args = parser.parse_args()
    try:
        print(install(args.weights, args.raft, args.sttn))
    except (ValueError, OSError) as exc:
        parser.error(str(exc))
