# Match a reference or save a color style

[Chinese guide](color.md) · [Finishing](anime.en.md)

For a short constant-rate SDR target and a reference clip, start with `vcut deps color`. Use FFmpeg and ffprobe. Basic matching works without downloaded weights. The optional vision models help select similar images.

## Local styles

```sh
vcut color style list
vcut color style save Night --reference ref.mp4 --run
vcut color preview shot.mp4 --style Night --output review.html --run
vcut color apply shot.mp4 --style Night --output graded.mp4 --run
```

Open the HTML locally. Compare strengths on different shots, including skin, sky and dark areas. Avoid double grading a master. Use a fresh name to preserve a successful style. Import an approved recipe with `vcut color style save Approved --grade look.json --run`. Choose a default explicitly with `vcut color style default Night --run`. Remove that preference with `vcut color style clear-default --run`. The library starts empty. A default is used only when the command has no explicit source. Keep private paths and references out of public bundles.

## Select a reference window

```sh
vcut color preview shot.mp4 --reference ref.mp4 --ref-range 2.15:2.85 --variants 4 --output compare.html --run
vcut color match shot.mp4 --reference ref.mp4 --ref-range 2.15:2.85 --strength 50 --output look.json --run
vcut color apply shot.mp4 --grade look.json --output result.mp4 --run
```

Omit the range for automatic selection. Inspect the chosen reference frames. Watch cut boundaries, temporal smoothing, highlights and saturated colors. An adaptive recipe can change with the target shot. For a portable fixed LUT create a static match with `--static` and export it with `vcut color lut fixed.json --output look.cube --run`. A cube cannot express temporal or local adaptation.

## Optional vision models

Use `vcut deps vision` first. With `--vision full` the matcher uses semantic features, layout and subject evidence where available. When no reliable person box is available inspect the composition manually. Reference features are cached locally. A new target still needs analysis. On macOS the default cache is under ~/Library/Caches/vcut/color/. Preflight leaves it unchanged.

Download [CLIP INT8](https://huggingface.co/Xenova/clip-vit-base-patch32/resolve/6b7c523703ae26e39be4b03774966f8571c7f523/onnx/vision_model_int8.onnx) and [YOLOX-Tiny](https://github.com/Megvii-BaseDetection/YOLOX/releases/download/0.1.1rc0/yolox_tiny.onnx) separately to Downloads and check upstream terms. Run the installer from the package root.

```sh
export VCUT_VISION_HOME="$HOME/.local/share/vcut/vision"
python3.12 -m venv "$VCUT_VISION_HOME/.venv"
"$VCUT_VISION_HOME/.venv/bin/python" -m pip install numpy pillow onnxruntime
"$VCUT_VISION_HOME/.venv/bin/python" tools/install_vision.py ~/Downloads/vision_model_int8.onnx ~/Downloads/yolox_tiny.onnx
vcut deps vision
```

On Windows use PowerShell.

```powershell
$env:VCUT_VISION_HOME = Join-Path $HOME ".local/share/vcut/vision"
$python = Join-Path $env:VCUT_VISION_HOME ".venv/Scripts/python.exe"
py -3.12 -m venv (Join-Path $env:VCUT_VISION_HOME ".venv")
& $python -m pip install numpy pillow onnxruntime
& $python tools/install_vision.py "$HOME/Downloads/vision_model_int8.onnx" "$HOME/Downloads/yolox_tiny.onnx"
vcut deps vision
```

```sh
vcut color match shot.mp4 --reference ref.mp4 --vision full --output vision.json --run
vcut color preview shot.mp4 --grade vision.json --output vision.html --run
```

Keep the approved JSON and exact source selection. Inspect the processed movie for exposure jumps and unstable references at normal playback speed.
