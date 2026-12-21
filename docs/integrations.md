# 剪映、HyperFrames 和外部素材库

终端命令和 Codex Skill 名为 `vcut`。日常查询、编辑和导出通过剪映官方 MCP 完成。程序在本地处理轮询，只输出一份 JSON 摘要。需要原生交互时，Codex 可以直接调用同一个官方连接器。可选接入 cutcli 和 LibTV。社区项目，与剪映及其他工具厂商无隶属关系。

## 安装

[通用索引](local-index.md)无需剪映。剪映连接器适用 macOS Apple Silicon、macOS Intel、Windows x64。使用剪映桌面版，需 Node.js 18.17 或以上及 npm。Codex 集成另需本机可用的 codex 命令。兼容工具可单独安装。仅使用已有 cutcli 或 LibTV 时可直接运行对应命令。

先按 [README 的源码安装步骤](../README.zh-CN.md#安装-vcut)构建并运行 `vcut version`。若已拿到独立分发的二进制包，核对来源和 SHA256SUMS 后解压。二进制未经开发者签名或公证。

macOS 使用二进制包时，在解压目录执行以下命令。已按 README 安装到 PATH 的用户从 `vcut install` 开始。

```sh
mkdir -p "$HOME/.local/bin"
install -m 755 ./vcut "$HOME/.local/bin/vcut"
export PATH="$HOME/.local/bin:$PATH"
vcut install --skill --codex
vcut doctor
vcut list --limit 3
```

Windows PowerShell 在解压目录执行以下命令。需要在其他目录运行时将 vcut.exe 所在目录加入用户 PATH。

```powershell
.\vcut.exe install --skill --codex
.\vcut.exe doctor
.\vcut.exe list --limit 3
```

只用终端可执行 `vcut install`。只用精简 Skill 可执行 `vcut install --skill`。加 `--codex` 时检查并注册原生 jianying 服务，已有条目不改。重新打开 Codex 会话后可用 `$vcut`。使用 `codex mcp get jianying` 检查配置。客户端能否显示预览与交互卡片取决于 MCP Apps 支持。CLI 轮询节省的是中间回执，客户端仍可能加载原生 MCP 定义。

## 选用素材和剪辑工具

`vcut plugins` 显示已接入的工具和缺项。用 `vcut deps media` 或 `vcut deps clips quark` 只检查当前需要的功能。缺项返回退出码 9、`E_DEP` 和对应的安装建议。依赖检查本身不安装、不登录、不检查素材内容。功能分别独立，缺少云端工具时仍可用本地剪辑。

| 来源 | 命令 | 依赖及边界 |
| --- | --- | --- |
| 漫剪库存 | `vcut find 回头 --source clips --max-seconds 4 --limit 3` | 已接入漫剪时默认查本地清单或 SQLite。结果 path 为已剪文件，剪辑从零秒开始 |
| 画面指纹 | `vcut find --source clips --similar CLIP_ID --limit 3` | 只查已有索引，距离越小画面越相近，动作需另行确认 |
| 创作资产库 | `vcut find --source asset --kind clip --person 人物 --action 奔跑` | assetctl 0.5.0，可用 --library 指定已有主库。sourceRange 为原片微秒区间 |
| 固定版本 | `vcut find --source asset --resolve ASSET_ID --revision 2` | 返回文件或片段及其源资产 ID，默认遵循 assetctl 库配置 |
| 夸克网盘 | `vcut quark search 片头 --type video` | 使用夸克官方登录态。只搜索，返回官方预览和结果清单路径。无命中不会自动换词 |
| 本地剪辑 | `vcut media cut in.mp4 3:5,0:1 out.mp4` | 先取第 3 到 5 秒再接开头 1 秒。需要 FFmpeg、ffprobe、libx264，首条视频和可用的首条音轨重编码，保留静音 |
| 视频参数和抽帧 | `vcut media probe in.mp4`、`vcut media frame in.mp4 2 shot.png` | 使用本地文件，输出目标须不存在 |
| HyperFrames | `vcut hf lint demo`、`vcut hf check demo`、`vcut hf render demo -o out.mp4` | 指向可信 HTML 工程。检查默认摘要，加 --json 返回原始报告 |

本地漫剪检索需要 Python 3.10+ 和另行安装的漫剪工作室。将 VCUT_MANJIAN_HOME 设为含 manjian/search.py 的可信项目根目录，MANJIAN_ROOT 指向含素材清单.csv 的目录。检索模块来自代码目录，素材目录只放数据。相似搜索还需要 .manjian/visual-v1.jsonl。不会主动建索引。assetctl 由创作资产库单独提供，放入 PATH，库版本管理由其负责。两个本地项目和用户素材均不随安装包分发。

默认不会将本地查询发到网盘。夸克需安装官方 quarkclouddrive Skill 或同名 CLI。明确指定 quark 后，关键词和筛选条件将交给夸克。--limit 只限制展示，官方 CLI 可能在本地生成完整 JSONL。后续操作应读取官方结果清单。Codex 按官方 Skill 处理会话追踪与通知，使用 VCUT_QUARK_SESSION_INPUT、VCUT_QUARK_SESSION_ID 和 VCUT_QUARK_UPDATED 传递相应参数。CLI 不自动读取聊天记录、登录或下载文件。

HyperFrames 使用 Node.js 22.19+，可通过 `vcut update --only hf --apply` 安装私有 CLI。首次渲染可能下载浏览器。若已有 Chrome，可设置 HYPERFRAMES_BROWSER_PATH。Codex 视频理解仍由宿主提供，未移植或分发内部工具。

## 日常使用

| 想做的事 | 命令 |
| --- | --- |
| 找工程、翻页 | `vcut list --query 片头 --limit 3`，下一页沿用条件加 `--cursor` |
| 查看工程状态 | `vcut state --fields agentSessionReady` |
| 打开已有工程 | `vcut project open PROJECT_ID` |
| 计划粗剪 | `vcut ai create --file ./shot.mp4 --text '剪去开头空镜'` |
| 计划修改 | `vcut ai edit PROJECT_ID --text '核对字幕错字'` |
| Hub 计划 | `vcut hub create --text '制作产品介绍短片'` |
| 续查原任务 | `vcut task wait TASK_ID --kind editor` |
| 计划导出 | `vcut export PROJECT_ID --dir ./exports --resolution 1080P` |
| 参数和约束 | `vcut help export`、`vcut help errors`、`vcut help all` |
| 官方接口 | `vcut tools`、`vcut help get_task --schema`、`vcut mcp call list_projects --args '{"pageSize":1}'` |
| 原生 STDIO 服务 | `vcut mcp serve` |
| 旧版能力 | `vcut keyframes add --help`、`vcut masks add --help`、`vcut draft zip --help`、`vcut cloud render --help` |

替换示例 ID。首次传任务前看 `vcut notice`。剪映会接收任务、素材及必要信息，创作任务可能扣积分。AI 创作需显式加 `--submit`。建工程、取消、导出需 `--confirm`。这些操作默认只输出计划。原生 `mcp call` 非只读调用需 `--execute`，仅作一次调用，三个标为 App 的工具只供卡片使用。打开工程、状态查询可能唤起客户端。旧命令透传，写入、上传、发布和渲染直接生效。

长任务建议指定稳定的 `--request-id`。默认在本机等待，`--once` 只返回单次快照，`--timeout 10m` 只停止等待。出现故障时按 JSON 的 code、nativeCode 和 mcp 字段定位。已受理或结果未知时只查原工程、原任务或文件。不要重复提交、切换模型或自动同意费用。Hub 需要在当前宿主看到画布后按原回执续接。遇到问卷、付费或登录，先让用户处理。成功返回也要检查 answer 及产物。用 `--fields 字段,嵌套.字段` 补充摘要。完整结构化回执 `--raw` 可能含本机路径及临时凭据，避免公开粘贴。

## 剪映个人字幕预设

从 v0.5.2 起，正式安装包支持 `vcut captions presets` 和 `vcut captions apply`。macOS 本机可在剪映「文本 → 我的 → 个人预设」保存或查看样式。以下命令直接读取当前用户的 Text_V2 文件，离线执行，无需启动连接器。

```sh
vcut captions presets
vcut captions apply --preset '示例底字' --track 1 --input copy.json --output styled.json
vcut captions apply --preset '示例底字' --track 1 --input copy.json --output styled.json --run
```

先检查列表中的 `supported`。按实际预设名称和轨道替换示例。输入为剪映用户目录外的明文时间线副本，大小上限 128 MiB。`--track` 是从 0 起算的 `tracks` 数组下标，可重复传入。复合片段需要提供包含字幕的内层时间线。预检成功后用 `--run` 在已有目录中独占创建新文件。文件系统须支持硬链接。

当前适用于 v6 的底部居中纯色文字，支持加粗、描边和轮廓光。字体与效果需要存在于本机缓存。仅更换指定轨道的单样式字幕，保留原句、时码和其他轨道。共享素材、旋转、关键帧、混合样式或顶部文字会阻止整次另存。不会复制预设示例句或封面。结果引用本机缓存路径，请勿公开分发。另存结果不会自动装入剪映。导入工程后应在画面中复查长句、位置与发光。

`vcut help captions add` 等既有命令仍通过原有工具执行。新子命令失败时不会切换工具重试。

## LibTV

`vcut libtv models Seedance` 精简显示模型名。使用 `vcut libtv node --help` 建立或修改节点，`vcut libtv download --help` 下载成品。项目、画布和登录态沿用官方 CLI。原生节点修改直接生效。以下示例仅读取已配置的单个视频节点，数字为演示，实际用当前配置已有的单条估价。

```sh
vcut libtv generate SHOT --project CANVAS --model 'Seedance 2.5' --credits 100 --refs none
```

程序核对保存的模型、时长、数量、分辨率、模式和视频列表。接口未提供独立报价命令，积分由传入估算计算。先核对实际接线，包含视频或链接时不可声明 none。不能判断参考素材或费用时先停下。Seedance 2.5 建节点时显式设置 480p。单价超过 20 积分/秒、高于默认分辨率、使用视频参考分别需要用户批准，详见 `vcut help libtv`。核对后在原命令加 `--check 上次校验值 --submit`，CLI 再读一次配置并使用官方同步生成命令。校验值用于检查变更，不能证明用户已授权。不要重复执行。下载后的本地文件可以用 `vcut ai create --file` 接入剪映。

为便于逐条核对，包装层不开放直接 --run、整组重跑、超分和样片转正片提交。原生剪映任务无法用 LibTV 的估价规则自动核对，明确要求 LibTV 时请走 libtv 子命令。

## 本地动漫补帧与 4K 超分

[按系统安装模型并验证](anime.md)。从 v0.5.0 起，通过 `--engine anime` 选择独立引擎。已在 Apple Silicon 上实测。此流程不调用 Topaz、SVFI 或远端服务。未指定引擎的旧命令保持原有行为。

准备 FFmpeg（含 libx264）、ffprobe、可信的 Python 环境和本地模型。实测使用 Python 3.12、PyTorch 2.16、OpenCV 和 NumPy。设置 `VCUT_ANIME_HOME` 为运行目录的绝对路径，默认是 `~/.local/share/vcut/anime`。目录内的 `.venv/bin/python` 或 `.venv/Scripts/python.exe` 优先于系统 python3。可用 `VCUT_ANIME_PYTHON` 指定解释器绝对路径。

| 相对于运行目录的路径 | 文件 |
| --- | --- |
| `r426/flownet.pkl` | RIFE 4.26 归档 train_log 中的权重 |
| `r426/IFNet_HDv3.py` | 同一归档的网络定义，保留原始换行 |
| `anime.pth` | Real-ESRGAN 的 realesr-animevideov3.pth，更名后放入 |

文件按源码 anime_worker.py 的 FILES 表逐一校验 SHA-256。模型和第三方网络定义均需自行准备，遵循各自许可。程序不下载或安装依赖。先用 `vcut help enhance` 核对当前可执行文件支持该参数。

```sh
vcut deps anime
vcut enhance input.mp4 output.mp4 --engine anime --style 3d
vcut enhance input.mp4 output.mp4 --engine anime --style 3d --run
```

- 无 `--run` 时仅预检。请使用短的单镜头、逐行 SDR、无旋转、方形像素、宽高为偶数的本地视频。目标为新的静音 MP4。有音轨时另需 `--mute`，原文件保持不变。用 `--keep-work` 保留日志和计时文件。出错查看 work 目录下的 anime.log。
- 先按源时间戳补至 60 fps，约 23.976 和 29.97 fps 的片源默认补至 60000/1001，已达到约 60 fps 的输入保持原帧率。可用 `--fps` 指定不低于输入且不超过 240 的帧率。仅补帧用 `interpolate` 并指定更高目标。仅超分用 `upscale`，需恒定帧率。两条命令也要传 `--engine anime`。
- 2D 用 `--style 2d`，相邻近重复帧可合并为同一动作，保留时间长度，超分混合 100%。3D 用 `--style 3d`，默认与未知风格均不去重，混合 70%。不存在按固定间隔抽帧的步骤。自动切点判断可能漏检，跨镜头先切开。0.5.2 起 `interpolate` 和 `enhance` 支持[按动作曲线取帧](anime.md#变速与逐帧取样)，可按原尺寸试剪或直接输出 4K。
- `--strength 0..100` 指模型输出占比，余下为常规 Lanczos 缩放。0 跳过超分模型。按比例适配 3840 × 2160，竖屏为 2160 × 3840，必要时居中补黑边。放大超过 4 倍时用 Lanczos 继续缩放。已达到有效目标尺寸时跳过超分模型。
- 核对 plan.ContentWidth、ContentHeight、Frames 和 Stages。执行后检查 result 与 metrics。elapsedSeconds 包含 Python 启动、模型加载和处理，不含前置检查和最终验证。公开评测的独立脚本另计预热后的时间。

## 在 Mac 上超分与补帧

在 Apple Silicon 上以 Topaz Video AI 7.1.4 和 Steam 版 SVFI 8.9.5 验证。两款程序、授权和本地模型需自行准备。先启动一次 SVFI 完成 OLS 初始化，运行时保持 Steam 登录。使用本机可信的 JSON 和 INI，勿加载陌生来源的预设或模型。

```sh
vcut deps topaz svfi
vcut enhance input.mp4 output.mp4 --topaz-preset ./uhd.json --svfi-preset ./rife.ini
vcut enhance input.mp4 output.mp4 --topaz-preset ./uhd.json --svfi-preset ./rife.ini --run
```

命令按整段视频执行。建议先截取短片。只做其中一步可用 `upscale` 或 `interpolate` 并只传对应预设。输出为静音 MP4，有音轨的输入需要明确加 `--mute`。源文件和预设保持原样。成功后清理临时目录，加 `--keep-work` 保留。出错按回执的 work 定位日志，里面可能包含个人路径。

- Topaz 使用应用内 FFmpeg，读取预设名或明确的 JSON 路径。限 16:9 逐行素材、锁定比例无裁剪、Proteus v4 单次增强（auto=1）、4K UHD、动态 H.264 High 高质量 MP4。关闭其他滤镜、加噪、焦点修复和 LUT。应用包路径可用 VCUT_TOPAZ_DIR 指向 Contents。
- SVFI 默认读 OLS/SVFI.ini。可改用导出的单任务 INI。选 RIFE，目标帧率高于输入，关闭超分、慢动作、裁剪和自定义编解码。按实际输入帧率处理。VCUT_OLS_DIR 指向含 one_line_shot_args 的运行目录，VCUT_SVFI_ROOT 指向 Steam 安装目录。可用性检查只核对文件，授权与 GPU 运行状态由厂商程序判断。
- `vcut update` 不替换这些程序、模型或个人预设。请通过各自客户端更新。发行包仅包含调用代码。

## 更新与卸载

`vcut update` 默认只查，`vcut update --apply` 可安装或更新私有连接器、cutcli、LibTV、HyperFrames 和内置 Skill。可用 `--only mcp|hf|libtv|cutcli|skill|vcut` 只处理其中一项。已安装版本来自 PATH 或私有目录，私有副本优先。使用供应商 HTTPS 发布渠道，外部二进制进行版本校验，未验证独立厂商签名。更新后重启连接器。Skill 被手动修改时保留原文件。可从 [GitHub Releases](https://github.com/siyuan-liu31/vcut-studio/releases) 手动下载。内置更新器不自动拉取 VCut 程序，使用 `vcut update --from ./新版/vcut --apply` 指定已核验的本地程序。检查也会执行该程序读取版本。一起升级时各组件分别报告结果。

卸载时只移除本工具创建的条目。核对后可用 `codex mcp remove jianying` 移除注册，先备份 .local/share/vcut/indexes 内的手工标签和索引，再按需移除外部工具目录、安装的 vcut 文件和 CODEX_HOME/skills/vcut（默认 ~/.codex/skills/vcut）。不需要清理剪映工程。

## 从源码构建

Go 1.27.5+。在源码目录运行 `go test ./...` 和 `go build -trimpath -o vcut .`，Windows 输出名用 vcut.exe。运行 `./build.sh` 交叉编译五个目标，`python3 package.py` 打包。测试使用模拟回执，不触发真实生成。

封装代码使用 MIT 许可。Go 依赖许可见 THIRD_PARTY_NOTICES.txt。外部工具由使用者按需从各自渠道安装并遵守对应条款，未随源码或二进制分发。参考[剪映官方说明](https://jianying.com/jianying-pc-mcp.md)和 [cutcli 文档](https://docs.cutcli.com/zh/)。
