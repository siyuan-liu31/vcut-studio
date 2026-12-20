# VCut Studio 维护索引

校准于 2026-12-20。入口 main.go 调用 Go MCP SDK 和官方 Node STDIO。parse.go 解析业务参数，run.go 仅跟随同一任务或导出请求的心跳。操作卡片和审批返回 E_INPUT。错误恢复不自动重发写入。工具目录来自运行时 mcp-catalog.json，更新后通过 vcut tools 和 vcut help 名称 --schema 检查变化。

install.go 安装内嵌的 npm 锁文件及精简 Skill。Codex 直接注册同一连接器，绕过 Go 封装也能核对任务。update.go 维护用户私有副本。libtv.go 只调用官方可执行文件，generate 读取单节点两次，指纹绑定配置与估算。不能通过裸 --run 提交。旧 cutcli 命令走外部进程。

更改入口时同步 help.go 和 skills/vcut。构建与测试见 README。包内容由 package.py 白名单决定，不加入用户配置、媒体、登录信息和 node_modules。

0.2.0 新增 find.go。默认从明确配置的可信目录加载 manjian 现有模块。assetctl 与夸克分别走独立 CLI，只选一个后端，索引不自动更新。夸克按 JSONL 的 result 与 artifact 解析，保留 notice。媒体用 media.go 执行本地 FFmpeg，校验生成结果后再交付。plugins.go 定义各功能的依赖和 HyperFrames 接口。缺依赖用 E_DEP，不能转其它付费服务重做。外部 Skill、账号、工具二进制和库路径不进入分发包。

## 0.3.0 通用库

index.go 管理按库名隔离的用户 JSON、临时文件替换与写锁。相对路径生成 ID，人工标签按 ID 保留。local_search.go 负责来源选择、文本筛选、图片和视频指纹。find.go 继续管理旧版 clips、asset 和 quark。--index 或 --source local 显式进入通用库。存在漫剪配置或旧模块链接时沿用旧来源，包括挂载离线情况。旧源失败时不自动转入新库或云端。

基础通用库仅用 Go 标准库。ffprobe 增加元数据，FFmpeg 按三个时点生成缩略颜色指纹。运行数据不打包。index_test.go 使用临时目录。CI、四语 README、examples/demo.py 及 docs/local-index.md 与源码一同维护。Linux 包面向基础离线能力，剪映官方连接器仅支持它声明的平台。

## 0.4.0 本机画质处理

enhance.go 实现 upscale、interpolate 和 enhance。默认预检，--run 才渲染。topaz.go 将支持的 Proteus 参数映射到应用内 FFmpeg。svfi.go 为 OLS 创建独立 INI，丢弃 GUI 队列，重置输出、时间段和完成动作。按阶段核对 ffprobe 参数，在目标目录的临时子目录内生成，通过硬链接发布已验证的结果，避免覆盖。失败时保留诊断目录。E_TOPAZ 和 E_SVFI 分别对应 14 和 15，依赖缺失用 9。仅在 macOS 实机验证，测试不要求安装商业引擎。详见 integrations.md。

## 公开源码和工作流

