# Changelog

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
