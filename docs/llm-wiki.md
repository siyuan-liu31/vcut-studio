# VCut Studio 维护索引

校准于 2026-12-19。入口 main.go 调用 Go MCP SDK 和官方 Node STDIO。parse.go 解析业务参数，run.go 仅跟随同一任务或导出请求的心跳。操作卡片和审批返回 E_INPUT。错误恢复不自动重发写入。工具目录来自运行时 mcp-catalog.json，更新后通过 vcut tools 和 vcut help 名称 --schema 检查变化。

install.go 安装内嵌的 npm 锁文件及精简 Skill。Codex 直接注册同一连接器，绕过 Go 封装也能核对任务。update.go 维护用户私有副本。libtv.go 只调用官方可执行文件，generate 读取单节点两次，指纹绑定配置与估算。不能通过裸 --run 提交。旧 cutcli 命令走外部进程。

更改入口时同步 help.go 和 skills/vcut。构建与测试见 README。包内容由 package.py 白名单决定，不加入用户配置、媒体、登录信息和 node_modules。

0.2.0 新增 find.go。默认从明确配置的可信目录加载 manjian 现有模块。assetctl 与夸克分别走独立 CLI，只选一个后端，索引不自动更新。夸克按 JSONL 的 result 与 artifact 解析，保留 notice。媒体用 media.go 执行本地 FFmpeg，校验生成结果后再交付。plugins.go 定义各功能的依赖和 HyperFrames 接口。缺依赖用 E_DEP，不能转其它付费服务重做。外部 Skill、账号、工具二进制和库路径不进入分发包。

## 0.3.0 通用库

index.go 管理按库名隔离的用户 JSON、临时文件替换与写锁。相对路径生成 ID，人工标签按 ID 保留。local_search.go 负责来源选择、文本筛选、图片和视频指纹。find.go 继续管理旧版 clips、asset 和 quark。--index 或 --source local 显式进入通用库。存在漫剪配置或旧模块链接时沿用旧来源，包括挂载离线情况。旧源失败时不自动转入新库或云端。

基础通用库仅用 Go 标准库。ffprobe 增加元数据，FFmpeg 按三个时点生成缩略颜色指纹。运行数据不打包。index_test.go 使用临时目录。CI、四语 README、examples/demo.py 及 docs/local-index.md 与源码一同维护。Linux 包面向基础离线能力，剪映官方连接器仅支持它声明的平台。

## 0.4.0 本机画质处理

enhance.go 实现 upscale、interpolate 和 enhance。默认预检，--run 才渲染。topaz.go 将支持的 Proteus 参数映射到应用内 FFmpeg。svfi.go 为 OLS 创建独立 INI，丢弃 GUI 队列，重置输出、时间段和完成动作。按阶段核对 ffprobe 参数，在目标目录的临时子目录内生成，通过硬链接发布已验证的结果，避免覆盖。失败时保留诊断目录。E_TOPAZ 和 E_SVFI 分别对应 14 和 15，依赖缺失用 9。仅在 macOS 实机验证，测试不要求安装商业引擎。详见 integrations.md。

## 公开源码和工作流

内置 Skill 与 CLI 一起构建。按 README 的安装步骤核对 `vcut version` 和 `vcut update --only skill --apply`。剪辑审核流程见 [AnimeFlow 漫剪 Skill](https://github.com/siyuan-liu31/animeflow)。CLI 组合命令的顺序没有改变，先补帧的工作流分开运行两条命令。仅 docs/showcase 中经授权的静音 README 示范用于非商用展示。禁止把用户媒体库、凭据和本地配置加入版本库。

## 0.4.1 安全修订

go.mod 指定 Go 1.27.5 或更高版本，x/sys 升至 v0.44.0。发布时在干净目录构建并用 `go version -m` 核实每个目标的工具链，执行源码及各平台二进制的 govulncheck，核对实际下载的压缩包与 SHA256SUMS。可选剪映连接器仍锁定在原版本，基础离线功能和索引格式不变。