内置 Skill 与 CLI 一起构建。按 README 的安装步骤核对 `vcut version` 和 `vcut update --only skill --apply`。剪辑审核流程见 [AnimeFlow 漫剪 Skill](https://github.com/siyuan-liu31/animeflow)。旧引擎组合命令维持先超分后补帧。docs/showcase 的静音示范仅供非商用展示。docs/benchmarks/anime-4k 包含另行获准的评测和静音节选，媒体不随安装包分发。禁止把用户媒体库、凭据和本地配置加入版本库。

## 0.4.1 安全修订

go.mod 指定 Go 1.27.5 或更高版本，x/sys 升至 v0.44.0。发布时在干净目录构建并用 `go version -m` 核实每个目标的工具链，执行源码及各平台二进制的 govulncheck，核对实际下载的压缩包与 SHA256SUMS。可选剪映连接器仍锁定在原版本，基础离线功能和索引格式不变。

## 0.5.0 本地动漫引擎

enhance.go 将显式 --engine anime 交给 anime.go。planAnime 计算补帧、4K 有效尺寸、混合与补边。默认旧命令的预设和顺序不变。plugins.go 的 deps anime 检查全套依赖，具体任务仅校验计划需要的文件。anime_worker.py 由 Go 内嵌，在隔离 Python 进程内校验 SHA-256，加载本机模型，按 PTS 流式解码，先补帧再超分。禁用外部下载，输出先写同目录临时文件，校验后用硬链接交付。输入有音轨须显式 --mute。

JSON 的 plan 标明各步及有效尺寸，metrics 记录调用帧数和耗时，elapsedSeconds 含进程启动和模型加载。与公开报告的预热数据分开。测试见 anime_test.go，实机用短片分别检查 deps、预检、渲染、ffprobe 与完整解码。tools/install_anime.py 校验上游原始 ZIP 和 PTH，按白名单安装。更换模型版本须同时核对安装器和 worker 的哈希、[安装指南](anime.md)及各平台包。环境变量、受支持的模型文件与命令见 [集成文档](integrations.md#本地动漫补帧与-4k-超分)。

## 0.5.2 本地个人字幕预设

main.go 优先分发 captions presets 和 captions apply，其他字幕子命令沿用旧入口。captions.go 读取 macOS 剪映 Text_V2 v6 的受支持样式，检查本机字体及光效资源。对可读副本的指定底部字幕轨更新富文本和变换，保留兼容描边字段，使用 json.Number 保留大整数。默认预检，--run 仅用硬链接另存到剪映用户目录之外。无联网、原地修改或递归处理复合片段。范围见 [集成说明](integrations.md#剪映个人字幕预设)。captions_test.go 仅使用合成数据。

## 0.5.2 变速与逐帧取样

enhance.go 为 anime 的 interpolate 与 enhance 接收 --speed、--frames、--curve。retime.go 将定长、倍率、预设或两列 CSV 转成源秒数，以单调三次插值保持关键点与停顿。anime.go 预检并在工作目录落表。anime_worker.py 按每个目标时间取样，按需插帧，复用定格，最终才超分。成片按目标帧数和帧率验收，映射表与视频均独占创建。无参数时沿用普通流程。见[约定](anime.md#变速与逐帧取样)。retime_test.go 使用合成测试，已安装模型时用 `VCUT_TEST_ANIME=1 go test -count=1 -run TestRetimeIntegration ./...` 复验实际编码。

## 0.6.0 本地参考调色

main.go 分发 color，color.go 解析选项、选择输入方式与读写参数。color_style.go 管理 root()/styles，名称.json 为独立 v1–v4 调色参数，default.json 为本机默认名称。style save 可从 grade 或 reference 建立风格，命名写入不覆盖。preview/apply 支持显式参考、参数、预设、命名风格和 --no-style。省略来源时读取默认项，未设置则恒等映射。损坏的选择文件不影响列表，显式清除时先备份。全量依赖检查验证 haldclut 时间同步，渲染仅检查所选模式的滤镜。长取样序列通过 FFmpeg 支持的文件参数传入。回执包含 styleSource，使用库内风格时另有 styleName。风格不进分发包。color_media.go 调用 FFmpeg 和 ffprobe 取样、执行 LUT 和校验交付。color_model.go 计算 SDR 的分段色偏、明暗、饱和度与色域限制，color_preview.go 内嵌 color_preview.html。参考图只取图像，视频取样禁用音频。color_adaptive.go 按镜头匹配参考分布，逐帧平滑并隔离短暂闪光。color_stream.go 校验目标恒帧率、逐帧提取缩略统计并向 FFmpeg 输送 RGB48 Hald 色表，预览按帧号选取。color_reference.go 全帧扫描，确定性聚类并保存真实帧的统计。v3 按镜头和逐帧匹配最近三张，80% 镜头与 20% 平滑帧混合。color_finish.go 在 Hald 格点上预混两种映射，空间光效经 FFmpeg 处理。动态配置默认 version 3，兼容 version 2。可选 --vision semantic 或 full 生成 version 4。color_vision.go 通过管道发送 RGB 关键帧给内嵌 color_vision.py，CPU 上用 CLIP 和可选 YOLOX 进行推理。参考片在 color_candidates.go 分镜和联合选帧，最多分析 3072 帧、保留 512 帧。color_cache.go 以内容、区间、模式、方向、模型摘要和算法版本索引本机参考特征，--run 才写入，算法变化需更新 referenceRevision。状态与目录见 docs/color.md。目标每镜最多三个干净帧，共享视觉代价，镜头与逐帧统计共同参与排名。vision 保存参考向量、旋转方向和可选布局与人物框，adaptive.visualShots 记录目标关键帧和人物框。运行 vcut deps vision 校验独立环境，VCUT_TEST_VISION=1 开启本机模型回归。工具与源码按 package.py 白名单分发，权重仅用户本机安装。复用时按目标重算。--static 与旧版 version 1 沿用固定 LUT。保留目标分辨率和时长，字段和约束见 [调色指南](color.md)。HTML 包含缩略图，保留在本地。测试用 go test -run TestColor ./...，打包要包含 HTML 模板，不含审片输出。
