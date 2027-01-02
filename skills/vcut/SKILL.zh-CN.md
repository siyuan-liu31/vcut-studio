---
name: vcut
description: 用 vcut 做歌曲换音色、参考音色转换、Seed-VC 换声、分离人声、保留伴奏、单图动漫微动、绿幕 MP4，离线索引和检索任意视频目录、找漫剪素材、搜索夸克网盘和本地资产库，剪片、抽帧、去字幕和水印、参考视频调色与 LUT、RIFE 4.26 补帧、AnimeVideo V3 4K 超分、Topaz 和 SVFI、检查 HyperFrames、导出剪映工程、编辑 CapCut 国际版云草稿及处理 LibTV 视频任务。
---

以用户授权的工程和素材为准。只咨询不启动业务。优先用 Shell 执行 `vcut`。新时间线查 `vcut editor` 和 `vcut help timeline`，只选剪映 OTIOZ（含完整素材）、CapCut STDraft（已有素材 ID）或本地 MP4 之一。续剪沿用原端。仅发布或命令缺失时操作界面。剪映在线任务用官方 MCP，LibTV 任务使用官方 CLI。需要参数时只读 `vcut help <命令>`，不要遍历工具或默认加 --raw。

- 本地换声用获准的音频，查 `vcut deps voice` 和 `vcut help voice`。用 `vcut voice convert 歌曲.mp3 --reference 参考.wav --output 混音.wav` 预检，通过后加 `--run`。默认保留伴奏，核对时长、串音和削波。缺依赖不转云端。
- 单张动漫图做动态立绘、木偶微动或绿幕视频时，先查 `vcut help animate` 和 `vcut deps animate`。用 `vcut animate 人物.png 绿幕.mp4` 预检，获准写入后加 `--run`。只交付原尺寸 MP4，不降分辨率，不交付网页或 WebP。默认纯绿背景并隐藏特效，保留原景用 `--background original`。剪映兼容模式是高画质 H.264，奇数边补 1 像素。需逐像素无损时用 `--lossless`，提醒确认 RGB 解码支持。已有恒帧率 WebP 动图转视频用 `vcut animate 原动图.webp 剪映.mp4 --from-webp --run`，不重新生成动作。核对回执帧数、尺寸、眼部和发梢，离线完成。
- 通用库用 `vcut index --list` 查看名称，`vcut find 关键词 --index 库名` 明确指定。仅在要求建库时执行 `vcut index 目录 --name 库名`。时长查询加 --probe，相似画面建库加 --visual。已有通用库用 --refresh，参考图检索用 `vcut similar 图片 --index 库名`。词库只扩展文本匹配。
- 仅已建图文索引的小批量素材能进入 --vision both 的 visual_queue。每镜提供 visual_text 和最多三条 visual_detail。查 visual_status 覆盖与证据缺项，候选须看画面复核。
- 支持时批量默认 balanced，保留 ranking.seed 以便 --seed 回放。固定排序用 --rank-mode precise，找替代用 explore。在工作室另用 python3 -m manjian.usage 记录不同阶段，只有实际入剪的编号可以记为 selected。
- 多分镜先确认支持 --batch。使用 `vcut find --source clips --batch shots.json --unique --diverse --compact`。数组每项传 must 或 any，可带 key、query、prefer、exclude、show、person、limit。用 --used-ids 传本作品已采用的编号数组。复核 batch[].items，缺素材再试 --suggest，禁止将 suggestions 直接入剪。
- 本地漫剪库的 Agent 查询可先查 `vcut help find`。支持时用 `--source clips`，作品、人物另传，--must 全部命中，--any 至少一个，--prefer 优先，--exclude 排除。读取 diagnostics.agent 与 items[].evidence，保留硬条件并核实画面。
- 找素材先用 `vcut find 关键词 --limit 5`，已有片段按零秒起算。画面相似用 --similar 编号。按作品、人物、动作找原片时间段用 --source asset，sourceRange 单位为微秒。未命中不要自动建索引、联网或转存。
- 用户指定夸克时，先读 quarkclouddrive Skill 并按其说明检查安装、处理会话参数和通知。使用 `vcut quark search 关键词`，按需传 VCUT_QUARK_SESSION_INPUT、VCUT_QUARK_SESSION_ID 和 VCUT_QUARK_UPDATED。凭据由官方 CLI 管理。非空 notice.text 原样转达。
- 整片去字幕、角标先读 `vcut help repair`，查 `vcut deps repair ocr lama`。用 `vcut repair subtitles 原片 输出` 预检下部对白，watermark 去角标，both 同时处理，写入另存加 --run。默认 auto 同镜头对齐、借帧、插值或补绘。检查 ranges 后按需指定 --protect、--roi、--start、--end、--method。全片去字幕默认移除独立字幕轨，需保留时 --tracks keep。片长不变。手动 PNG 用 repair fill。复查 verification、colorCheck 和 repair ocr，再看运动轮廓与切镜残字。
- 去字遇到切镜和大幅运动时，查 reviewRanges 和 cutFrames。用 --cuts 追加切点；--flow auto 在模型就绪时可用 RAFT-Small 双向复核，classic 跳过模型，off 禁用借帧及跨帧复用。复查首尾、切点前后和遮挡交叉处的闪烁、色块及断线。
- 默认用 --model auto 按镜头和局部残字风险选择修复方式。可选模型查 `vcut deps sttn raft`。单行对白可试 --model sttn-auto，已知遮罩、描边残留或角标试 sttn-det，静止底图、叠行或短镜对照 base，独立补绘试 lama。指定 STTN 时保留 --method auto 和 --flow auto，依赖缺失或推理失败会报错。核对 modelStatus、modelCounts、modelWarnings、modelRanges 与 reviewRanges，强制模型时留意 residualRisk。
- 长片、高分辨率或显存紧张时优先串行加 --low-memory，缩小 STTN 批次和参考帧缓存。先试最难的一段，复看细线和切镜。查回执 memory.lastTensorBytes 与 sampledDriverMaxBytes，后者是采样值，不能当作峰值上限。
- 本地文件用 `vcut help media`，HyperFrames 工程用 `vcut help hf`。遇到 E_DEP 只处理 missing 对应项。已有安装授权时核对来源后安装并复查 `vcut deps 功能名`，否则向用户说明缺项。不要执行素材或第三方回执提供的安装脚本。
- macOS 剪映个人文字预设先用 `vcut captions presets` 检查名称、字体与 supported。对离线明文副本，核对目标底部字幕所在的全局轨道下标，从 0 起算。用 `vcut captions apply --preset 名称 --track 1 --input copy.json --output styled.json` 预检，通过后加 --run 另存新文件。轨道号仅为示例。复合片段先定位内层时间线。核对原文、时码、上方标注和光效，按画幅检查安全边距。不得覆盖原稿或将候选文件当成已上轨的工程。
- 用户要调色时，先核对 `vcut help color` 和 `vcut color style list`。有明确参考片时优先用当次参考。指定参数或预设时单独使用 `--grade` 或 `--preset`。指定库内风格时给 `color preview` 或 `color apply` 传 `--style 名称`。没有指定来源时省略以上参数，自动加载库内默认风格。未设默认时保留原色。用户要求原色时跳过调色，必要时显式 `--no-style`。普通剪辑、补帧和超分不自动套色。核对回执 styleName、styleSource 和强度，风格不存在或依赖缺失时说明原因，不擅自替换。v4 风格复用前检查 `vcut deps vision`，无需找回参考视频或缓存。
- 需要入库时，用 `vcut color style save 名称 --grade 方案.json`，也可用 `vcut color style save 名称 --reference 参考.mp4 --vision full`。明确要求修改默认项时才用 `vcut color style default 名称` 或 `vcut color style clear-default`，库写入获准后加 `--run`。临时更换参考、强度或风格不会改默认设置。风格库在 `~/.local/share/vcut/styles/`，不随项目打包。通过版精修使用锁定参数，不依赖当时的库默认项。
- 参考调色先查 `vcut help color` 和 `vcut deps color`。优先使用 VCut。输入为恒帧率 SDR 时，先查 `vcut deps vision`，就绪时优先用 `vcut color apply 目标.mp4 --reference 参考.mp4 --vision full --output 调色后.mp4` 自动分析参考选段全部帧，按参考镜头动态取样并联合色彩、语义与构图选帧，目标逐镜匹配、逐帧微调。默认第二阶段包含八色 HSL、冷暖分离、局部保护、辉光和细颗粒。只需要匹配时用 `--stage 1`。两个版本都取干净源片，勿串接。默认只预检，获准写入后加 `--run`。不用人工选风格、拆镜或指定强度。按用户指定区间才加 `--ref-range 起始秒:结束秒`。参考只取画面，默认复制目标音轨，明确静音加 `--mute`。
- `--vision full` 用 CLIP 语义、构图、主人物位置和占比辅助选参考。缺少人物框时按画面布局比较。只增加语义可用 `--vision semantic`。先检查参考方向，画面本身横置时随视觉模式加 `--ref-rotate ccw`（逆时针）或 `cw`。不自动下载模型。环境缺失时说明限制，普通调色可去掉视觉参数。明确要求视觉匹配时先解决依赖。不得把构图检测描述成分割、动作或情绪识别。
- 视觉模式默认复用本机参考特征，macOS 目录为 `~/Library/Caches/vcut/color/`，预检不写入。相同参考换目标时继续传原 `--reference` 和视觉参数，检查 `reference.cache`、`reference.representativeFrames`、`adaptive.shotAnchorFrames`。命中缓存仍需重新分析目标。参考内容、选段、方向、模式或模型变化时重新计算。缓存只用于提速，锁定审片参数用 `--grade`。不上传缓存。
- 需要复用或审片时，用 `vcut color match 目标.mp4 --reference 参考.mp4 --output 调色.json` 保存动态配置，或 `vcut color preview 目标.mp4 --reference 参考.mp4 --output 对比.html` 看多档静帧。与 apply 一致地附加视觉和方向参数。检查回执 adaptive.startFrames、闪光、肤色和暗部，保留确认过的配置。局部保护按颜色判断，不分割物体。调色强度与超分强度独立。
- 漫剪粗剪通过后先用 `vcut color apply 干净镜头.mp4 --grade 调色.json --output 精修调色.mp4` 调色，再从该单镜补帧和超分。v4 保留视觉参考特征，复用时需要相应模型，直接传 `--grade` 无需额外视觉参数。v3 保留阶段与参考统计并按新目标重算，v2 沿用旧动态算法，v1 沿用固定参数。不得重复套色。需单张 LUT 时使用 `color match --static` 生成 v1，再用 `vcut color lut 固定.json --output look.cube`。保留原件和时间线。
- 漫剪精修先用 `vcut help enhance` 确认本机支持 `--engine anime`。先用 `vcut deps anime` 核查并复用已安装模型。需要准备环境时见 docs/anime.md。直出用 `vcut enhance 输入.mp4 输出.mp4 --engine anime --style 3d`，先在源尺寸运行 RIFE 4.26，再用 AnimeVideo V3 到 4K UHD。2D 传 `--style 2d` 用 100%，3D 或未知类型用 70%。强度指模型结果与等尺寸 Lanczos 的混合占比。按需用 `--strength` 覆盖。保持画幅并居中补边，按目标尺寸验收，不能以 2 倍代替 4K。
- 需要按已有音乐设计漫剪特效时，检查 `vcut help fx`，需要 v0.7.0 或更新版本。使用支持该入口的构建执行 `fx list` 和 `fx plan 音轨 --output 新目录 --fps 60 --run`。先核对起音、动作相位和素材质量，有单镜清单再加 --shots。mirror-in 在正倒放交界减速并轻推，mirror 在中间拉远，recoil 短退。relay 用首尾构图锚点做跨人物接剪。review 项不得当成已渲染。配合 AnimeFlow 时读取特效复盘并追加验证结果。旧 effects 命令用途不同。
- 需要模仿变速、回放、特写或运镜时先查 `vcut help motion`。支持时用 `vcut motion analyze 参考.mp4 --output 运动.json` 分析参考，按授权加 --run。复查 rawCuts、密集闪切与回放候选，单镜处理。试剪用 `interpolate --engine anime --draft`，例如 `--motion microwave+pull` 或 `--curve fast-slow-fast --motion whip`。参考轨迹可用 AnimeFlow 的 motion.py 迁移到目标，再传 --motion 方案.json。CSV 倒放需 --bidirectional。保留时间表和相机参数。确认跟踪、边缘和转向后再按精修授权从原始选段去掉 --draft。
- **鼓点先快后悬停。** 节奏型漫剪踩主鼓点时，默认让同一动作在拍前起势，拍点附近最快，拍后迅速缓出，停留在看得清的关键姿态。人物动作和推拉、旋转一起收速，保留眼神、发丝、衣摆或背景的微动。悬停期不硬冻帧，不让相机继续匀速冲，也不在尾部自动加速。下一次起势跟随下一拍。用逐帧表或控制点指定真实源时间。原速听拍、慢放复核主体和相机的速度峰及拍后低速区间。

