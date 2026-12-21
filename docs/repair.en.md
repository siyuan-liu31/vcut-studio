# Repair text and logos locally

[Chinese guide](repair.md) · [Overlay repair skill](../skills/remove-video-watermark/SKILL.md)

Use authorized footage. Keep the original, frame rate, dimensions and audio. Identify selectable subtitles first. A soft track can be disabled or removed without reconstructing pixels. Burned-in text and logos need image repair. For naturally clean footage use [shot selection](../skills/remove-video-watermark/references/shot-repair.md).

## Environment

Run `vcut deps repair ocr lama` first. Automatic text detection uses Swift and macOS Vision. On other platforms use a known pixel rectangle. The following example uses uv to create an isolated environment when none exists. A spatial repair with a known region can work without model weights.

```sh
uv venv --python 3.12 "$HOME/.local/share/vcut/repair/.venv"
uv pip install --python "$HOME/.local/share/vcut/repair/.venv/bin/python" av==16.1.0 torch==2.9.1 numpy==2.2.6 opencv-python-headless==4.12.0.88
```

## Inspect before writing

```sh
vcut repair subtitles input.mp4 clean.mp4
vcut repair watermark input.mp4 logo.mp4 --roi 22,18,180,64 --mask box
vcut repair both input.mp4 restored.mp4
```

Review ranges, adjust coordinates to the coded frame and append `--run` to the chosen command. `--start` and `--end` restrict the repair while retaining the full timeline. Subtitle removal normally drops separate subtitle streams. Use `--tracks keep` to retain them. Protect important areas with `--protect`. Sample more densely with `--sample-fps` for quick changes. On macOS inspect all frames of a short region with `vcut repair ocr input.mp4 --start 12 --end 13 --fps 0 --roi 0,900,1920,180`.

## Optional models

Obtain the exact upstream weights, verify permissions and use the tools in the package root. Install only what you need. The installer checks pinned hashes. The runtime does not download them.

- [Big-LaMa](https://huggingface.co/okaris/simple-lama/resolve/d5706085cdbdd5eb72503fdcd9fa648e952cfa53/big-lama.pt) fills masked holes.
- [STTN models](https://github.com/YaoFANGUK/video-subtitle-remover/tree/66241f64c1be5ea6673bb33d10862324258e97ad/backend/models) support subtitles and supplied masks. Keep the two weights distinct.
- [RAFT-Small](https://download.pytorch.org/models/raft_small_C_T_V2-01064c6d.pth) supports optical flow. Use matching TorchVision with the environment above.

```sh
python3 tools/install_repair.py /path/to/big-lama.pt
python3 tools/install_repair.py --sttn sttn-auto /path/to/infer_model.pth
python3 tools/install_repair.py --sttn sttn-det /path/to/sttn.pth
uv pip install --python "$HOME/.local/share/vcut/repair/.venv/bin/python" torchvision==0.24.1
python3 tools/install_repair.py --raft /path/to/raft_small_C_T_V2-01064c6d.pth
vcut deps lama sttn raft
```

Start with automatic selection. Compare base for short or static shots, sttn-auto for dialogue, sttn-det for known masks and lama for separate inpainting. Forced STTN requires auto method and flow. For memory pressure use `--low-memory` and run one job at a time. Sampled driver memory is not a peak bound.

## Watch the seams

Check cutFrames and reviewRanges. Add missing cut boundaries with `--cuts 90,155`. Compare `--flow auto`, classic or off for smearing around foreground motion. Inspect modelWarnings, modelCounts, modelRanges, operations, colorCheck and residualRisk. Check first and last changed frames and the surrounding scene. Run `vcut repair colors input.mp4 restored.mp4`. Compare the decoded result and the sound, including end cards, before declaring success.
