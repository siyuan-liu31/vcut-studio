# VCut Studio 维护索引

[新时间线合同](otioz.md) 由 timeline.go 校验轨道、帧范围及 STDraft 快照。editor.go 按后缀、用户偏好和本机配置选路，仅影响新文件。otioz.go 核对素材流和范围并按路径去重打包，timeline_local.go 用 FFmpeg 预览。测试覆盖单端、双端和离线。旧工程命令不经选路，不自动上传或回退。

入口与检索校准于 2027-01-02。国内剪映入口 main.go 调用 Go MCP SDK 和官方 Node STDIO。parse.go 解析业务参数，run.go 仅跟随同一任务或导出请求的心跳。操作卡片和审批返回 E_INPUT。错误恢复不自动重发写入。工具目录来自运行时 mcp-catalog.json，更新后通过 vcut tools 和 vcut help 名称 --schema 检查变化。

install.go 安装内嵌的 npm 锁文件及精简 Skill。Codex 直接注册同一连接器，绕过 Go 封装也能核对任务。update.go 维护用户私有副本。libtv.go 只调用官方可执行文件，generate 读取单节点两次，指纹绑定配置与估算。不能通过裸 --run 提交。旧 cutcli 命令走外部进程。

更改入口时同步 help.go 和 skills/vcut。构建与测试见 README。包内容由 package.py 白名单决定，不加入用户配置、媒体、登录信息和 node_modules。各语言 README 共用 [VCut 图标](brand/vcut.svg)，由 package.py 的 common 清单随每个平台包及源码包分发。

2026-12-29 本地 clips 检索支持 --must、--any、--prefer、--exclude 和 --semantic。find.go 只负责转发和保留 diagnostics.agent 与 items[].evidence，业务规则在工作室中。其他后端不消费这些参数。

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

## 0.7.0 动效与参考运动

motion.go 注册 motion analyze、校验自定义轨道并解三次贝塞尔。retime.go 的双向 CSV 显式启用。anime.go 将稠密相机轨道写到私有工作目录，anime_worker.py 在动效、倒放、最近帧预览或 2D 补帧时加载内嵌 motion_worker.py。正向解码后按时间取样，倒序积压帧缓存到临时文件，按输出序施加跟踪、模糊与变换。渲染独立检查原始切点。v1 参考运动报告供 AnimeFlow 使用，字段见[动效说明](motion.md)。测试使用 VCUT_TEST_ANIME=1 go test ./... 与动漫环境下的 python -m unittest motion_worker_test，权重留在用户目录。

## 本地文字复检和补绘

