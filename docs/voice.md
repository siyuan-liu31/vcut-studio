# 本地歌曲换音色

`vcut voice convert` 把已有演唱转换为参考音色。默认先用 Kim Vocal 2 分离人声，再用 Seed-VC 保留原曲音高走势并转换音色，最后对齐人声、匹配音量，混回原曲中分离出的立体声伴奏。分轨可能残留原人声或削弱部分乐器。交付前试听主唱、和声、齿音和伴奏。

只使用有权处理的本地录音及参考声音。选择清晰、无背景音乐的 5 至 15 秒独唱或对白，最多读取前 25 秒。输入选段和参考都至少需要 1 秒有效声音。

## 使用方法

```sh
vcut deps voice
vcut help voice
vcut voice convert "歌曲.mp3" --reference "参考.wav" --output "混音.wav" --vocal-output "人声.wav"
```

默认仅检查参数、媒体和目标路径，返回 `state=dry_run`。确认输入和输出后，加 `--run` 执行。举例时假定输出目录已存在。

```sh
# 截取从第 60 秒开始的 15 秒，并另存同步人声，方便驱动嘴型
vcut voice convert "歌曲.mp3" --reference "参考.wav" --start 60 --duration 15 --output "混音.wav" --vocal-output "人声.wav" --run
# 已有无伴奏人声，跳过分离
vcut voice convert "清唱.wav" --reference "参考.wav" --dry-input --output "新声.wav" --run
# 批量处理整首歌曲，默认保留伴奏
vcut voice convert "甲.mp3" "乙.flac" --reference "参考.wav" --output-dir "成品" --run
```

- 输入文件都写在选项之前。默认从头处理到末尾。`--steps` 范围 1 至 100，默认 36。长音轨需要更多内存，可先选段试听。
- 默认在输入旁生成 `原文件名.converted.wav`。单曲可以指定 `--output`，批量可用 `--output-dir`。不会覆盖文件。目标卷需要支持硬链接。批量按顺序转换，遇错即停，保留已完成的输出。
- `--vocals-only` 分离后只导出换声人声。`--dry-input` 直接转换输入干声。`--vocal-output` 仅用于单曲混音，同时交付同步人声。三者互斥。
- 输出为 44.1 kHz、24 位 PCM WAV，混音为双声道，人声为单声道。检查 JSON 的 `state`、各项 `jobs[].result` 中的采样数、声道数、对齐偏移和输出增益。两份音频分别做峰值保护。

## 离线环境

VCut 不打包第三方模型、解释器和推理源码，也不会自动下载或转用云服务。仅指向可信的本地 Seed-VC 目录，转换会执行其中的 Python 代码。默认使用 VCut 数据目录下的 `voice`，本机为 `~/.local/share/vcut/voice`。也可用绝对路径 `VCUT_VOICE_HOME` 指定。第三方软件和模型遵循各自许可。

- PATH 中要有 ffmpeg、ffprobe。运行目录内需要 `.venv`，使用 Python 3.11 以上版本，安装兼容 Seed-VC 的 torch、torchaudio、librosa、transformers、PyYAML、numpy、scipy、onnxruntime、soundfile 等依赖。实测环境为 Apple Silicon 和 Python 3.12。
- 目录中放置兼容 44.1 kHz F0 模式的 `inference.py`、`hf_utils.py`、`modules/`、`Kim_Vocal_2.onnx` 和 `local.yml`。配置中的 BigVGAN 和 Whisper 路径分别指向 `./models/nvidia/bigvgan_v2_44khz_128band_512x` 和 `./models/openai/whisper-small`，保留相应配置与分词文件。
- `lengths.txt` 每行用空格分隔仓库名、文件名、字节数、SHA-256。文件放在 `models/<仓库名>/<文件名>`。清单覆盖 Seed-VC 的 44.1 kHz F0 权重、CAMPPlus、RMVPE、BigVGAN 和 Whisper small。预检依赖时检查文件大小，推理时校验哈希。
- `vcut deps voice` 检查基础环境。缺依赖时返回 `E_DEP`。首次配置后用短片段实际转换核对模型兼容性。

## Agent 入口

在支持本地 shell 的 Agent 中使用 `$vcut`。技能源文件为 `skills/vcut/SKILL.md`，顶部 description 提供匹配关键词，正文提供命令流程。使用包含该功能的二进制运行 `vcut update --only skill` 检查差异，按需加 `--apply` 同步。命令行可查询 `vcut plugins` 的 `voice.ready` 和 `vcut help voice`。这项能力通过本地 CLI 调用，剪映 MCP 的工具列表不包含它。
