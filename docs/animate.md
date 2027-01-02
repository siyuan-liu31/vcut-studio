# Animate one anime portrait · 动态立绘

VCut 0.10.0 writes silent MP4 files. It uses the MADO renderer, CPU inference and an offline browser. It requires no account. Only use images you have permission to animate.

```sh
vcut help animate
vcut deps animate
vcut animate portrait.png green.mp4
vcut animate portrait.png green.mp4 --run
vcut animate portrait.png source.mp4 --background original --fps 24 --seconds 5 --run
vcut animate portrait.png master.mp4 --lossless --run
vcut animate saved.webp edit.mp4 --from-webp --run
```

The motion cycle lasts five seconds. Changing `--seconds` changes the clip length without retiming the motion. Blinks are rounded to the nearest whole count for the entire clip, so short clips may have no blinks. Specify the output path once.

Without `--run` the command checks paths and options only. Input must contain one face. On success check `result.verifiedFrames`, `width`, `height`, `fps`, `pixelFormat` and, for a new animation, `eyesEnabled`. Choose a fresh path. Existing files are preserved.

## Setup · 环境

Use Python 3.12 and FFmpeg with ffprobe, libx264 and optionally libx264rgb. Use a dedicated virtual environment. Setup needs network access on a fresh machine. Rendering uses local files. The three pretrained models are separate downloads. Review their terms before distribution.

```sh
export VCUT_MADO_HOME="$HOME/.local/share/vcut/mado"
mkdir -p "$VCUT_MADO_HOME/weights"
python3.12 -m venv "$VCUT_MADO_HOME/.venv"
python="$VCUT_MADO_HOME/.venv/bin/python"
"$python" -m pip install anime-face-detector==0.1.0 onnxruntime==1.32.0 pillow==13.0.0 playwright==1.66.1
"$python" -m playwright install --only-shell chromium
```

Place these files in the weights directory. The worker checks SHA-256 before loading. On Windows use the environment's Scripts/python.exe. A local Chromium executable or symlink at `$VCUT_MADO_HOME/chromium` (chromium.exe on Windows) takes precedence over Playwright's browser.

| File | Source |
| --- | --- |
| yolov3.safetensors | [YOLOv3 model.safetensors](https://huggingface.co/hysts/anime-face-detector-yolov3) |
| hrnetv2.safetensors | [HRNetV2 model.safetensors](https://huggingface.co/hysts/anime-face-detector-hrnetv2) |
| isnet-anime.onnx | [ISNet Anime](https://github.com/danielgatis/rembg/releases/download/v0.0.0/isnet-anime.onnx) |

## 选择参数

VCut 0.10.0 只输出无声 MP4。默认 5 秒、20 fps，纯绿背景。剪映兼容模式使用 H.264、YUV 4:2:0、CRF 6。奇数边复制最外侧像素补到偶数，编码时颜色可能略有变化。需要精确保留渲染后的每个 RGB 像素时使用 `--lossless`，先核实播放器支持 H.264 RGB。两种模式均不缩放。

- 支持单人静态 PNG、JPEG、WebP，20 MiB 以内，最多 3000 万像素，长边最多 8192。硬件无法原尺寸渲染时停止。自动分割可能漏掉细发或误判遮挡，不能恢复真实背面。
- `--background green` 以 #00FF00 合成并关闭前景特效。用 `--choke 0.5` 减少杂边，负值扩边。可调范围为 −2 到 3 像素。`--soft 20` 为默认柔化值。合成时从视频空白绿区取色。人物身上的纯绿也可能被抠掉。
- `--background original` 保留原场景，`--background city` 换成暮色城市。这两种背景支持 `--effect rain` 或 `--effect fireflies`。
- 头部、呼吸、发梢等动作以 5 秒为周期，改变导出时长不会改变动作速度。
- 眨眼 `--blink 14` 为每分钟次数，按整段时长四舍五入，短片可能为 0 次。设为 0 可关闭。视线、头部、呼吸、发梢、嘴部默认分别为 `--gaze 64 --sway 46 --breath 60 --hair 48 --talk 0`。各项可设 0 至 100。嘴部微动不做语音同步。
- `--from-webp` 用于已有恒帧率动图，保留原帧序及时长。上限 512 MiB、1800 帧、长边 4096、1 至 120 fps。此路径只依赖上述环境中的 Pillow 和 FFmpeg 工具，不使用模型。可配合 `--lossless`。
