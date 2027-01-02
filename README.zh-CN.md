<p align="center">
  <img src="docs/brand/vcut.svg" width="184" height="184" alt="VCut Studio 标志，胶片和播放键组成字母 V">
</p>

<h1 align="center">VCut Studio</h1>

<p align="center">
  <a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a>
</p>

**用一张截图找回原片，剪出想要的几秒。** VCut 在本地索引视频，支持按画面、文件名、目录和标签找镜头。原片留在原位。

**[下载 VCut v0.10.0](https://github.com/siyuan-liu31/vcut-studio/releases/tag/v0.10.0)** · macOS / Windows / Linux　｜　[安装](#安装-vcut) · [运行示例](#先看一次完整流程) · [配合 Codex](#给-codex-使用) · [本地索引](docs/local-index.md) · [MIT](LICENSE)

**v0.10.0** · 用 `vcut editor` 查看配置，按[时间线清单](docs/otioz.md)生成剪映 OTIOZ、CapCut STDraft 或 MP4 预览。

**按分镜批量找素材。** 已配置新版漫剪工作室时，用 `vcut find --source clips --batch shots.json --suggest --compact` 一次查多镜。严格命中、补查建议和可选的画面复核队列分开显示。参数见 `vcut help find`。

**把一条参考片的色调带到下一条视频。** 从自己的视频建立风格，换素材时自动重新分镜匹配。支持本地多强度预览、拖动分屏和保存参数。　[风格库安装与使用](docs/color.md#本机调色风格库) · [视觉模型与参考缓存](docs/color.md#视觉匹配)

**本地去字幕和水印**　自动检测使用 macOS Vision，其他平台可指定 `--roi`。用 `vcut repair subtitles input.mp4 clean.mp4 --run` 自动去对白，换成 watermark 去角标，both 同时处理。默认按镜头选择修复方式，支持 --model 手动指定和 --low-memory 降低显存占用。省略 --run 预检。见[使用方法和模型安装](docs/repair.md)与[去水印和字幕 Skill](skills/remove-video-watermark/SKILL.md)。

**本地动漫引擎**　[安装模型与使用说明](docs/anime.md) · RIFE 4.26 补帧 → AnimeVideo V3 超分到 4K。模型另装，支持离线处理。

用 `vcut voice convert` [在本地给歌曲换音色](docs/voice.md)，保留伴奏或单独导出人声。模型另行配置，可用 `vcut deps voice` 检查。

可按需使用 [CapCut 国际版云剪辑](docs/capcut.md)。用 `vcut capcut doctor` 检查连接，国内剪映命令保持不变。

## 一张动漫图做绿幕 MP4

第一条命令用单人立绘生成 5 秒绿幕视频，嘴部微动设为 23%。第二条把已有恒帧率 WebP 转成剪映用 MP4，保留动作时序。去掉 `--run` 可先预检。两种方式都保留原分辨率。

```sh
vcut animate portrait.png green.mp4 --talk 23 --run
vcut animate previous.webp edit.mp4 --from-webp --run
```

实测两段绿幕视频均为 20 fps、100 帧。金色逆光样例输出 890 × 500，虹彩特写输出 1920 × 1080。 [环境和参数](docs/animate.md)

## 回放和变速运镜

先用 `vcut fx list` 浏览[特效池](docs/effects.md)。准备一个干净单镜 shot.mp4，安装 FFmpeg 和[动漫引擎的 Python 环境](docs/anime.md)。下面两段静音预览使用同一原片、相同帧数，`--draft` 仅选取最近帧，无需模型权重。

```sh
vcut interpolate shot.mp4 settle.mp4 --engine anime --curve fast-slow --frames 60 --fps 60 --mute --draft --run
vcut interpolate shot.mp4 rewind.mp4 --engine anime --motion microwave+pull --frames 60 --fps 60 --mute --draft --run
```

用 `vcut motion analyze reference.mp4 --output motion.json --run` 查看参考动作。用 `vcut fx plan audio.wav --output cues --fps 60 --run` 检查已有音轨的起音候选。指定镜头表后可生成单镜曲线，瞳孔穿越、前景遮挡仍需另外合成。

确认后用同一原始选段、帧率和曲线移除 `--draft`，按需补帧，切勿把预览片作为精修输入。见[动效示例、跟踪模型与自定义曲线](docs/motion.md)。

## 参考调色快速上手

先安装 VCut 和 FFmpeg，在终端运行。把 ref.mp4 和 shot.mp4 换成你的参考片和目标片。基础模式无需额外模型。

```sh
vcut deps color
vcut color style save Night --reference ref.mp4 --run
vcut color style list
vcut color preview shot.mp4 --style Night --output review.html --run
vcut color apply shot.mp4 --style Night --output graded.mp4 --run
```

新装风格库为空。需要设为默认时运行 `vcut color style default Night --run`。以后省略 `--style Night` 就会自动加载。已有参数可用 `vcut color style save MyLook --grade look.json --run` 导入。可选 `--vision full` 在保存参考时联合语义、人物构图和色彩选帧。

## 画质对比

**看眼角的碎发，再看转身时掠过肩膀的发梢。** 从左到右是输入、2 倍和 4K。三栏同步慢放，点击动图查看大图和耗时。

[![3D 对话与 2D 转身交替慢放，同一处局部在输入、2 倍与 4K 下的变化](https://raw.githubusercontent.com/siyuan-liu31/vcut-studio/main/docs/benchmarks/anime-4k/compare.webp)](https://github.com/siyuan-liu31/vcut-studio/tree/main/docs/benchmarks/anime-4k)

**下载静音 MP4**　[3D 对话 · 眼线与发丝](https://raw.githubusercontent.com/siyuan-liu31/vcut-studio/main/docs/benchmarks/anime-4k/dialogue-3d.mp4)　·　[2D 转身 · 8 fps 到 60 fps](https://raw.githubusercontent.com/siyuan-liu31/vcut-studio/main/docs/benchmarks/anime-4k/turn-2d.mp4)　·　[2D 交手 · 遮挡与重影](https://raw.githubusercontent.com/siyuan-liu31/vcut-studio/main/docs/benchmarks/anime-4k/action-2d.mp4)

**4K 多花多久？** 这 1 秒 3D 对话，2 倍用了 **4.22 秒**，4K 用了 **10.56 秒**。三组镜头里，从原片到 2 倍的变化最明显。想判断 4K 是否值得，建议放大看线条，再慢放看动作。

[查看完整评测与 18 次计时 →](https://github.com/siyuan-liu31/vcut-studio/tree/main/docs/benchmarks/anime-4k)　先用 RIFE 4.26 补帧，再用 AnimeVideo V3 超分。3D 混合 70%，2D 用 100%。评测使用独立脚本计时。预览经过缩放，图片与视频不在代码的 MIT 许可范围内。

<details>
<summary><b>什么时候补帧会出错？</b>　展开看手臂掠过脸部的那一帧</summary>

![快速交手时，2 倍与 4K 输出的前臂边缘都出现了双影](https://raw.githubusercontent.com/siyuan-liu31/vcut-studio/main/docs/benchmarks/anime-4k/action-2d.jpg)

左栏保留上一帧，中、右两栏是同一时刻的补帧结果。放大后，前臂与脸部交叠处的双影仍然可见。遇到这种快速遮挡，先检查补帧，再决定哪些帧值得超分。

</details>

### 用自己的镜头试一次

按[安装指南](docs/anime.md)准备两个模型、Python 环境和 FFmpeg。以静音单镜头为例，在解压目录先预检，再生成新文件。Windows 把 `./vcut` 换成 `.\vcut.exe`。

```sh
./vcut deps anime
./vcut enhance input.mp4 output.mp4 --engine anime --style 3d
./vcut enhance input.mp4 output.mp4 --engine anime --style 3d --run
```

2D 用 `--style 2d`，默认 100%。3D 和未指定风格默认 70%。可加 `--strength 50` 调整混合比例。输出为静音 MP4，输入含声音时需明确加 `--mute`。

### 更多对照 · SVFI 与 Topaz

**同样是 60 帧，回头为什么会卡？** 左边是直接从 60 fps 素材取帧的旧版，人物动作有停顿。右边先去重、补帧，再按原卡点选帧和超分。留意眼睛转向和刘海的移动。

![四分之一速同步对照，左为原取帧，右为去重补帧后的版本](docs/showcase/turn.webp)

**想从选镜一路做到成片？** 看 [AnimeFlow 的成片预览](https://github.com/siyuan-liu31/animeflow#readme)，按[审片流程](https://github.com/siyuan-liu31/animeflow/blob/main/README.zh-CN.md#审片流程)先确认原色粗剪，再精修通过的镜头。

<details>
<summary><b>放大看眼睛和发梢</b> · 4K 素材推近后，如何保住线条？</summary>

同一帧，左侧为补帧后直接裁切，右侧为补帧后用 Topaz Proteus v4 放大到 8K，再按相同构图合成。只处理入选的 26 帧。该例用 Topaz 自带的 FFmpeg 完成 2 倍超分，VCut 当前 UHD 预设输出最高为 4K。

![同帧人脸与眼睛局部对照，左侧补帧，右侧补帧后超分](docs/showcase/detail.webp)

</details>

*本节是配合 SVFI 和 Topaz 制作的静音预览，仅获授权用于非商用展示，不在代码的 MIT 授权范围内。外部软件需另行安装。*

## 安装 VCut

按系统和处理器选择压缩包，核对 SHA256SUMS 后解压。程序未经开发者签名。升级时请保留旧版并运行 `./vcut version` 核实新程序，无需重建索引。使用预编译包无需安装 Go。

从源码构建时请准备 Git 和 [Go 1.27.5 或更新版本](https://go.dev/dl/)。以下命令从源码构建，基础检索无需剪映、Python 或账号。已经有同名程序时，请先检查安装位置并保留旧版本。

**macOS / Linux** 可在终端运行

```sh
git clone https://github.com/siyuan-liu31/vcut-studio.git
cd vcut-studio
mkdir -p "$HOME/.local/bin"
go build -trimpath -o "$HOME/.local/bin/vcut" .
export PATH="$HOME/.local/bin:$PATH"
vcut version
```

如果新开终端找不到命令，把上面的 `export PATH` 一行加入当前 Shell 的启动配置。macOS 默认 zsh 可用 `~/.zshrc`。

**Windows x64** 可在 PowerShell 运行

```powershell
git clone https://github.com/siyuan-liu31/vcut-studio.git
Set-Location vcut-studio
$bin = Join-Path $HOME ".local\bin"
New-Item -ItemType Directory -Force -Path $bin | Out-Null
go build -trimpath -o (Join-Path $bin "vcut.exe") .
$env:Path = "$bin;$env:Path"
vcut version
```

如需长期使用，在 Windows 用户环境变量 Path 中加入上面的 `$bin` 实际路径。需要抽帧、剪辑或相似搜索时，另装包含 ffprobe 的 FFmpeg，用 `vcut deps media` 自检。

**想用 Codex 帮你安装？** 可以直接发给它这句话。

> 请从 https://github.com/siyuan-liu31/vcut-studio 获取源码，按 README 检查本机环境并安装 vcut 和内置 Skill。用临时目录测试检索，保留我已有的配置和素材，不连接外部服务。

## 先看一次完整流程

在仓库根目录或解压后的目录运行。演示需要 Python 3、FFmpeg（含 libx264）和 ffprobe。Windows 可用 `python examples/demo.py --bin vcut.exe`。

```sh
python3 examples/demo.py --bin "$(command -v vcut)"
```

```text
1. Find    IMG_0042.mp4
2. Match   IMG_0042.mp4
3. Cut     vcut-demo.mp4 · 2.00 s
```

[演示脚本](examples/demo.py)在临时目录生成两段无声测试视频，建索引、加标签、按截图找回原片，然后把第三秒接到第一秒前面。只留下两秒的 MP4。已有同名文件时可用 `--output 新文件.mp4`。

## 换成自己的素材

支持 macOS 和 Linux 的 ARM64、x64，以及 Windows x64。若使用单独分发的未签名二进制包，请核对来源与 SHA256SUMS。

**第一步，选一个目录。** 只需要可执行文件，无需账号、剪映或 Python。把 `./Footage` 换成你的目录。即使文件名全是编号，也能用上级目录名检索。

```sh
vcut index ./Footage --name trip
vcut find 海边 --index trip --limit 3
```

**第二步，给画面一个名字。** 将 `CLIP_ID` 换成上一步结果中的 id。标签写在本地索引里，不改文件名。

```sh
vcut tag CLIP_ID --index trip --add 逆光 候选
vcut find "海边 逆光" --index trip
```

**第三步，用画面找镜头。** 装好 FFmpeg 和 ffprobe 后，在原库上追加画面指纹。换成自己的截图和视频路径。

```sh
vcut index --refresh --name trip --visual
vcut similar still.jpg --index trip --limit 3
vcut media cut ./Footage/IMG_0042.mp4 3:5,0:1 pick.mp4
```

最后一行先取第 3 至 5 秒，再接开头 1 秒。相似度按三张采样帧的颜色分布计算，适合找构图和色调相近的候选。人物身份和动作需要自己核对。

## 选择需要的能力

| 你想做什么 | 命令 | 需要什么 |
| --- | --- | --- |
| 试扫目录，不写索引 | `vcut index ./Footage --name test --dry-run` | 仅 vcut |
| 用自己的词库搜片 | `vcut index --refresh --name trip --profile @examples/keywords.json` | [词库示例](examples/keywords.json) |
| 按时长筛选 | `vcut find --index trip --max-seconds 4` | 建库加 --probe 或 --visual |
| 排查缺少的工具 | `vcut deps visual` | 返回缺项和安装建议 |
| 检查动效工程 | `vcut hf check ./demo` | HyperFrames |
| 预检动漫补帧和 4K 超分 | `vcut enhance in.mp4 out.mp4 --engine anime --style 2d` | [模型安装](docs/anime.md) · `vcut deps anime` |
| 预览静音 4K 超分与补帧方案 | `vcut enhance in.mp4 out.mp4 --topaz-preset ./uhd.json` | macOS · Topaz Video AI 7 + SVFI · `vcut help enhance` |
| 打开剪映工程列表 | `vcut list` | 剪映桌面版和官方 MCP |

在已配置漫剪工作室的电脑上，原来的 `vcut find` 默认查旧库。指定 `--index` 查通用库。两套索引互不改写。默认索引目录是 `~/.local/share/vcut/indexes`，包含本地路径、标签和可选指纹，请勿公开。

## 给 Codex 使用

安装后运行 `vcut update --only skill --apply`，将内置的 `$vcut` Skill 安装到用户目录。新开 Codex 会话即可使用。若要连接剪映，请按[连接器说明](docs/integrations.md)准备剪映桌面版、Node.js 和 npm，另行执行 `vcut install --codex`。

需要从参考片到成片的完整流程时，另装[AnimeFlow 漫剪 Skill](https://github.com/siyuan-liu31/animeflow/blob/main/README.zh-CN.md#安装)。先审原色粗剪，通过后从原始镜头调色、抽帧、补帧和超分，最后恢复字幕和特效。有变速时，可先用 `interpolate` 确认曲线，再从同一干净源片用 `enhance` 复用导出的映射表。两步均指定 `--engine anime`。预合成镜头按 1 倍速回填，勿再次变速。省略该选项时沿用原有 Topaz 与 SVFI 流程。

下面的例子需要先用 `--probe` 或 `--visual` 获取片段时长。

> 用 $vcut 从 trip 库找三个 4 秒以内、标过“逆光”的镜头。只列路径和时长，先别剪。

本地检索不会把未命中的关键词发到网盘。夸克、剪映、LibTV 等外部服务按需启用，可能传输数据或产生费用。工具帮助和部分错误提示目前为中文。

[本地索引详解](docs/local-index.md) · [外部工具与安装](docs/integrations.md) · [贡献指南](CONTRIBUTING.md) · [更新日志](CHANGELOG.md)
