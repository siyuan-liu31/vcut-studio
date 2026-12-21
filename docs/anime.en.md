# Offline interpolation and 4K upscaling

[Chinese guide](anime.md) · [Motion](motion.en.md) · [Timing measurements and clips](https://github.com/siyuan-liu31/vcut-studio/tree/v0.7.1/docs/benchmarks/anime-4k)

Run `vcut deps anime` first. If it passes, skip installation. Upgrading the CLI leaves the model directory in place. Point `VCUT_ANIME_HOME` at the absolute directory containing `anime.pth`, `r426/flownet.pkl` and `r426/IFNet_HDv3.py`. Set `VCUT_ANIME_PYTHON` if you keep the interpreter outside its .venv.

## Install once

Extract a verified release archive and work from the folder containing tools and the executable. Install Python 3.12, FFmpeg with libx264 and ffprobe. Obtain the original files from the upstream projects. Check the applicable model licenses. No weights ship in this package.

| Model | Original download in Downloads |
| --- | --- |
| [Practical-RIFE 4.26](https://github.com/hzwer/Practical-RIFE) | [RIFEv4.26_0921.zip](https://drive.google.com/file/d/1gViYvvQrtETBgU1w8axZSsr7YUuw31uy/view?usp=sharing) dated 2024-09-21. Keep the ZIP intact. |
| [Real-ESRGAN AnimeVideo V3](https://github.com/xinntao/Real-ESRGAN/releases/tag/v0.2.5.0) | [realesr-animevideov3.pth](https://github.com/xinntao/Real-ESRGAN/releases/download/v0.2.5.0/realesr-animevideov3.pth) |

The installer validates the original files and refuses conflicting contents. Expected SHA-256 values follow.

```text
c2452dd2b244947d4be580156bbead60d6b72af5736860f7d6b3f99648c9c4cc  RIFEv4.26_0921.zip
b8a8376811077954d82ca3fcf476f1ac3da3e8a68a4f4d71363008000a18b75d  realesr-animevideov3.pth
```

### macOS and Linux

```sh
./vcut version
ffprobe -version
ffmpeg -hide_banner -encoders | grep libx264
export VCUT_ANIME_HOME="$HOME/.local/share/vcut/anime"
python3.12 -m venv "$VCUT_ANIME_HOME/.venv"
PY="$VCUT_ANIME_HOME/.venv/bin/python"
"$PY" -m pip install torch numpy opencv-python-headless
"$PY" -I tools/install_anime.py "$HOME/Downloads/RIFEv4.26_0921.zip" "$HOME/Downloads/realesr-animevideov3.pth"
./vcut deps anime
```

### Windows PowerShell

```powershell
.\vcut.exe version
ffprobe -version
ffmpeg -hide_banner -encoders | Select-String libx264
$env:VCUT_ANIME_HOME = Join-Path $HOME ".local\share\vcut\anime"
py -3.12 -m venv "$env:VCUT_ANIME_HOME\.venv"
$python = Join-Path $env:VCUT_ANIME_HOME ".venv\Scripts\python.exe"
& $python -m pip install torch numpy opencv-python-headless
& $python -I tools\install_anime.py "$HOME\Downloads\RIFEv4.26_0921.zip" "$HOME\Downloads\realesr-animevideov3.pth"
.\vcut.exe deps anime
```

The runtime tries CUDA, MPS and CPU in order. Choose a compatible PyTorch build for the GPU. Verify inference on a short sample first. Only use trusted model code and weights.

## Reproducible smoke test

Use an empty output location. On Windows replace `./vcut` with `.\vcut.exe`. The first VCut command prints the plan. The second creates the silent file.

```sh
ffmpeg -n -f lavfi -i "testsrc2=size=640x360:rate=8:duration=0.5" -an -c:v libx264 -pix_fmt yuv420p input.mp4
./vcut enhance input.mp4 output.mp4 --engine anime --style 2d
./vcut enhance input.mp4 output.mp4 --engine anime --style 2d --run
ffprobe -v error -show_entries stream=width,height,r_frame_rate,nb_frames output.mp4
```

Expect 3840×2160, 60 fps and 30 frames. Actual processing time depends on the device and input. Keep the soundtrack separately. Audio-bearing input requires explicit `--mute`. Use progressive, square-pixel SDR footage without rotation metadata. Work on individual shots. Avoid interpolating through a cut.

## Which command?

- `interpolate` keeps dimensions. `upscale` keeps the constant source rate. `enhance` runs RIFE 4.26 at source size and then AnimeVideo V3. Always specify `--engine anime` for this pipeline.
- UHD is a fixed canvas. The content keeps its aspect ratio with centered padding. Very small inputs may need additional Lanczos scaling. Upscaling cannot recover verified ground truth.
- `--style 2d` defaults to 100% model output. 3D and unspecified styles use 70% model output plus 30% conventional resizing. `--strength 0..100` controls the blend. Model weights stay unchanged.
- Inspect eyelids, hair, fingers and rapid occlusions at full speed and frame by frame. For bad results check source sampling before increasing output resolution.

## Speed ramps

```sh
vcut interpolate input.mp4 draft.mp4 --engine anime --style 2d --curve fast-slow --frames 26 --fps 60 --draft --run
vcut enhance input.mp4 master.mp4 --engine anime --style 2d --curve draft.mp4.curve.csv --fps 60 --run
```

A draft samples nearest frames. Use the original or an approved matching native grade for finishing. CSV output_frame starts at zero and increases strictly. Pair it with source_frame or source_seconds. The inclusive final output point sets length. Equal positions hold a pose. Decreasing positions require `--bidirectional`. A time map omits camera transforms. Reuse the motion JSON when applicable. Keep both output and sidecar paths fresh. Check the device, inserted frames, output time and padding in the result.
