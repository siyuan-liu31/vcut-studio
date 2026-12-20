# VCut 动漫引擎 · 安装与使用

从 **v0.5.0** 起，`--engine anime` 可以在本地先用 **RIFE 4.26** 补帧，再用 **AnimeVideo V3** 输出 4K。无需安装 Topaz 或 SVFI。基础检索与剪辑可以跳过本页。模型、Python 和 FFmpeg 需单独准备。安装完成后可离线渲染。

[下载 VCut v0.7.0](https://github.com/siyuan-liu31/vcut-studio/releases/tag/v0.7.0) · [三组效果对比和耗时](https://github.com/siyuan-liu31/vcut-studio/tree/main/docs/benchmarks/anime-4k) · [旧引擎](integrations.md#在-mac-上超分与补帧)

## 已经有模型？

可以直接复用。把 `VCUT_ANIME_HOME` 指向包含 `r426/flownet.pkl`、`r426/IFNet_HDv3.py` 和 `anime.pth` 的绝对目录。如果解释器不在这个目录的 `.venv` 下，另设 `VCUT_ANIME_PYTHON` 指向现有 Python 可执行文件。运行 `./vcut deps anime`，通过后直接跳到第 3 步。已有两个原始下载文件时也可以直接运行第 2 步的安装器，无需重新下载。升级 VCut 不会替换模型。

## 1　准备文件

下载平台 ZIP，按发布页的 SHA256SUMS 核对后解压。在含有 `vcut` 或 `vcut.exe`、`tools` 和 `docs` 的目录打开终端。升级时保留原程序，新版可从解压目录直接运行，无需重建索引。仅更新 Codex Skill 不会替换可执行文件。

先安装 [Python 3.12](https://www.python.org/downloads/) 和 [FFmpeg](https://ffmpeg.org/download.html)。确保终端能找到 `ffmpeg`、`ffprobe`，FFmpeg 需含 libx264。接着把下面两个上游原文件放进用户的 Downloads 文件夹，保留 ZIP，勿重新打包。使用前核对上游许可和素材使用范围。

| 模型 | 下载地址 | 保留的文件名 |
| --- | --- | --- |
| RIFE 4.26 | [Practical-RIFE 版本列表](https://github.com/hzwer/Practical-RIFE) · [Google Drive](https://drive.google.com/file/d/1gViYvvQrtETBgU1w8axZSsr7YUuw31uy/view?usp=sharing) · [百度网盘](https://pan.baidu.com/s/1EZsG3IFO8C1e2uRVb_Npgg?pwd=smw8) | `RIFEv4.26_0921.zip` |
| AnimeVideo V3 | [Real-ESRGAN 发布页](https://github.com/xinntao/Real-ESRGAN/releases/tag/v0.2.5.0) · [直接下载权重](https://github.com/xinntao/Real-ESRGAN/releases/download/v0.2.5.0/realesr-animevideov3.pth) | `realesr-animevideov3.pth` |

RIFE 请选择 2024-09-21 的 4.26。下列 SHA-256 来自本版实测的 Google Drive 原始 ZIP 与 GitHub 发布文件。若浏览器自动解压或镜像重新打包，请重新下载原始文件。

```text
c2452dd2b244947d4be580156bbead60d6b72af5736860f7d6b3f99648c9c4cc  RIFEv4.26_0921.zip
b8a8376811077954d82ca3fcf476f1ac3da3e8a68a4f4d71363008000a18b75d  realesr-animevideov3.pth
```

## 2　安装并预检

以下命令使用独立虚拟环境。首次创建时执行一次。已有环境可以跳过创建步骤。模型默认保存在用户目录下的 `.local/share/vcut/anime`，与应用目录分开。安装器校验两个下载文件，只写入指定的三个文件，相同文件会跳过，不覆盖不同内容。

### macOS / Linux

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

看到 `{"ready":["anime"]}` 表示依赖和模型文件预检通过。首次运行建议先用下面的短片验证推理和编码。实机验证环境为 Apple Silicon、Python 3.12、PyTorch 2.16.0、NumPy 2.5.5 和 opencv-python-headless 5.1.0.95。其他平台需确认有兼容的 Python 包。使用 NVIDIA 显卡时按 [PyTorch 安装选择器](https://pytorch.org/get-started/locally/) 为该虚拟环境选择适配的 torch。引擎依次尝试 CUDA、MPS、CPU，CPU 推理会慢得多。

## 3　做一次短片测试

可直接使用自己的静音单镜头，也可以在空目录里用下面一行生成 0.5 秒的测试图案。文件已存在时命令会停止。

```sh
ffmpeg -n -f lavfi -i "testsrc2=size=640x360:rate=8:duration=0.5" -an -c:v libx264 -pix_fmt yuv420p input.mp4
```

在解压目录执行。Windows 请将 `./vcut` 换成 `.\vcut.exe`。第一行只返回计划，检查尺寸、帧数和处理顺序后执行第二行。

```sh
./vcut enhance input.mp4 output.mp4 --engine anime --style 2d
./vcut enhance input.mp4 output.mp4 --engine anime --style 2d --run
ffprobe -v error -show_entries stream=codec_type,width,height,avg_frame_rate,nb_frames -of compact output.mp4
```

用上面的测试图案应得到 **3840 × 2160、60 fps、30 帧**，只有一条视频流。执行回执的 `metrics.device` 显示实际设备。`elapsedSeconds` 包含 Python 启动、模型加载和渲染，不含前置检查及最终校验。评测报告使用独立脚本预热后的计时，两者口径不同。

## 4　处理自己的镜头

| 需求 | 命令示例，均为预检 |
| --- | --- |
| 3D，保留部分原片质感 | `./vcut enhance scene.mp4 scene-4k.mp4 --engine anime --style 3d` |
| 2D，指定接近 60 fps 的分数帧率 | `./vcut enhance scene.mp4 scene-4k.mp4 --engine anime --style 2d --fps 60000/1001` |
| 自选 50% 混合 | `./vcut enhance scene.mp4 half.mp4 --engine anime --style 3d --strength 50` |
| 只补帧，保持尺寸 | `./vcut interpolate scene.mp4 smooth.mp4 --engine anime --style 2d --fps 60` |
| 只超分，保持恒定源帧率 | `./vcut upscale smooth.mp4 final.mp4 --engine anime --style 2d` |

- **执行与音频**　预检后追加 `--run`。仅输出静音 H.264 MP4。输入含音轨时，确认可以静音后在预检和执行两步都加 `--mute`。保留原声轨供剪辑时回填。目标文件必须尚不存在。
- **强度**　2D 默认 100%，3D 和未指定类型默认 70%。70% 表示模型输出占 70%，同帧等尺寸 Lanczos 常规缩放占 30%。`--strength` 可设 0 到 100 的整数，0 跳过超分模型。强度不控制 RIFE。
- **时间与镜头**　通常补到 60 fps，约 23.976 或 29.97 fps 的输入默认转为 60000/1001。高帧率素材默认保持原帧率。没有固定间隔抽帧。2D 模式会合并相邻近重复帧并保留时长。请把硬切分开处理，检查快速遮挡处的重影。有变速曲线时按下节处理。
- **尺寸**　横屏输出 3840 × 2160，竖屏输出 2160 × 3840。等比适配、居中补边。752 × 560 的有效画面为 2900 × 2160。模型原生放大 4 倍，仍不足时用 Lanczos 补到目标尺寸。达到目标尺寸时跳过超分模型。
- **兼容性**　省略 `--engine anime` 将沿用旧引擎。旧的 `enhance` 先 Topaz 超分，再 SVFI 补帧。使用独立模型时，两条分步命令也都需传 `--engine anime`。

## 变速与逐帧取样

本节需要 VCut v0.5.2 或更新版本。`--engine anime` 的 `interpolate` 和 `enhance` 都支持变速。先用 `vcut help interpolate` 确认当前版本。输入为同一镜头的干净片段，按时间线明确指定输出帧率。前两行分别预检半速和定长变速。后两行演示复用同一映射表，先准备下方的 points.csv 和至少 24 帧的 shot.mp4。预检不会生成文件，须先在第三行加 `--run` 生成静音预览及 CSV，确认预览后才能运行第四行预检。确认静音输出后再加 `--run` 渲染 4K。

```sh
vcut interpolate shot.mp4 slow.mp4 --engine anime --speed 0.5 --fps 60
vcut interpolate shot.mp4 ramp.mp4 --engine anime --style 2d --curve fast-slow --frames 26 --fps 60
vcut interpolate shot.mp4 preview.mp4 --engine anime --style 2d --curve points.csv --fps 60
vcut enhance shot.mp4 final.mp4 --engine anime --style 2d --curve preview.mp4.curve.csv --fps 60
```

- `--speed` 是正倍率，2 为二倍速，0.5 为半速。时长按输出帧率取整。不能与其他变速参数混用。
- `--frames` 单用时将整段等速调整到指定帧数。也可搭配 `--curve linear`、`fast-slow`、`slow-fast`、`fast-slow-fast`。后三种分别为先快后慢、先慢后快、两端快中间慢，对齐首尾实际源帧。不指定帧数时按原时长取整。
- `--curve points.csv` 可按动作锁定落点。用 UTF-8 两列表格，第一列成片帧从 0 严格递增，末帧也输出，不再传 `--frames`。第二列用 `source_frame` 指定从 0 开始的源帧，可带小数，或用 `source_seconds` 指定相对第一帧的秒数，须小于片段时长。默认源位置只能前进或停留。启用双向映射、回放或独立运镜见[动效说明](motion.md)。单镜最多 250000 帧，输入表不超过 16 MiB。

例如以下 points.csv 使用从 0 开始的帧号。成片帧号 8 至 11 均取源帧 12，末帧取源帧 23，合计输出 26 帧。

```csv
output_frame,source_frame
0,0
8,12
11,12
25,23
```

按真实时间戳换算，用单调三次插值补全控制点之间的时间，逐帧表则直接沿用。快段跳过不用的帧，慢段按目标时间用 RIFE 补间，定格复用同一画面。2D 可合并近重复画面，3D 和未知风格保留原帧时间。如果要严格保留细小的原画变化，可用 unknown 并按需指定超分强度。硬切请先分镜。质量与速度需用实际素材复核。

`interpolate` 保留原尺寸，`enhance` 只对选中的画面做 4K 处理。两者均保存 `输出文件.mp4.curve.csv`，记录每一帧请求的源秒数。复用时保持同一源片、裁切起点、风格和输出帧率。视频和表格任一已存在即停止。成功回执中，`sourceFramesKept`、`inserted`、`reusedFrames` 分别统计直接使用的原画、推理生成的帧和复用帧。剪映中按 1 倍速回填，原音轨独立保留。此命令不读取剪映曲线或写入时间线。

## 排错

| 现象 | 检查方法 |
| --- | --- |
| 不认识 `--engine` | 运行解压目录里的 `./vcut version`，需为 0.5.0 或以上，变速需 0.5.2 或以上。检查 PATH 是否指向旧版。 |
| `E_DEP` 或缺少 Python 包 | 运行 `./vcut deps anime`，核对缺项。自定义 `VCUT_ANIME_HOME` 和 `VCUT_ANIME_PYTHON` 时均用绝对路径，换终端后需要重新设置或加入个人环境配置。 |
| 校验失败 | 核对原始下载文件及版本。运行目录下应有 `r426/flownet.pkl`、`r426/IFNet_HDv3.py` 和 `anime.pth`。不要编辑网络定义的换行或绕过校验。 |
| 缺少编码器、推理或写入失败 | 查回执的 `work` 目录中的 `anime.log`。检查 libx264、显存、剩余空间和输出磁盘是否支持硬链接。使用偶数宽高、方形像素、无旋转的逐行 SDR 视频。 |
| 需要保留诊断信息 | 加 `--keep-work`。日志可能有本机路径，分享前请脱敏。 |