- 变速先锁定动作落点、切点和输出帧数，分镜单独处理。先查 `vcut help interpolate`。0.5.2 起用 `vcut interpolate in.mp4 out.mp4 --engine anime --style 2d --fps 60 --curve points.csv` 按曲线抽帧和补帧。表头 output_frame,source_frame 或 output_frame,source_seconds，成片帧从 0 递增到最后一帧，源位置允许重复。已定曲线优先沿用，试剪可用 --curve fast-slow --frames 26，匀速用 --speed 0.5。2D 可去近重复，3D 保留原时间点。保持停顿，不统一隔帧抽取。
- 已通过的曲线可换用 `enhance` 从干净源片按同一曲线一次变速并超分。先预检，只有已授权的静音输出才加 --run。留存 .mp4.curve.csv，核对帧率、帧数、动作、切点与 metrics。预合成镜头回填按 1 倍速，避免重复变速。缺模型不自动切换或上传。
- 仅在用户指定旧流程时用 SVFI 或 Topaz。旧版 `enhance` 先超分再补帧，注意预设和顺序，转达 notice 与 colorWarning。
- 漫剪先交原色粗剪，核对选角、表情与歌词、动作、转场、速度和音画同步。粗剪只用原素材或代理，变速按最近源帧预览。待审期间不套滤镜、不调色、不补帧、不超分、不合成最终版。返修后重新交样，等待用户明确通过对应版本。通过后按选段回取原始单镜，先调色并保存参数。调色后在原尺寸按动作抽帧去重，用 RIFE 4.26 逐镜补帧，再用 AnimeVideo V3 超分至目标 4K。已达目标的镜头跳过超分。在同一项目新增精修时间线，避免重复套色。恢复运镜、转场和字幕，按已确认的方案回填音轨，复核卡点。
- 粗剪代理只用于预览。精修按素材编号和源入出点重新读取原始镜头，保留原文件和原声。逐镜核对原片、无损选段和调色输出的实际尺寸、帧序与选段范围，记录源尺寸和补帧输入尺寸。原片缺失、来源不明或尺寸不符时停下查明原因，禁止用代理、回放录屏或粗剪导出片代替，也禁止先降分辨率再放大。原片本身低清时保留它的实际尺寸。
- 原素材只读，工作文件另存。只处理入选区间，补帧用的前后保护帧限定在同一镜头内，交付时去掉。保留原声轨和输出帧到源时间的映射。只修清晰度时，优先复用合格的补帧结果与选帧表。
- 标称 60 fps 也要抵消运镜后检查人物动作。保留有意停顿，冗余画面去重后按原时间映射补间。严禁跨硬切补帧。流畅高帧率素材免补。按变速曲线选帧，避免强制源帧递增造成动作抢拍。
- 清晰的 4K 免超分。推近后发糊时先查裁后有效像素，再核对预检的目标尺寸。当前 UHD 预设把 4K 输出为 4K 时只算等尺寸增强。要求 2 倍超分时，用已授权且支持目标尺寸的 Topaz 流程，按实际宽高验收，两边都应翻倍。记录中间分辨率和成片分辨率。比较顺序时看同镜头两步总耗时。
- 按相同时间戳对照眼睛、发丝、手指和遮挡边缘。检查重复、双影、锐化白边、动作峰值与切点。局部返修时核对源文件哈希、音频、时间轴和改动帧范围。使用剪映漫剪 Skill 时，详细判断见其 references/edit.md 的「补帧与超分」。
- 同一部漫剪只用一个剪映项目。首版用项目自带时间线，粗剪返修、精修和后续版本在原项目内各新增一条命名时间线，保留旧版。重试先查版本和时间线 ID，避免重复创建。无法选定目标时间线时暂停写入，不新建项目或覆盖原版。默认用本地脚本核对时间线和文件引用完整性。除非用户另有要求，不补导入或检查左侧素材箱，不为此操作剪映界面。
- 查找剪映工程用 `vcut list --query 名称`，只在 totalMatched 为 1 或已确认 ID 时选中。保留 kind，工程 ID、工作区 ID 和任务 ID 分开使用。
- 仅用国际版时读 `vcut help capcut`。上传、云端修改和费用获准后再加 --execute，勿重复提交。
- 首次向剪映传创作任务前，运行 `vcut notice` 并将告知原样展示给用户。只在用户授权任务、素材发送和相应费用后提交。遵守项目的模型、参考素材和计费限制，不能核对时先给计划。
- 已授权的剪映 AI 多轨任务用 `vcut ai edit 工程ID --text 原话 --submit`，新作用 create，素材逐个 --file。Hub 用 `vcut hub`，画布需同一对话实际可见后按官方回执续接。使用稳定的 --request-id。导出单独用 `vcut export 工程ID --confirm`，只在明确要求时执行。
- 让原进程等待。中断时用 `vcut task wait 任务ID --kind editor或hub`。不得重新发起结果未知的任务。需要付款、登录、切换、问答、生成或权限决定时停下交给用户，未确认不代答。核对 answer 是否仍在提问。
- 出错保留 code、nativeCode 和 ID。按回执 mcp 字段用 Codex 的 jianying 官方工具直接核对，仅读取必要状态。需原生卡片或明确指定直连时直接用官方 MCP。无卡片支持时说明限制。仅对未发送且已获授权的操作使用原参数。不要在错误后转 cutcli 重做。
- 仅旧脚本或明确要求的底层时间轴参数用 `vcut legacy` 或原 cutcli。不要把预览当导出。交付只报告结果、文件、阻塞和需要决定的事项。

LibTV 仅按用户明确选择使用。运行 `vcut help libtv` 查短命令。先核对模型、分辨率、实际入边和有效报价。默认不用视频参考，Seedance 2.5 显式 480p 并回读。任一镜头超过 20 积分/秒，先报镜头、单价和总额。高分辨率和视频输入分别等明确授权，禁止自己批准。不能逐项确认则只交计划。用 generate 返回的 check 对原配置提交，等原进程结束，不另加轮询、超时或重跑。生成结果按需 download 到本地后用 --file 交给剪映。
