# Changelog

## v0.10.0 · 2027-01-02 · Timeline export, CapCut and local voice conversion

- Export a frame-based timeline as Jianying OTIOZ, a CapCut STDraft snapshot or a local MP4. Existing projects keep their editor. Cloud operations require a separate command.
- Connect to CapCut over OAuth and convert singing voices locally with a separately installed Seed-VC runtime.

- 新增 `vcut editor` 与 `vcut timeline export`。用同一份帧清单在本地生成剪映 OTIOZ、CapCut STDraft 或 MP4 预览。

- 新增 `vcut capcut`，支持国际版官方 MCP 的 OAuth 登录、素材上传、AI 粗剪、云草稿和渲染。国内剪映命令保持不变。

- 新增 `vcut voice convert`。按参考音色在本地转换歌曲人声，支持保留伴奏、单独导出人声、选段和批处理。离线模型另行配置。

## v0.9.0 · 2027-01-01 · Batch clip search

- 新版漫剪工作室支持按人物、作品和动作批量找镜头。严格命中、补查建议和可选的图文复核队列分开返回，可用种子复现排序。
- 增加 V 字胶片图标，随各平台包和源码包提供。

- Reject incompatible clip search options and malformed hybrid responses. Keep search regression tests in the source package.

- Add optional Manjian clip-image retrieval and multi-frame review queues with index coverage diagnostics.

- Support seeded precise, balanced and exploratory clip ranking, with optional project history weighting in Manjian.

- Add read-only Manjian batch search, hybrid ranking, separate review suggestions, compact evidence, title diversity and per-project ID exclusions.

- Support clip-relative action intervals in Manjian searches with --timed or --reviewed.

- Add Manjian clip match evidence, provenance, repeated labels, order options and query diagnostics.

- Add structured Manjian clip filters and pass per-result evidence and retry diagnostics to agents.

## v0.8.1 · 2026-12-25 · Animation timing fixes

- Keep motion speed independent of clip length. Round blink counts across the clip, including zero.
- Reject repeated output paths and uneven WebP frame delays. Use UTF-8 for worker communication.
- 修复调整时长导致动作变速、低频眨眼被强制触发的问题。拒绝重复指定输出路径和帧时长异常的 WebP，保留毫秒取整产生的正常差异。

## v0.8.0 · 2026-12-25 · Portrait animation and green-screen MP4

- Add offline `vcut animate` with green-screen MP4, RGB lossless encoding and timed WebP conversion.
- 增加单图动漫微动、绿幕收边和 MP4 导出。已有恒帧率 WebP 可直接转 MP4。

## v0.7.1 · 2026-12-21 · Beat timing and English guides

- Freeze and recoil now honor the selected impact. Duplicate removal preserves the chosen pose. Match cuts accept exact scale and position limits. Review-only shots skip extraction.
- English is the default README and skill language. Both skills keep Chinese guides. Added English setup, workflow and benchmark pages.

- 修复 `fx plan` 的瞬停与短回拉偏离重音、合并重复帧后锁错姿态、动作接剪误拒临界缩放和锚点位移的问题。重音后空间不足时标记待复核，待复核镜头不再生成抽帧工作片。

## v0.7.0 · 2026-12-20 · 变速运镜、特效规划与画面修复

- `motion analyze` 分析参考片切点、速度和反向候选。`fx list` 与 `fx plan` 可按已有音轨与单镜规划特效，区分可渲染曲线和待合成场景。
- 新增 `--motion`、双向 CSV 与静音 `--draft`。按输出帧分别控制动作和取景，可复用本机 RIFE 4.26、AnimeVideo V3。
- 2D 近重复判断增加局部运动保护。修复抽取有效姿态时低帧率素材重复首帧、丢失末帧的问题，抽取工作片改为无损编码。

- 新增 `vcut repair subtitles|watermark|both`，默认预检，使用 `--run` 另存。同步更新 VCut Skill，并提供独立的去字幕和水印 Skill 与接缝检查脚本。
- 去字幕和角标支持自动选择 STTN、同镜头借帧或局部补绘，可用 --model 指定。新增 --low-memory、模型选择记录和 MPS 显存清理统计。可选权重由用户本地安装。

## v0.6.0 · 2026-12-20 · 参考视频调色与本机风格库

- 长片取样兼容 FFmpeg 新旧滤镜文件参数。依赖检查验证逐帧同步能力。固定、动态和光效渲染分别检查所需滤镜。
- 默认项损坏时仍能列出风格，主动清除会保留原配置备份。视觉模型先校验副本再安装，避免中断留下半个模型。

- 新增本机调色风格库，支持从参考片或参数 JSON 保存、列出、切换和清除默认项。preview 和 apply 支持命名风格，未指定来源时读取默认项，未设置则保留原色。

- 视觉参考调色改为先分镜再联合选帧，每镜按内容变化分配候选。新增本机参考特征缓存和分析耗时回执，缓存命中仍对新目标独立匹配。保留旧参数读取能力。

