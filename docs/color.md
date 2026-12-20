# VCut 参考调色

VCut Studio v0.7.0 · [下载程序与校验值](https://github.com/siyuan-liu31/vcut-studio/releases/tag/v0.7.0) · [模型安装](#安装可选模型) · [处理阶段](#两个阶段)

## 安装与升级

风格库随 VCut 安装。选与你的系统和处理器匹配的 ZIP，核对 SHA256SUMS 后解压。已有安装先备份程序和自定义 Skill，保留用户目录中的风格、缓存与模型。进入解压目录，在当前终端优先使用这里的程序。

**macOS 和 Linux**

```sh
export PATH="$PWD:$PATH"
vcut version
vcut color style list
vcut deps color
```

**Windows x64 · PowerShell**

```powershell
$env:Path = "$PWD;$env:Path"
vcut version
vcut color style list
vcut deps color
```

预期为 `vcut 0.6.0` 或更新版本。长期使用可把解压目录加入 PATH。使用 Codex 可运行 `vcut update --only skill --apply` 同步内置 Skill，再开新会话。VCut 会保留检测到的本地修改，出现 modified 时请先手动核对差异。

管理已有参数无需安装模型。处理视频另装 [FFmpeg](https://ffmpeg.org/download.html) 和 ffprobe。完整功能需要 libx264、lut3d、支持 `ts_sync_mode=nearest` 的 haldclut 及第二阶段滤镜。运行 `vcut deps color` 可查全套依赖，实际导出按所用模式检查。基础匹配无需 Python。使用 CLIP 和人物构图时再安装下方的可选模型。

首次安装没有默认风格。公开包不提供个人风格、参考视频、缓存或模型权重。可以从自己的视频建立风格，也可以导入已有的 VCut 调色参数。

## 本机调色风格库

### 从参考片开始

把 `ref.mp4` 换成自己的参考视频或图片，`shot.mp4` 换成未调色的恒帧率 SDR 目标。先用基础模式跑通一次，再选择是否开启视觉模型。所有输出文件都需要使用新路径。执行后打开 review.html 比较强度。

```sh
vcut color style save 夜景 --reference ref.mp4 --run
vcut color style list
vcut color preview shot.mp4 --style 夜景 --output review.html --run
vcut color apply shot.mp4 --style 夜景 --output graded.mp4 --run
```

### 导入、设为默认与迁移

把预览中保存的 JSON 或 `vcut color match` 导出的文件放到当前目录。下面以 look.json 为例。导入时先校验参数，再将独立副本写入风格库。切换机器时，把需要的风格 JSON 拷到新机器，用同样的方法导入。v4 还需配置对应模型。不要导入 default.json 或参考缓存。

```sh
vcut color style save 夜景精调 --grade look.json --run
vcut color style default 夜景精调 --run
vcut color style list
vcut color preview shot.mp4 --output review-default.html --run
vcut color apply shot.mp4 --output graded-default.mp4 --run
```

### 临时切换与管理

下面的示例启用视觉模式，需要先完成[可选模型安装](#安装可选模型)。使用命名风格只影响当前任务。参考图或视频本身已横置的情况下，按需添加 `--ref-rotate ccw` 或 `cw`。未安装视觉模型时，省略 `--vision` 及方向参数即可使用颜色匹配。

```sh
vcut color style save 逆光 --reference reference.mp4 --vision full --run
vcut color apply shot.mp4 --style 逆光 --strength 70 --output backlit.mp4 --run
vcut color style default
```

取消默认项时运行 `vcut color style clear-default --run`。不再需要的非默认风格可用 `vcut color style remove 名称 --run` 删除。省略 `--run` 可先预检。列表若提示 `defaultError`，先确认路径与权限。显式清除损坏的普通配置文件时，回执 `backup` 会给出备份位置。

- **自动选择**　`color apply` 和 `color preview` 指定 `--reference` 时按本次参考处理，同时给出的 `--style` 会记为 `ignoredStyle`。也可独立指定 `--style 名称`、`--grade 文件` 或 `--preset 预设`。这些操作都不修改默认项。不要给命名风格重复传视觉、方向或阶段选项。临时调整 `--strength` 不会写回风格。
- **保留原色**　没有指定来源时使用默认风格。未设置默认项或单独加 `--no-style` 时使用恒等颜色映射，导出视频仍会重新编码。指定的风格不存在、默认指向的参数损坏或缺少模型时会报错。默认只影响调色命令，不会改变普通剪辑、补帧和超分。回执查看 `styleSource` 与 `styleName`。
- **存放位置**　`~/.local/share/vcut/styles/名称.json` 保存验证过的调色参数，`default.json` 只保存所选名称。风格名可使用中英文、数字、空格、短横线、下划线和间隔号。不能用路径或保留名 default。重名不会覆盖，建议用新名称保存不同版本。修改风格库需要 `--run`，清除默认只解除选择。删除当前默认风格前先切换或清除默认。
- **独立复用**　风格不依赖原参考文件或特征缓存。v4 含参考视觉特征，仍需相应本机模型。换目标时会重新切镜、重新选主参考和计算每帧参数。v1 为固定映射。库中不存参考视频、音频、目标画面或源片路径。视觉特征属于本地素材数据，勿随程序打包。对已通过的审片版本，保留当时的参数并使用 `--grade`，防止后续切换默认风格影响精修。

## 一条命令自动匹配

```sh
vcut color apply shot.mp4 --reference ref.mp4 --output auto.mp4 --run
```

将未调色的目标片放在前面，参考片跟在 `--reference` 后面。无需手工选时间段、切镜、设置保护区或选强度。保留目标片的可复制音轨，静音输出加 `--mute`。去掉 `--run` 可只分析和预检。

## 视觉匹配

需要根据画面内容和人物构图自动选参考时，先安装下方可选模型。模型本地运行，视频不会上传。CLI 不加视觉参数时仍按颜色与光照匹配。

```bash
vcut deps color vision
vcut color apply shot.mp4 --reference ref.mp4 --vision full --output graded.mp4 --run
vcut color match shot.mp4 --reference ref.mp4 --vision full --output look.json --run
vcut color preview shot.mp4 --grade look.json --output preview.html --run
```

- `--vision semantic` 用 CLIP ViT-B/32 图像向量的余弦相似度辅助排序。先在参考片中检测切镜，再联合语义和色彩选择候选帧。目标每镜从有效帧的前、中、后各取一张，短镜头去重。纯黑、纯白和闪光不参与目标取样。镜内共享视觉分数，亮度和颜色继续逐帧微调。
- `--vision full` 叠加 4 × 4 明暗对比与边缘分布、YOLOX-Tiny 主人物中心和占画面面积。仅双方均检出置信度至少 0.35 的人物时才比较人物框。动漫、倒挂、极近景和遮挡容易漏检。未做分割、身份、动作或情绪识别，人物框只参与选参考，不作为局部调色蒙版。
- `--ref-rotate ccw` 或 `cw` 将横置的参考画面逆时针或顺时针转 90° 再识别，仅与 `--vision` 同用。正常画面省略。原视频、输出尺寸、颜色统计和预览缩略图方向不变。
- 以上仅适用于动态 `--reference`，可搭配任一阶段。v4 JSON 保存模式和参考特征，按本地素材管理。通过 `--grade` 复用时只分析新目标，缺少模型会报错。回执中 `adaptive.visualShots` 按镜记录关键帧号和对应人物框，框为归一化中心横坐标、纵坐标、宽、高和置信度，空值表示未检出。帧从 0 计，参考帧号相对选段起点。

### 参考片分镜与缓存

开启视觉模式后，先逐帧扫描颜色和画面变化，检测切镜、排除短暂闪光和近乎全黑或全白的帧。每个有效镜头先保留一个中间取样点，镜内按变化速度增减取样。对取样帧计算视觉特征，在每镜选取最有代表性的真实帧，再补充和已选画面差异较大的视角。语义模式结合色彩与 CLIP，完整模式还加入布局和可用人物框。每镜可以只有一张，也可以有多张。为控制长片成本，视觉分析最多取 3,072 张，最终保留最多 512 张。超过预算时优先覆盖全片的不同镜头，无法保证每镜都有代表帧。仅做颜色匹配时仍按原有逻辑选择至多 32 张。

使用 `--reference` 和 `--vision` 时自动查找本机缓存。首次执行带 `--run` 的命令时保存，单纯预检可以读取已有缓存，缺少时只在内存里分析。macOS 默认目录为 `~/Library/Caches/vcut/color/`。设 `VCUT_COLOR_CACHE` 为绝对路径可改目录，设为 `off` 可停用。配置不可用或无法写入时仍可正常调色。

- 缓存只存参考片的统计、特征、帧号和分镜信息，文件名按媒体内容、参考范围、方向、视觉模式、模型文件和算法版本等生成。同内容改名可复用，修改文件内容会重新分析。每次仍需读取文件核对内容摘要。
- 复用时跳过参考片的全帧扫描和视觉推理，目标片始终重新分镜、匹配。强度与处理阶段可独立变更。预览另取展示缩略图。缓存记录与片源相关的特征，请留在本机。磁盘空间不足时可删除对应 JSON，损坏或删除后下次正式运行重建。旧条目不主动删除。
- 查看 JSON 回执的 `reference.cache`，取值为 `created`、`hit`、`miss`、`disabled` 或 `write-failed`。`cacheFile` 指向缓存文件，`analysisSeconds` 含计算摘要和读写的耗时。`startFrames`、`probeFrames`、`representativeFrames` 分别是参考镜头起点、分析取样帧和保留候选帧。`adaptive.shotAnchorFrames` 记录每个目标镜头排名第一的主参考，-1 表示没有可用帧。
- 要固定某次选帧供以后精修，请单独保存 `color match` 的 v4 参数，用 `--grade` 复用。缓存文件不直接用作调色参数。新版本兼容原 v4 参数，超过 32 个候选的参数需要本版或更新版本。参数文件上限为 2 MiB。

### 安装可选模型

下载 [CLIP 图像编码器 INT8](https://huggingface.co/Xenova/clip-vit-base-patch32/resolve/6b7c523703ae26e39be4b03774966f8571c7f523/onnx/vision_model_int8.onnx) 和 [YOLOX-Tiny](https://github.com/Megvii-BaseDetection/YOLOX/releases/download/0.1.1rc0/yolox_tiny.onnx) 到本机。按来源确认模型使用条件。分发包不含模型。以下以 Python 3.12 的独立环境为例。请从解压包根目录执行。已装环境可先检查依赖，不必重复下载。

**macOS 和 Linux**

```sh
export VCUT_VISION_HOME="$HOME/.local/share/vcut/vision"
python3.12 -m venv "$VCUT_VISION_HOME/.venv"
"$VCUT_VISION_HOME/.venv/bin/python" -m pip install numpy pillow onnxruntime
"$VCUT_VISION_HOME/.venv/bin/python" tools/install_vision.py ~/Downloads/vision_model_int8.onnx ~/Downloads/yolox_tiny.onnx
vcut deps vision
```

**Windows x64 · PowerShell**

```powershell
$env:VCUT_VISION_HOME = Join-Path $HOME ".local/share/vcut/vision"
$python = Join-Path $env:VCUT_VISION_HOME ".venv/Scripts/python.exe"
py -3.12 -m venv (Join-Path $env:VCUT_VISION_HOME ".venv")
& $python -m pip install numpy pillow onnxruntime
& $python tools/install_vision.py "$HOME/Downloads/vision_model_int8.onnx" "$HOME/Downloads/yolox_tiny.onnx"
vcut deps vision
```

模型目录需支持硬链接。下载文件名或位置不同请替换路径。安装器校验 SHA-256 并复用相同文件，不覆盖冲突文件。自定义目录时运行 VCut 也需要相同环境变量。视觉分析使用 CPU，运行结束释放模型再渲染。macOS arm64 验证环境为 Python 3.12、NumPy 2.5.5、Pillow 13.0.0 和 ONNX Runtime 1.32.0。其他平台请先用短片确认推理和导出。

## 两个阶段

默认 `--stage 2` 已包含第一阶段。只需要逐帧匹配、希望保留原始光效或快速审片时用 `--stage 1`。两种都从干净目标开始，不能叠加导出。固定模式 `--static` 和读取已有 JSON 时不传阶段参数。

```sh
vcut color apply shot.mp4 --reference ref.mp4 --stage 1 --output matched.mp4 --run
vcut color apply shot.mp4 --reference ref.mp4 --stage 2 --output finished.mp4 --run
```

1. **第一阶段**　逐帧解码所选参考区间，以最长边 96 像素分析，去掉近乎全黑、全白的帧。未开启视觉模式时按片长估计聚类数量，优先选 4 到 32 张真实代表帧，单色或极短素材可更少。用亮度分位、色度、黑白比例及三段偏色衡量相似程度，不进行人物或情节识别。
2. 分析目标的每帧，检测切镜。每个镜头与每个目标帧都找最近的最多三张代表帧，按距离加权。80% 来自镜头主色，20% 来自镜内前后约 320 毫秒的平滑参考统计。识别到短暂闪光时保持既有参数，硬切重新计算。保护暖色、高饱和色和明暗端点。
3. **第二阶段**　从全片八个色相区的分布推导每个目标镜头的色相、饱和度及明度修正。加强冷暖分离，保护接近肤色的暖色，柔和压缩高光。参考帧相对于本镜头周围亮度的差值作为小幅光照修正，受限幅和时间平滑约束，不照搬参考片闪光节奏。
4. 在每帧的 25³ Hald 格点内预混基础与风格两种内部颜色映射，并通过 FFmpeg 为亮区叠加两种半径的辉光、增强局部亮度对比、添加轻微暗角和固定种子颗粒。它不加载外部多张 .cube，不依赖商业插件。与肤色相近的衣物也可能受保护。0% 关闭额外滤镜，MP4 仍会编码。

使用 `vcut deps color` 检查环境。回执的 `reference.samples` 是参考分析帧数，`reference.representativeFrames` 以参考选段首帧为 0。`adaptive.shotAnchorFrames` 仅展示各镜最相似的一张，-1 表示没有有效基准。不要把顶层检查样本数当成参考帧数。

动态模式要求目标为恒帧率 SDR。快速运镜、溶解和连续闪白可能误判切点，回执 `adaptive.startFrames` 为从零开始的各镜头起始帧，`transientFrames` 是排除的短暂变化帧数。对变帧率目标可选择 `--static`。强度 100% 表示完整执行自适应结果，颜色保护仍生效。

## 可选审片与复用

`shot.mp4` 是待处理镜头，`ref.mp4` 是用来取色的参考片。支持横屏、竖屏和 4:3 的混合搭配。视觉模式会比较构图，目标片的构图不变。不会使用参考片声音。把下面的文件名和时间段换成自己的。默认只做分析或预检，保存需要明确加 `--run`，不覆盖已有文件。

```sh
vcut color analyze ref.mp4
vcut color preview shot.mp4 --reference ref.mp4 --output review.html --run
```

打开 review.html。并排比较参考画面、目标原片与 25%、50%、75%、100% 调色结果。可切换取样时间、同步放大、拖动分界线。切换参考缩略图或旋转显示只影响查看方式。选择适合的强度，点「保存参数」下载该强度的 JSON。预览文件内嵌原片和参考片的缩略图，请保留在本地。

### 只参考某几秒

参考视频同时有日景、夜景和快速闪色时，选一个稳定段落。以下命令只取 2.15 到 2.85 秒。静帧展示、交付抽检和固定模式默认取 13 帧，动态模式的参考分析始终覆盖选段全部帧。展示数量可用 `--samples 1` 到 `--samples 32` 调整。短片按可用帧数限制取样。参考图可直接用 PNG 或 JPEG，无需指定时间。

```sh
vcut color preview shot.mp4 --reference ref.mp4 --ref-range 2.15:2.85 --variants 4 --output blue.html --run
vcut color match shot.mp4 --reference ref.mp4 --ref-range 2.15:2.85 --strength 50 --output blue.json --run
```

### 复用到精修镜头

如果已有预览页保存的 JSON，直接作为 `--grade` 输入即可。先用干净镜头补帧和超分，再给同一镜头的 4K 结果应用已通过的参数。避免烘焙一次又在时间线上重复叠加。

```sh
vcut color apply clean-4k.mp4 --grade blue.json --output final.mp4
vcut color apply clean-4k.mp4 --grade blue.json --output final.mp4 --run
vcut color match shot.mp4 --reference ref.mp4 --ref-range 2.15:2.85 --strength 50 --static --output fixed.json --run
vcut color lut fixed.json --output look.cube --run
```

也可以直接用参考片或试用内置预设。下面的命令只预检。

```sh
vcut color apply shot.mp4 --reference ref.mp4 --strength 75 --output graded.mp4
vcut color preview shot.mp4 --preset anime-clear --output clear.html
```

`preview` 和 `apply` 可选 `--reference`、`--grade`、`--preset` 或 `--style`，省略时读取库内默认项。预设有 `anime-clear`、`cool`、`warm`。默认强度为 100%，读入 JSON 或库内风格时保留原强度。传 `--strength` 可覆盖。预览默认 4 档，可选 2 至 6 档。已指定的强度不在等分档位时，额外列出该档。

## 怎么判断是否合适

- **先看运动与肤色**　参考片里鲜艳的服装、灯牌或爆炸不一定适合整段套用。注意肤色、瞳色、线稿、天空和高光渐变。建议先从 50% 和 75% 对照。
- **分清参数**　调色强度与 AnimeVideo V3 的超分混合比例彼此独立。调色 0% 保持颜色映射为恒等变换，导出 MP4 仍会重新编码视频。
- **复杂片段**　参考片默认采用动态匹配。需要复现单一映射时，加 `--static` 或读取旧版参数。
- **范围**　仅支持常规 SDR、逐行、无旋转标记、方形像素的本地视频。MP4 输出为 H.264、8 位、BT.709、偶数宽高。高动态范围、广色域或 Log 素材先单独转换。参考图片按常规 SDR 读取，不做 ICC 色彩管理。程序按分布匹配，不能还原原作者的 LUT 或逐人分割肤色。
- **交付**　保留目标尺寸与时间轴，默认复制目标音轨，可用 `--mute` 明确静音。不使用参考片音频。音频无法封装到 MP4 时会失败，不会自动删音。字幕、封面和其他数据流不会复制。输出目录需要支持硬链接。
- **回执**　`before` 和 `result.stats` 是取样的明暗和色彩统计。近黑、近白比例分别使用 2% 与 98% 的亮度阈值，增加超过 3 个百分点会在 `warnings` 中提示。检查结果需要结合画面内容判断。`elapsedSeconds` 包含本次取样及校验。

## 动态配置与固定 LUT

默认生成 version 3 的 JSON，包含 `strength`、`reference` 和 `style`。后者存阶段、代表帧序号、八色分布、局部光照差值及光效强度。读取旧版 version 2 保留旧算法。配置不含媒体路径。相同参考可以重复使用，换目标、变速、补帧或超分后会重新检测镜头和计算参数。精修后仍需复核，因为目标统计可能改变。动态映射不能导出为单张 LUT。

## 固定模式的参数格式

`match --static` 生成的 JSON 不含文件路径。可以修改后用 `preview --grade` 检查，再导出 MP4 或 33 × 33 × 33 的通用 .cube 文件。使用同一套参数复现颜色，输出端采用四面体插值，浏览器静帧为缩小预览。

| JSON 字段 | 范围 | 含义 |
| --- | --- | --- |
| version | 1 | 配置格式版本 |
| strength | 0–100 整数 | 原图到调色图的混合百分比 |
| exposure | −2 到 2 | 中灰附近的亮度调整，正值提亮 |
| contrast | 0.5–1.6 | S 曲线对比度，1 为不变 |
| saturation | 0–2 | 色度倍率，1 为不变 |
| shadows / midtones / highlights | 每项的 red 和 blue 均为 −0.25 到 0.25 | 阴影、中间调、高光的红与蓝偏移，绿色由亮度约束补偿 |
| protect | 0–1 | 减轻暖色与高饱和区域的色偏，默认 0.65 |

多帧取样会排除接近全黑或全白的样本，按统计项剪去极端值，限制亮度、对比度、色度和三段偏色的变化幅度。逐像素变换保留黑白端点，超出色域时按整体色度向量压缩。色温和主体材质无法从有限的样片中唯一确定，确认前请并排审片。