内置 skills/vcut 提供命令入口。独立的 [remove-video-watermark](../skills/remove-video-watermark/SKILL.md) 随源码提供，含分镜修复、半透明水印标定和接缝检查。安装方式见 [配合 Codex](repair.md#配合-codex)。

repair.go 分发 repair ocr、fill 和 colors。前者通过 FFmpeg 将采样帧送入内嵌的 repair_ocr.swift，用 showinfo 关联视频时间戳。fill 用独立解释器执行内嵌的 repair_lama.py，处理单对或同名目录 PNG，默认只检查，--run 才写入。tools/install_repair.py 和 worker 共同固定校验 big-lama.pt，权重置于 root()/repair，不能进入包。colors 读取 ffprobe 色彩属性并报告差异及缺失字段。参数与限制见[修复工具](repair.md)。测试用 VCUT_TEST_REPAIR=1 go test -count=1 -run TestRepair ./...。

## 修复模型和显存

repair_video.go 内嵌 repair_sttn.py。Router.plans 对独立解码的帧分镜、分段、重叠分块，与 window 按源帧号核对，再按遮罩回贴。--model auto 默认调度，base 走 Restorer。显式 STTN 失败直接报错，自动选择时用 modelStatus、modelWarnings 和 modelRanges 追溯。STTN、LaMa 和 RAFT 共用 ModelSlot，换模型、结束和异常路径释放，--low-memory 缩小推理批次和参考帧缓存，memory 报告 MPS 采样。tools/install_repair.py 与 repair_sttn.py 固定权重摘要。校验用 vcut deps sttn，真实模型测试设置 VCUT_TEST_REPAIR=1 VCUT_TEST_RAFT=1 VCUT_TEST_STTN=1 并运行 python -m unittest repair_video_test repair_sttn_test。详见[模型与回执](repair.md#多模型自动选择)。

## 整片去字幕和角标

repair_video.go 负责 repair subtitles、watermark、both 的参数、依赖、私有工作目录和校验后独占交付。repair_video.py 复用内嵌 Swift Vision 与 repair_lama.py。Timeline 以源 PTS 和镜头边界取样，按局部文字特征定位。window 独立解码同镜头稀疏候选，Restorer 按上下文选择借帧、插值或补绘。PyAV 以原位深编码，FFmpeg 复制音轨并处理独立字幕流。默认不裁片。参数与回执见[修复指南](repair.md)。权重及依赖只存在本地。Go 测试和修复环境的 python -m unittest repair_video_test 可复核，VCUT_TEST_REPAIR=1 启用实际模型测试。

### 修复边界与运动模型

repair_video.py 的 Timeline.index_shots 给文字锚点分镜。window 留存首尾和换字邻帧，限制大运动时的参考距离。Restorer 在切镜与强运动时清缓存，按邻域误差筛选局部变换。exposed_pan 从同镜头上下移动中找出露出的干净底图，按对齐后的坐标排除字幕区。soften_join 在自动对白遮罩内缘做自适应羽化。对白通过 signature 比较高频笔画，使用 same_row 区分上下行。caption_mask 对亮字收紧遮罩并检查黑色描边。steady_detail 只在同镜连续帧的稳定部分减轻补绘闪烁，按补丁计入 operations.stabilized。安装可选 RAFT-Small 后再用双向运动场挑选可借用的像素。reviewRanges 输出人工复看区间，格式见 [repair.md](repair.md#镜头边界与运动复核)。模型摘要在 tools/install_repair.py、repair_video.go、repair_video.py 保持一致。测试设置 VCUT_TEST_RAFT=1 可启用真实光流校验。

## 音轨动效规划

freeze 和 recoil 按镜内 impact 分配停留或短退，重音后至少留两帧，否则返回 review。compact_pivot 按每张保留画面覆盖的原帧区间换算姿态，规划通过后才提取工作片。relay 的倍率和跨镜锚点阈值允许浮点舍入误差。相关用例见 effects_worker_test.py。

[fx](effects.md) 在 effects.go 读取内嵌 effects.json，effects_worker.py 在本地分析起音并复用 motion_worker.py 的画面检测。plan.json v1 给出全片帧、切点风险和组合建议，逐镜文件经 readMotion 验证。源时间、运动和相机分离，临时工作片只在请求 compact 时提取。单镜用 interpolate 或 enhance，双镜合成保留 review。fx 与历史剪映 effects 入口互不替换。回归测试覆盖接缝速度、动作锚点、额外裁切和降级。

## 漫剪审片顺序

漫剪先交原色粗剪，核对选角、表情与歌词、动作、转场、速度和音画同步。粗剪只用原素材或代理，变速按最近源帧预览。待审期间不套滤镜、不调色、不补帧、不超分、不合成最终版。返修后重新交样，等待用户明确通过对应版本。通过后按选段回取原始单镜，先调色并保存参数，再用 RIFE 4.26 按确认曲线补帧，最后用 AnimeVideo V3 超分到 4K。保留原片，在同一项目新增精修时间线，避免重复套色，再恢复字幕和特效并复核。独立的画质测试与调色工具仍可按用户指定单独使用。

动效规划和 2D 补间共享 motion_worker.near_duplicate 的全画面及局部差分判断。compact 以 24 fps 过滤器重建时间戳，在原像素格式无损编码。effects_worker_test.py 用不同源帧率逐帧比较解码结果。发版前用动漫解释器执行 `python -m unittest effects_worker_test motion_worker_test`，再核对包内 motion、fx、repair 帮助和静音试剪。

## 双语分发

英文 README 与英文 Skill 为默认入口。update.go 安装 SKILL.md、SKILL.zh-CN.md 和 agents/openai.yaml，按文件校验本地修改。独立修复 Skill 整目录分发。package.py 显式收录两种语言的文档，评测媒体仅在仓库展示。

## 0.8.0 本机动态立绘

animate.go 负责预检、参数与路径，默认不写文件。animate_worker.py 用本机 CPU 定位面部和分割主体，按哈希核对权重。animate_player.js 与 MADO 的 motion.js 保持一致，通过离线 Chromium WebGL 2 在原图尺寸渲染。animate_video.py 将帧流写入 FFmpeg，ffprobe 完整读帧后从同目录临时路径硬链接交付。恒帧率 WebP 走独立转换分支，不加载神经网络。依赖入口为 plugins.go 中的 animate。见 [操作和环境](animate.md)。仅二进制嵌入代码，模型、个人素材和输出留在本地。

0.8.1 的 animate_video.py 按帧序号和帧率计算动画时间，按整段时长四舍五入眨眼次数。WebP 同时检查单帧时长和累计时间戳。Linux CI 通过 animate_test.py 检查计时、奇数尺寸和 RGB 逐像素一致性，无需下载模型。

本地 clips 支持 --batch、--hybrid、--suggest、--unique、--compact、--used-ids 和 --diverse。find.go 在切换工作目录前解析输入路径，保留工作室独立的 items 和 suggestions。批量响应以 batch 为根列表。find.go 校验每一组唯一的 key、必需的 items 和可选的 suggestions、visual_queue，格式错误返回 E_SEARCH。互斥的区间与融合参数在启动后端前返回 E_USAGE。

--rank-mode、--seed、--no-history 用于动态选片。ranking 返回模式、种子与历史、指纹状态。使用记录由工作室单独写入。

clips 的 --vision recall、rerank 或 both 由工作室返回独立 visual_queue 与 visual_status，不替换文字侧 items。图文索引在工作室侧单独构建。

## 本地歌曲换声

`voice.go` 负责解析 `vcut voice convert`、预检、串行调度和无覆盖交付。内嵌的 `voice_worker.py` 在独立的可信 Python 环境中执行 Kim Vocal 2 分离、Seed-VC 换声、对齐和回混。模型由用户单独提供，不打包。Agent 从 skills/vcut/SKILL.md、`vcut help voice` 和 `vcut plugins` 发现能力，用 `vcut deps voice` 检查依赖。详见[本地换声](voice.md)。

## 2027-01-02 CapCut 国际版

main.go 单独分发 capcut。capcut.go 通过 MCP Streamable HTTP 连接固定官方地址，doctor/tools/schema 仅公开发现，不发送凭据。capcut_auth.go 使用动态注册、回环 OAuth 回调和 S256 PKCE，在系统用户配置目录存取和刷新令牌。capcut_plan.go 负责粗剪、STDraft 版本、渲染及通用调用的默认预检。预检默认只展示 stdraft_json 的大小和摘要，--raw 可展开。capcut_upload.go 只在显式安装时提取并校验官方脚本，上传授权走进程管道。更新上游版本要同步核对包地址、脚本位置、哈希、stdin 协议和返回结构。云端写入不自动重发。见[命令说明](capcut.md)。用 go test -run TestCapcut ./... 离线复测，只有经用户授权才运行账号或素材测试。
