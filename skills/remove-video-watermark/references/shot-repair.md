# Shot repair checks

## Clean selections

Detect text over time, refine both ends of every interval at full frame rate and exclude fading glyphs, crossfades and tails. Preserve a manifest of original timecodes. If only clean ranges were requested, deliver those ranges. A separate logo pass should affect only the selected material.

## Burned-in text

Preview `vcut repair subtitles source.mp4 output.mp4 --start 12 --end 15 --roi 0,900,1920,180` for an appropriate 1920×1080 source. The file still covers the full timeline. Check the ROI in encoded pixels, then append `--run`. Protect subtitles the user wants to retain. For fixed marks try `--mask box` only within a verified ROI.

Use `--cuts` for missed cuts. `--flow auto` can use RAFT-Small. Compare `classic` or `off` if occlusion produces trails. Inspect reviewRanges and cutFrames. Never borrow through a cut. For moving marks sample frequently enough to catch acceleration and entry or exit. Recheck every text change and fast pan.

## Model choice

Try `--model base` on short or static shots. Compare `sttn-auto` for one line of dialogue and `sttn-det` for known masks, stubborn outlines or logos. Keep method and flow on auto for forced STTN. Check modelStatus, modelWarnings, modelRanges and residualRisk. Process long material serially with `--low-memory`. Sampled driver memory does not bound peak usage.

## Check the patch

With Python 3.10+, FFmpeg and ffprobe, run [check_seams.py](../scripts/check_seams.py) in this skill folder on matching, aligned sources.

```sh
python3 scripts/check_seams.py source.mp4 repaired.mp4 --roi 0 0 448 192 --frames 440
vcut repair colors source.mp4 repaired.mp4
```

The rectangle uses unrotated coded coordinates. Inspect the border at equal scale and in motion. Review the restored interior separately. Watch for a rectangular tint, halos, broken lines, frozen textures, brightness pulses, dialogue loss and altered end cards. Retain the original color tags and compare actual decoded color. Verify audio and subtitle streams, duration and cadence before delivery.
