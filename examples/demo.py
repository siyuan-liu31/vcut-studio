"""Generate two silent test clips, match a frame and cut the selected clip offline."""

import argparse
import json
import os
from pathlib import Path
import subprocess
import tempfile


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bin", default="vcut", help="vcut executable")
    parser.add_argument("--output", type=Path, default=Path("vcut-demo.mp4"))
    args = parser.parse_args()
    dest = args.output.absolute()
    if os.path.lexists(dest):
        parser.error(f"{dest} already exists. Choose another --output.")
    with tempfile.TemporaryDirectory(prefix="vcut-demo-") as d:
        root = Path(d)
        clips = root / "clips" / "coast"
        clips.mkdir(parents=True)
        env = dict(os.environ, VCUT_INDEX_DIR=str(root / "indexes"))

        def run(*words):
            raw = subprocess.check_output([args.bin, *words], env=env)
            return json.loads(raw)

        for name, pattern in [("IMG_0042", "testsrc2=s=320x180:r=24:d=4"),
                              ("IMG_0043", "color=c=blue:s=320x180:r=24:d=4")]:
            subprocess.run(["ffmpeg", "-v", "error", "-nostdin", "-n", "-f", "lavfi",
                            "-i", pattern, "-an", "-c:v", "libx264", str(clips / (name + ".mp4"))],
                           check=True)

        run("index", str(clips.parent), "--name", "trip", "--visual")
        candidate = run("find", "coast", "0042", "--index", "trip")["items"][0]
        print("1. Find   ", Path(candidate["path"]).name)
        run("tag", candidate["id"], "--index", "trip", "--add", "pick")
        reference = str(root / "still.png")
        run("media", "frame", candidate["path"], "2", reference)
        match = run("similar", reference, "--index", "trip", "--limit", "1")["items"][0]
        if match["id"] != candidate["id"]:
            raise RuntimeError("The matching clip was not ranked first")
        print("2. Match  ", Path(match["path"]).name)
        result = run("media", "cut", match["path"], "2:3,0:1", str(dest))
        if abs(float(result["duration"]) - 2) > .1 or "audio" in result:
            raise RuntimeError("Unexpected duration or audio in output")
        print("3. Cut    ", dest.name, "· 2.00 s")


if __name__ == "__main__":
    main()
