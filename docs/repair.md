# 本地视频去字幕与水印

先用 `vcut help repair` 检查当前程序。v0.6.0 安装包尚无此命令，可在仓库根目录按 README 从源码构建。自动找字依赖 macOS Vision 和 Swift。其他平台可手动指定 `--roi`，并安装 [Python 环境](#可选的-big-lama)。使用 `--method spatial` 可在该环境中做局部插值，无需模型权重。

## 配合 Codex

运行 `vcut update --only skill --apply` 安装内置的 `$vcut`。如需分镜修复、无字幕选段和接缝检查，可另装独立的 `$remove-video-watermark`。从源码根目录运行下列命令，已有同名目录时保留本地版本。

```sh
dest="${CODEX_HOME:-$HOME/.codex}/skills/remove-video-watermark"
mkdir -p "$(dirname "$dest")" && mkdir "$dest" && cp -R skills/remove-video-watermark/. "$dest/"
```

## 一键处理整片

```sh
vcut deps repair ocr lama
vcut repair subtitles 原片.mp4 去对白.mp4 --run
vcut repair watermark 原片.mp4 去角标.mp4 --run
vcut repair both 原片.mp4 去对白和角标.mp4 --run
```

去掉 `--run` 会扫描整片并列出候选区域，不写成片。输入与输出必须是不同的本地文件，输出支持 MP4、MOV、MKV，原音轨和需保留的字幕轨必须与目标容器兼容。不能封装时可改用 MKV。没有找到目标时不生成空白结果。

- subtitles 检测下部居中对白，watermark 检测四角文字和带账号的图标，both 同时处理。画面其他位置、非文字图案、透明度很低的标记和竖排字幕可能漏检。自动识别尝试避开 AI 生成标识、平台尾卡。保留片长，尾卡不会自动裁掉。
- 自动模式先检测镜头边界，用 Vision 取样，在相邻帧比较文字特征，按帧生成包含描边的遮罩。候选文字可能包含招牌或其他画面原字，先预检，再按需要保护。每秒默认约 4 次 OCR，短句和换字密集可指定 `--sample-fps 8`，范围 1–30，另查镜头边界。
- 基础流程 `--model base --method auto` 先查同镜头前后约 3 秒的参考帧。排除带字参考，用双向光流和 RANSAC 估算局部变换，比较邻圈误差。可恢复处借用底图，平坦缺口局部插值，复杂缺口交给 LaMa，几乎静止时复用结果。真实背景没有露出时只能估计。运动轮廓、复杂纹理和半透明水印可能软化、残留或闪动。
- `--method temporal` 只允许借帧，找不到可靠底图时报错。spatial 强制局部插值，lama 强制逐块补绘。优先留在 auto，只有检查过具体镜头再指定方法。
- `--roi x,y,w,h` 用指定区域替代自动定位，跳过 OCR，默认仍按笔画生成遮罩。明确知道遮挡区域时可配合 `--mask box` 全块修复。手动区域按命令目标选择模型。用 `--protect x,y,w,h` 排除需保留的区域。坐标为左上角起算的编码像素。
- `--start 2 --end 5` 仅修改 [2,5) 秒，输出仍保留整片，时间原点为第一帧。默认只在全片 subtitles 或 both 且未指定保护区或选区时移除独立字幕轨。仅需擦除画中对白时可用 `--tracks keep`，`--tracks drop` 移除所有独立字幕轨，始终作用于整片。只有独立字幕被移除时直接复制视频。
- 支持未旋转、逐行、偶数宽高的 SDR yuv420p 和 yuv420p10le。补丁在局部 8 位空间估计，写回源位深，再以 H.264 重新编码。画面未修改区域也可能有编码差异。原音轨直接复制。输出前核对帧时间戳、可用时长、色彩、音频起点和负载摘要。保留失败时停止，不覆盖已有文件。

```sh
vcut repair subtitles 原片.mp4 对白复修.mp4 --start 12 --end 15 --roi 0,900,1920,180 --tracks keep --run
vcut repair watermark 原片.mp4 固定标志.mp4 --roi 22,18,180,64 --mask box --method auto --run
```

预检的 ranges 记录取样命中的 first、last 秒及 xyxy 外框，仅列前 100 组。运行回执另含 editedFrames、frameRanges（从 0 起算，出点不含，最多 120 段）、operations（按区域计数）、verification 和 colorCheck。核对实际改动区间和修复方式后再用 repair ocr 检查可疑段，并原速复看。OCR 空结果不保证线条自然。

自动定位需要 macOS Vision 和 Swift。指定 ROI 可跳过该依赖。视频处理需要 FFmpeg、ffprobe 和下方独立环境中的 PyAV、OpenCV 与 NumPy。默认自动模式和 lama 需要已安装的本地 LaMa。已有旧环境只需追加 `uv pip install --python "$HOME/.local/share/vcut/repair/.venv/bin/python" av==16.1.0`。

## 多模型自动选择

默认 `--model auto --method auto --flow auto`。自动模式需要 LaMa。可选 STTN 和 RAFT-Small 在本地通过校验后启用。预检只定位，实际推理和选择发生在 --run。STTN 逐镜分块处理，只回贴遮罩内的像素。换镜和处理区间边界分开计算。分块重叠取样，输出每帧只写一次。

| 模型参数 | 使用场景 |
| --- | --- |
| auto | 单行对白检查 STTN-Auto 残字风险，必要时使用带遮罩的 STTN-Det。两者一致的区域可混合，可靠的同镜底图可补细线。角标优先试 STTN-Det。极短镜头、静止底图、多行缺参考或高残留风险可走基础流程。 |
| base | 跳过 STTN，保留原来的对齐、插值、LaMa 和可选 RAFT。适合做同片对照。 |
| sttn-auto | 只限 subtitles。强制使用对白模型，检查深色描边和残字。 |
| sttn-det | 强制用遮罩模型，可用于对白、角标或两者。先确认遮罩覆盖范围。 |
| lama | 等同 --method lama，适合局部独立补绘。 |

指定 STTN 时 --flow、--method 保持 auto，指定模型缺失或失败会报错。单独改用非 auto 的 --flow 或 --method 会跳过 STTN。自动模式缺少可选权重时仍能走基础流程。modelStatus 报告 STTN 权重状态，modelWarnings 记录可选推理失败。modelCounts 按补丁统计主方法，modelRanges 按源帧号给出前 160 段的主方法、镜头和选择原因，出点不含。operations 包括辅助步骤，不能直接相加当作帧数。强制时检查 reviewRanges.residualRisk。

### 本地安装可选权重

从 [Video Subtitle Remover 的固定版本](https://github.com/YaoFANGUK/video-subtitle-remover/tree/66241f64c1be5ea6673bb33d10862324258e97ad/backend/models) 分别取得 sttn-auto/infer_model.pth 和 sttn-det/sttn.pth。先按下文准备修复环境。安装器校验 SHA-256，权重留在本机，不随程序分发。自行核对权重的使用和分发条件。

```sh
python3 tools/install_repair.py --sttn sttn-auto /path/to/infer_model.pth
python3 tools/install_repair.py --sttn sttn-det /path/to/sttn.pth
vcut deps sttn
vcut repair subtitles in.mp4 auto.mp4 --low-memory --run
vcut repair subtitles in.mp4 compare.mp4 --model base --run
vcut repair watermark in.mp4 det.mp4 --model sttn-det --roi 24,28,170,54 --mask box --run
```

### 显存管理

单个修复进程只保留一个活动模型。换模型先卸载，STTN 每块推理完成、切镜、离开目标和编码结束时释放。MPS 每批同步并清理可回收缓存。建议同一设备串行处理。--low-memory 将 STTN 单批上限从 12 帧降到 5 帧，按分辨率调整分块，帧缓存预算从 256 MiB 降至 96 MiB，预算允许时仍保留最多 48 帧，稀疏参考缓存目标从 420 MiB 降至 120 MiB。上下文减少可能影响运动细节或速度。帧缓存有最小帧数，这些值不限制整机显存或单帧 LaMa 占用。

回执 memory 报告模型加载数、清理次数和 STTN 最大批量。MPS 的 sampledDriverMaxBytes 和 sampledTensorMaxBytes 是清理前等采样点的最大值，可能低于实际瞬时峰值。lastTensorBytes 和 lastDriverBytes 分别为最后清理后的活跃张量和驱动分配字节，系统可保留缓存。CPU 模式这几项为零。

## 镜头边界与运动复核

- 自动检测亮度、结构和色度变化。按原帧号从 0 起算，可用 `--cuts 90,155` 补充新镜头的第一帧，自动切点仍生效。返回的 cutFrames 最多列前 100 个内部切点。短镜、溶解或亮度接近的切换仍可能误判。
- 文字定位、候选帧和修复缓存按镜头隔离。首尾只允许使用本镜可见内容。字幕出现前和消失后保留紧邻候选。快速变化时只考察相距不足 0.19 秒的参考，禁用旧补丁复用。没有可靠参考时，auto 改用局部补绘或插值。
- 镜头上下移动时，画面中的同一处背景可能在其他帧的字幕区外露出。自动检测的对白在普通借帧失败后，可按上下两条纹理带查找，再用仿射变换细调。对齐后检查遮挡和边界，估计小幅色差。只取同镜头、可见且可信的部分，快速变化时跳过这一步。成功次数计入 operations.pan。
- 自动模式对自动识别的对白按遮罩高度在内缘做 4–9 像素的平滑羽化。高反差笔画位置优先采用修复值。只改变接缝的混合比例，不对整片区域模糊。手动 ROI 和整框遮罩无文字外沿余量保证，不使用这种加宽羽化。复查暗底字幕、细线和运动边缘。
- 基础流程 `--flow auto` 先试小范围平移、稀疏光流和局部变换。已安装 RAFT-Small 且使用 --method auto 时，可在复杂缺口上用双向稠密光流复核补绘结果。校验往返位移、候选遮挡、局部轮廓和邻域色差，只借通过检查的原画区域。RAFT 提供运动估计，LaMa 估计缺失内容。两种方法都不能保证还原完全遮住的细节。
- `--flow classic` 跳过 RAFT。`--flow raft` 要求本机模型就绪，仍拒绝低可信匹配，配 --method auto 使用。`--flow off` 禁用跨帧借用及缓存复用，适合快速闪切和无法对齐的局部，不和 temporal 同用。OCR 仍按镜头追踪文字位置。
- reviewRanges 是建议复看的源帧区间，左闭右开，每类最多列 100 组。reviewCounts 为各类完整组数。shotEdge 标记修复涉及的镜头首尾两帧，rapidMotion 为快速变化，alignmentRejected 为双向匹配未通过，estimatedDetail 为高风险补绘。operations.raft 与 operations.flowRejected 按补丁计数。复看转场前后、文字刚消失的帧和细线运动，检查跳变、断线和暗点。OCR 只检查文字。

```sh
vcut repair subtitles in.mp4 repaired.mp4 --flow auto --cuts 90,155 --run
vcut repair subtitles in.mp4 independent.mp4 --flow off --run
```

### 复杂背景下的对白

- 对低分辨率横屏的漏检或偏心短句，放大底部区域并增强局部对比度再识别。同镜头内按笔画特征检查字幕的出现和消失。相邻采样识别到更长的句子时，只在本帧额外笔画也匹配时延伸选区。上下两行仅边沿相交时，保留两行分别生成遮罩。
- 自动识别的亮色对白优先从笔画向外扩展，尽量保留字下方和字间的干净底图。检测到粗黑描边、短字或笔画支撑不足时回到宽遮罩。手动选区和整框遮罩沿用原有范围。
- 连续帧同一区域的补绘可能有明暗跳动。自动模式仅在遮罩高度重合、外围和补绘像素都较稳定的地方轻度混入上帧结果。切镜、剧烈变化、镜头首尾两帧和 `--flow off` 跳过这一步。回执 `operations.stabilized` 按应用过这一步的补丁计数，可能和补绘次数重合。
- 复检要点包括花纹和招牌有没有被抹掉，椅背、衣褶和水面有没有跳动，闪光时双行对白是否残留。OCR 可能漏掉单字或把装饰图案当成文字。没有无遮挡底图的精细纹理仍然只能估计。
- 有干净对照时，在同一组源帧上加测试字再修复。用固定像素范围报告修复与原片的平均绝对差、两者残差的相邻帧变化和外圈误差。各组使用相同解码方式，避开拼接边界。原生硬字幕没有干净对照时不报告这些数值。

### 可选的 RAFT-Small

本机先准备下方修复环境，再安装与 torch 2.9.1 配套的 torchvision 0.24.1。权重来自 [TorchVision RAFT-Small C+T V2](https://download.pytorch.org/models/raft_small_C_T_V2-01064c6d.pth)。安装和加载均按固定 SHA-256 核验，不随发行包分发。未安装权重时 auto 只用经典对齐；权重损坏时会说明缺项，可选 classic。

```sh
uv pip install --python "$HOME/.local/share/vcut/repair/.venv/bin/python" torchvision==0.24.1
python3 tools/install_repair.py --raft /path/to/raft_small_C_T_V2-01064c6d.pth
vcut deps raft
```

## 找字和复查

在装有 Swift 和 Vision 的 macOS 上使用 FFmpeg 和 ffprobe。用原片已知有字的片段检查取样范围，再在修复片中复查。OCR 读取视频画面，不会把单独的字幕流叠到画面上。

```sh
vcut deps ocr
vcut repair ocr input.mp4 --fps 3
vcut repair ocr output.mp4 --start 57 --end 59 --fps 0 --roi 0,900,1920,180
```

时间单位为秒，区间不含出点。默认每秒约 3 帧。0 为逐帧，长片先缩小范围。ROI 用未自动旋转的编码像素，依次为左、上、宽、高。JSON 的 sampled 是实际取样数，hits 仅含命中文字的帧。sample 为从零开始的取样序号，seconds 是相对于原文件开头的秒数。items 包含 text、confidence 以及相对取样区左上角的归一化 box [x,y,w,h]。亮底漏检时复扫不同宽高的字幕带。逐帧检查切点、短行及淡出。文字框不能直接当作精细遮罩。

## 可选的 Big-LaMa

已测试 Python 3.12 和 Apple Silicon。使用 CPU 或可用的 MPS。单独运行 repair ocr 和 repair colors 时无需安装。模型独立存放在用户目录。安装器仅校验并复制已有文件。程序和发行包不包含权重。以下为本地安装示例，可通过 VCUT_REPAIR_PYTHON 指向其他可信解释器的绝对路径。

```sh
uv venv --python 3.12 "$HOME/.local/share/vcut/repair/.venv"
uv pip install --python "$HOME/.local/share/vcut/repair/.venv/bin/python" av==16.1.0 torch==2.9.1 numpy==2.2.6 opencv-python-headless==4.12.0.88
python3 tools/install_repair.py /path/to/big-lama.pt
vcut deps lama
```

使用 [Big-LaMa TorchScript 权重](https://huggingface.co/okaris/simple-lama/resolve/d5706085cdbdd5eb72503fdcd9fa648e952cfa53/big-lama.pt)。SHA-256 为 `7ba7aa7ac37a4d41fdbbeba3a2af7ead18058552997e3a3cd1a3b2210c9e6b4c`。安装和加载时均检查摘要。仅使用可信来源，运行时不下载。另见 [LaMa 项目](https://github.com/advimman/lama)。

```sh
vcut repair fill frame.png residual.png fixed.png
vcut repair fill frame.png residual.png fixed.png --run
vcut repair fill frames masks repaired --run
```

输入单张 8 位 RGB PNG 和等尺寸 8 位单通道 PNG，或两组同名 .png 目录。值大于等于 128 的像素会被替换。目标必须不存在。预检检查文件配对、格式、尺寸、模型摘要和遮罩面积。补绘时只把修复结果写回遮罩内，空遮罩保留全部原像素。每张图的遮罩外接矩形向各边扩展至多 64 像素，超过 210 万像素先分区域。输出 PNG 不继承源文件元数据。

同镜头有真实底图时先对齐借帧，排除候选帧自身的字和不可见区域。只给模型剩余缺口。逐帧补绘可能改动纹理或造成闪动。前景系带、衣褶与硬边需要逐帧对比，必要时按原结构接线。保留源时间戳、色彩与音轨映射。8 位 PNG 只用于 SDR 局部处理，不承担 HDR 或高位深回写。

## 色彩元数据

```sh
vcut repair colors input.mp4 output.mp4
```

使用 ffprobe 读取第一条非封面视频流，输出 source、output、different、unspecified 和 sameTags。different 的每项是 [原值,新值]。有差异也会正常返回 JSON，调用方按目标色彩规范决定能否交付。双方都未声明时 sameTags 仍可能为真。检查色彩范围、矩阵、原色、传递特性、像素格式、色度采样位置与位深。HDR 附加数据需另查。标签一致不能证明像素转换正确，仍需检查接缝与实际画面。