- 新增 `vcut color`。支持用整段视频、指定时间段或静帧作为参考，生成多强度离线预览、可编辑 JSON、33 级 3D LUT 和保持目标画幅的 MP4。基础模式仅使用本地 FFmpeg 和 ffprobe。
- 新增可选的离线视觉匹配。使用 `--vision semantic` 比较画面语义，`--vision full` 还会比较构图与主体人物的位置和大小。v4 参数可复用，模型单独安装。
- 默认参考调色升级为 v3。阶段一分析全部参考帧并提取代表帧，逐镜匹配、逐帧微调和镜内平滑。阶段二增加八色 HSL、冷暖分离、暖色保护、柔和高光、局部对比、双层辉光、暗角和细颗粒。旧 v2 与 v1 参数仍可使用。
- [参考调色工作流](docs/color.md)说明如何将粗剪时确定的参数复用到精修镜头。

## v0.5.2 · 2026-12-20 · 曲线变速与字幕预设

- 动漫引擎增加匀速、指定帧数、内置变速曲线和自定义逐帧取样。支持同帧率慢放、抽帧、定格及 4K 直出。变速时额外保存可复用的 CSV，按输出帧率校准 MP4 时长。
- 低帧率 2D 素材的相邻不同画面按实际间隔补帧，保留曲线中的定格。字幕预检拒绝异常样式范围、坐标和指向缓存外的资源。
- 新增 `captions presets` 和 `captions apply`，在 macOS 离线读取本机剪映个人文字预设，预检指定的底部字幕轨并另存副本。保留已有字幕子命令。

## v0.5.0 · 2026-12-20 · 本地动漫引擎

- 新增可选的 `--engine anime`。在源尺寸用 RIFE 4.26 补帧后，用 AnimeVideo V3 输出 4K。保留原有 Topaz 与 SVFI 命令。
- 2D 默认 100%，3D 和未指定风格默认 70%。支持分步执行、目标帧率、混合比例与耗时统计。仅输出静音 MP4。
- 五个平台的压缩包均提供[模型安装说明](docs/anime.md)和离线安装脚本。模型、Python 环境及 FFmpeg 需单独准备。
- 新增动漫画质评测，提供原片、2 倍和 4K 的同步预览、三段静音视频及 18 次计时记录。
- The editing Skill keeps revisions on separate timelines within one project and skips extra media bin imports and checks by default.

## v0.4.1 · 2026-12-19 · Security update

- Rebuilt all five binaries with Go 1.27.5 and updated `golang.org/x/sys` to v0.44.0. Upgrade from v0.4.0 by replacing the executable. Index formats and CLI commands are unchanged.
- 修补旧版 Go 标准库的已知问题，涉及 [JSON 解析](https://pkg.go.dev/vuln/GO-2026-7038)、[HTTPS 代理](https://pkg.go.dev/vuln/GO-2026-7049) 等。同步升级含 [Windows 安全公告](https://pkg.go.dev/vuln/GO-2026-5024) 的间接依赖。扫描命中不等于已确认可通过 VCut 触发。
- 源码构建最低版本调整为 Go 1.27.5。预编译包无需安装 Go。

## v0.4.0 · 2026-12-19 · GitHub Release

- 发布 macOS 和 Linux 的 ARM64、x64 版本及 Windows x64 版本，附 SHA256SUMS。预编译程序包含 VCut Skill，可离线建立本地索引。
- Added prebuilt archives for five targets, SHA-256 checksums and download links in all four README editions.

## 2026-12-19 · AnimeFlow

- 漫剪工作流更名为 AnimeFlow，四种语言的 README 已更新跨项目链接。

## 2026-12-19 · 多语言示例

- 英文、日文和韩文 README 增加画质对比与非商用展示说明，并链接到各自语言的漫剪 Skill。

## 2026-12-19 · 首次公开源码

- 增加从 Git 构建和安装 VCut 的步骤。内置 Skill 加入粗剪调色、审核、逐镜画质处理与局部返修检查。

## 0.4.0 · 2026-12-18

- Added optional macOS adapters for Topaz Video AI 7 and SVFI OLS. Preview a silent job with `vcut enhance`, then add `--run` to process it locally.
- 新增单独超分、单独补帧及串联处理。读取可信的本机预设，隔离任务目录，验证输出并防止覆盖。同步更新依赖检查、错误码和 Codex Skill。

## 0.3.0 · 2026-12-18

- Added standalone local indexing, incremental refreshes, tag editing and still-to-video search. Existing Manjian routing is preserved.
- Added four README editions, a reproducible offline demo, Linux builds and multi-platform tests.
- 通用库可检索普通目录和相机编号文件。自定义词库与标签留在独立索引中。画面和时长功能按需启用，不安装剪映也能查看本地帮助。

## 0.2.0 · 2026-12-18

- 项目改名 VCut Studio，命令保留 vcut。增加按功能的依赖自检和安装建议。
- 接入漫剪文字及画面索引、创作资产库和夸克搜索，按来源选择，不跨库自动传递关键词。
- 增加本地视频探测、抽帧和多段剪辑，接入 HyperFrames 的检查、时间线、截图和渲染。
- 支持独立更新 HyperFrames，精简 Codex 处理工程检查的回执。

## 0.1.1 · 2026-12-18

- 主命令、Codex Skill 和安装包统一更名为 vcut，帮助覆盖剪辑和视频生成。
- 支持旧版连接器环境变量和更新组件别名。

## 0.1.0 · 2026-12-18

- 提供剪映官方 MCP 的 Go CLI、原生调用、精简输出、任务跟进、错误恢复和分层帮助。
- 增加 cutcli 兼容入口、LibTV 单节点视频检查和生成、私有更新及 Codex Skill。
- 在 macOS Apple Silicon 验证只读查询。Intel 和 Windows 包通过交叉编译，尚未实机验证。
