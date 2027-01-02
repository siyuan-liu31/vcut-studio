package main

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"sort"
	"strings"
)

const overview = `VCut Studio · 视频剪辑与生成
  index 目录 | find [关键词] | tag 编号 | similar 编号或图片 | quark search 关键词
  plugins | deps | media probe / frame / cut | hf lint / check / timeline / render
  color analyze / match / preview / apply / lut / style  参考调色与风格库
  repair subtitles / watermark / both  自动去字幕、角标或同时处理，另有 ocr / fill / colors
  voice convert 歌曲 --reference 音色  本地换音色、分离人声并保留伴奏
  animate 图片 输出.mp4  单图动漫微动与绿幕导出
  fx list / plan  特效池、音轨起音与逐镜动效设计
  motion analyze   参考运动、切镜与回放识别
  upscale | interpolate | enhance (动漫用 --engine anime，旧流程用 Topaz / SVFI)
  captions presets / apply  本机个人字幕预设
  editor | timeline export | otioz pack  时间线与交付
  capcut  国际版云剪辑，详见 vcut help capcut
  doctor | project list / state / open / create
  ai create / edit | hub create / edit | task status / wait / cancel
  preview | export | tools | mcp call / serve | notice
  libtv models / node / generate / download | legacy <cutcli 参数>
  install | update | version
vcut help <命令、官方工具名、errors 或 all>     vcut help mcp`

var pages = map[string]string{
	"capcut": capcutHelp,
	"editor": editorHelp, "timeline": timelineHelp,
	"otioz": otiozHelp,
	"captions": `vcut captions presets
vcut captions apply --preset 名称 --track 1 --input copy.json --output styled.json [--run]
macOS 剪映个人文字预设。仅处理离线副本的底部单样式字幕。--track 是 tracks 数组下标，从 0 开始，可重复指定多轨。
默认预检。--run 只另存新文件，目录必须已存在。不会操作剪映窗口、修改原稿或传送素材。
旧命令仍可用 vcut help captions add 等查询。`,
	"index": `vcut index 目录 [--name 库名] [--profile 词库] [--probe] [--visual] [--dry-run]
vcut index --refresh [--name 库名] [--profile 词库] [--probe] [--visual] [--dry-run]
vcut index --list
默认库名 default。按目录和文件名离线建库，略过隐藏项和软链接。--dry-run 仅预览。
--probe 用 ffprobe 读时长、分辨率和帧率。--visual 另用 FFmpeg 建画面指纹。
词库可选 general、anime、film、vlog、product 或 @本地JSON文件。只扩展关键词。
刷新复用同路径、大小和修改时间的记录，保留已有探测级别和标签。
例  vcut index ./素材 --name travel --profile vlog --visual
    vcut find 海岸 --index travel --max-seconds 4
只写用户索引目录，可用 VCUT_INDEX_DIR 指定独立绝对路径。`,
	"tag": `vcut tag 编号 [--index 库名] --add 标签 [更多标签]
vcut tag 编号 [--index 库名] --remove 标签 [更多标签]
只修改通用库标签，按相对路径关联。例  vcut tag ID --index travel --add 海边 逆光`,
	"similar": `vcut similar 编号或图片 [--index 库名] [--distance 0..100] [--limit 1..50]
需要 --visual 索引。视频取三个采样点比较空间颜色，图片取最接近的采样帧。
图片支持 PNG、JPEG、WebP、BMP。距离越小越接近，不能据此确认人物或动作。
例  vcut similar shot.png --index travel --limit 3
查旧漫剪指纹用 vcut find --source clips --similar 编号。`,
	"find": `vcut find [关键词] [--index 库名] [--source local|clips|asset|quark] [--limit 1..50]
默认本地查询 5 条。已配置漫剪的机器沿用 clips。指定 --index 明确使用通用库。
local  --id 编号 --offset 数量 --min-seconds 秒 --max-seconds 秒 --resolution 宽x高
       空格分隔关键词同时匹配相对路径或标签。--similar 见 vcut help similar。
       --show、--person、--action、--tags、--label 在通用库作为关键词。
clips  --root 素材目录 --show 作品 --person 人物 --action 动作 --id 编号
       --episode 集数 --label 标签（可重复，取交集） --group 分组 --tags 画面 --status 状态
       --timed 含候选动作区间，--reviewed 仅抽帧复核区间（片内毫秒）
       --must 全部匹配 --any 至少一个 --prefer 优先 --exclude 排除（空格分词或重复，普通素材检索）
       --hybrid [--suggest] [--compact] 文字检索传 --must 或 --any，原句仅作上下文，补查分列 suggestions
       --vision recall|rerank|both 仅已索引片段，单列 visual_queue 供看画面复核
       --visual-text 画面描述 --visual-detail 局部要求（可重复三次） 也支持批量 visual_text、visual_detail
       --rank-mode precise|balanced|explore 批量默认均衡、单条无种子默认精准。均衡或探索用 --seed 固定种子 --no-history 忽略历史降权
       --used-ids 已用.json 跳过编号数组（只读） --diverse 相近相关度下优先不同作品
       --batch 分镜.json [--unique] [--suggest] [--compact] 批量融合查找，JSON 对象数组，返回 batch[].items
       --semantic auto|on|off|literal  查询语义模式，结构化条件自动返回 diagnostics.agent
       --order relevance|inventory --diagnostics  查看命中依据、缓存和耗时（新版漫剪工作室）
       --min-seconds 秒 --max-seconds 秒 --offset 条数
       --similar 编号 [--distance 0..100] [--show 作品] 查已有画面指纹
asset  --library 资产库 --show 作品 --person 人物 --action 动作 --kind 分类
       --season 季 --episode 集 --cursor 游标 或 --resolve ID [--revision 版本]
quark  --parent 目录FID --type mix|video|album|doc|audio|dir|package|other|app
例  vcut find 回头 --max-seconds 4 --limit 3
    vcut find --source asset --kind clip --action 回头
    vcut find --source quark 片头 --type video
已有短片从自身零秒剪，sourceRange 为原片微秒区间。`,
	"quark": `vcut quark search 关键词 [--type video] [--parent 目录FID] [--limit 5]
仅调用官方 quarkclouddrive 搜索，使用已有登录态。只限制展示条数，完整清单以 artifact 为准。
例  vcut quark search 片头 --type video
不下载、转存或分享。需要账号授权时交给官方 Skill。非空 notice.text 须原样展示。`,
	"plugins": `vcut plugins  列出工具版本、缺失依赖和仅限 Codex 调用的能力。`,
	"deps": `vcut deps [otioz|capcut|capcut-upload|voice|animate|repair|ocr|lama|raft|sttn|sttn-auto|sttn-det|local|visual|color|vision|anime|topaz|svfi|enhance|editor|media|probe|hf|clips|asset|quark|cutcli|libtv|install|hf-install|codex]...
按功能检查依赖，缺项返回 E_DEP 与安装建议。不会自动安装。
例  vcut deps media hf`,
	"repair": `vcut repair subtitles|watermark|both 输入 输出.mp4 [--run]
自动检测并按镜头修复底部对白、角标或两者。默认预检，--run 另存整片，保留原音轨和时序。
--low-memory   缩小推理批次及参考帧缓存，回执 memory 给出释放和采样记录。
--model auto|base|lama|sttn-auto|sttn-det   默认按镜头选用。base 禁用 STTN，lama 逐帧补绘。
指定 STTN 时省略 --flow、--method。sttn-auto 仅对白，sttn-det 使用遮罩。手动指定不换模型。
--method auto|temporal|spatial|lama  自动、仅借帧、局部插值或补绘
--flow auto|classic|raft|off  自动、经典光流、要求 RAFT 辅助或关闭跨帧参考。显式非 auto 时跳过 STTN。
--cuts 90,155  追加硬切后的首帧号，从 0 起算。reviewRanges 标出首尾、快速运动和估计补绘区间。
--sample-fps 4   OCR 每秒 1–30 次。--roi x,y,w,h 改为指定区找字，--mask box 修复整个指定区。
--protect x,y,w,h 排除区。--start 秒 --end 秒 仅修复该时间段，保留区间外画面。
--tracks auto|keep|drop  仅全片去字幕默认移除独立字幕轨。drop 作用于整条字幕流。
vcut repair ocr 视频 [--start 秒 --end 秒] [--fps 3] [--roi x,y,w,h]
macOS Vision 检查画面文字。默认全画面，0 为逐帧，框坐标相对取样区归一化，编码方向。
vcut repair colors 原片 成片   对比视频流色彩标签，查看 different 和 unspecified。
vcut repair fill 原帧.png 剩余遮罩.png 输出.png [--run]
支持同名 PNG 目录。灰度值 >=128 的区域用本地 LaMa 补绘，先借帧再提供剩余遮罩。
默认预检，不覆盖。预检看 modelStatus，成片看 modelCounts 和 modelRanges。检查 vcut deps repair ocr lama，选装 vcut deps sttn raft。见 docs/repair.md。`,
	"voice": `vcut voice convert 输入音频 [更多音频...] --reference 音色.wav [--output 输出.wav] [--run]
本地 Seed-VC 歌曲换音色。默认 Kim Vocal 2 分轨，换声后对齐并回混原立体声伴奏。
默认仅预检，不下载、不上传、不覆盖。--run 才执行。先用 vcut deps voice 检查本机环境。
--start 秒 --duration 秒  选择至少 1 秒的唱段，省略时从开头到结尾。--steps 1..100，默认 36。
--dry-input   输入已是干声，跳过分轨，输出单声道。--vocals-only  分轨后只输出换声干声。
--vocal-output 人声.wav   混音之外另存对齐的换声干声，供口型驱动。只支持单曲混音。
--output-dir 已有目录  批量或单曲输出，默认原目录，每首另存 <原名>.converted.wav。
单曲可改用 --output。参考音色使用前 25 秒，建议 5–15 秒清晰独唱或对白。只用获准的本地素材。
见 docs/voice.md。`,
	"animate": `vcut animate 人物.png 绿幕.mp4 [--background green|original|city] [--run]
vcut animate 已有动图.webp 视频.mp4 --from-webp [--lossless] [--run]
静态 PNG、JPEG、WebP ≤20 MiB。默认纯绿 #00FF00。original 保留原景，city 使用暮色城市。
--effect none|fireflies|rain 仅原景和城市。--choke -2..3 收边像素，--soft 0..100 柔化，仅绿幕。
--blink 0..30 每分钟眨眼次数，按整段四舍五入，可为零次。--gaze --sway --breath --hair --talk 各 0..100。
--seconds 5 整秒 1..30，--fps 20 帧率 2..60。--from-webp 只转恒帧率动图，不调整动作和时长。
只输出 MP4。默认原尺寸 H.264 剪映兼容（奇数边补 1 像素）。--lossless 原尺寸 RGB 无损，需播放器支持。
vcut deps animate 检查本机环境。默认预检，--run 写入新文件。见 docs/animate.md。`,
	"fx": `vcut fx list
vcut fx plan 音轨或视频 --output 新目录 [--fps 60] [--shots 镜头表.json] [--run]
不用镜头表时只给出音轨起音、选镜意图和候选效果。默认预检，--run 才写入。
镜头表为数组，start/end 是全片帧区间，source 是单镜路径，scene 参见 list。
reversible 显式允许倒放，compact 可选合并邻近重复画面。见 docs/effects.md。`,
	"motion": `vcut motion analyze 参考.mp4 --output 运动.json [--rotate none|ccw|cw] [--run]
只分析画面，输出切点、各镜头相对速度和反向重放候选。最多 18000 帧。
vcut interpolate 输入.mp4 预览.mp4 --engine anime --motion microwave --frames 49 --fps 60 --draft --run
--motion 可用 microwave / pingpong / reverse / freeze / punch / spin / push / pull / whip / push-pull 或 JSON。
回放与运镜可组合为 --motion microwave+pull，运镜也可搭配 --curve fast-slow。
自定义 time、x、y、zoom、rotation 支持独立贝塞尔手柄。track 可选 auto / face / eye / subject / none。
CSV 映射含倒放时加 --bidirectional。每镜单独回放，spin 可用于已拼接的两镜。
默认预检，含音轨加 --mute。正式渲染省略 --draft，可换 enhance。详见 docs/motion.md。`,
	"enhance": `vcut enhance 输入.mp4 输出.mp4 --engine anime [--style 2d|3d|unknown] [--strength 0..100] [--fps 60]
vcut interpolate 输入.mp4 输出.mp4 --engine anime [--style 2d|3d|unknown] [--fps 60000/1001]
vcut upscale 输入.mp4 输出.mp4 --engine anime [--style 2d|3d|unknown] [--strength 0..100]
默认预检。--run 执行，--keep-work 保留工作目录。只输出静音 MP4，含音轨输入须加 --mute。
仅支持方形像素、无旋转的逐行 SDR 短片。输出不能已存在。
vcut deps anime 检查离线模型和依赖。设置 VCUT_ANIME_HOME，见 docs/anime.md。
动漫组合先 RIFE 4.26 补帧，再 AnimeVideo V3 超分到 4K UHD，保持画幅并补边。
2d 混合 100%，3d 和未指定风格 70%。默认 60 或 60000/1001 fps，高帧率保留。
单独 interpolate 不改尺寸，单独 upscale 保持恒定源帧率。缺失模型不会自动切换引擎。

变速选帧仅用于上述 anime 的 interpolate 或 enhance。可以保留或降低源帧率。
  --speed 0.5   匀速慢放，2 表示两倍速。与 --curve、--frames 互斥。
  --curve fast-slow | slow-fast | fast-slow-fast | linear   可配 --frames 26 固定帧数
  --curve points.csv   表头 output_frame,source_frame 或 output_frame,source_seconds
成片帧从 0 严格递增，末点包含在内并决定长度。源位置可重复定格，倒退需显式 --bidirectional。
  --motion microwave|pingpong|reverse|freeze|punch|spin|push|pull|whip|push-pull|方案.json  见 vcut help motion
  --draft 在 interpolate 中按最近帧预览动效或曲线，不补帧。
例  vcut interpolate in.mp4 out.mp4 --engine anime --style 2d --curve fast-slow --frames 26 --fps 60
--run 另存静音 MP4 和 <输出.mp4>.curve.csv。两者均不覆盖。不会写入剪映曲线。

旧流程（省略 --engine 或使用 --engine legacy）
vcut enhance 输入.mp4 输出.mp4 --topaz-preset 名称或JSON [--svfi-preset INI]
vcut upscale 输入.mp4 输出.mp4 --topaz-preset 名称或JSON
vcut interpolate 输入.mp4 输出.mp4 [--svfi-preset INI]
请留意 notice 中的商用限制。
macOS 本地，先 Topaz Video AI 7 Proteus v4 16:9 转 UHD H.264，再 SVFI OLS RIFE 提帧。
仅使用可信预设。默认读取 OLS/SVFI.ini，关闭 SVFI 超分后使用。保持 Steam 在线。
vcut deps topaz svfi 检查程序。路径可设 VCUT_TOPAZ_DIR (.app/Contents)、VCUT_OLS_DIR、VCUT_SVFI_ROOT。
不覆盖目标。失败查看 work 中的日志。例  vcut enhance a.mp4 b.mp4 --topaz-preset ./uhd.json --run`,
	"color": `vcut color analyze 目标.mp4 [--samples 13]
vcut color match 目标.mp4 --reference 参考.mp4 [--ref-range 2:4] [--output grade.json]
vcut color preview 目标.mp4 --reference 参考.mp4 --variants 4 --output preview.html
vcut color apply 目标.mp4 --grade grade.json --strength 75 --output graded.mp4
vcut color apply 目标.mp4 --reference 参考.mp4 --output 自动.mp4 --run
vcut color match 目标.mp4 --reference 参考.mp4 --static --output fixed.json --run
vcut color lut fixed.json --output look.cube
--reference 默认 --stage 2。阶段 1 全帧分析、代表帧匹配、镜内平滑。阶段 2 另加八色 HSL、分色和空间光效。
可选 --vision semantic 增加 CLIP 匹配，--vision full 再比较构图和人物框，需 vcut deps vision。
视觉模式按参考镜头联合选帧，--run 缓存参考特征，换目标自动复用。查看 reference.cache 和 cacheFile。
VCUT_COLOR_CACHE 设为绝对目录可指定缓存位置，设为 off 停用。缓存不代替 --grade 参数。
仅动态 --reference 可加 --vision。横置参考可加 --ref-rotate ccw 或 cw，仅用于视觉分析。v4 参数复用时自动读取模式。
目标需恒帧率。--samples 控制检查、展示和固定取样。动态参考分析全部帧。
动态 JSON v3 保留阶段和参考统计，复用时按目标重算。v2 保留旧自动算法。--static 固定映射 v1 可导出 LUT。
默认只分析或预检，保存文件加 --run。输出必须是新文件。支持本地 SDR 视频与 PNG/JPEG 参考图。
vcut color style list
vcut color style save 名称 --grade 参数.json --run
vcut color style save 名称 --reference 参考.mp4 --vision full --run
vcut color style default [名称] [--run]
vcut color style clear-default --run
vcut color style remove 名称 --run
vcut color apply 目标.mp4 --style 名称 --output 调色.mp4 --run
preview、apply 可显式用 --reference 文件、--grade 参数文件、--preset anime-clear|cool|warm 或 --style 名称。
参考片优先于同次指定的风格。不指定来源时使用本机默认风格，未设置或加 --no-style 时保留原色。
风格库在 ~/.local/share/vcut/styles/。修改需 --run，清除默认不删风格。风格与缓存独立。
--samples 1–32，参考视频可用 --ref-range 起始秒:结束秒。--strength 0–100，默认用参数文件值或 100。
preview --variants 2–6，离线 HTML 显示不同混合强度，可保存 JSON。复用只需 --grade。
apply 保持目标尺寸及帧率，复制目标音轨，--mute 可静音。不会使用参考片声音。见 docs/color.md。`,
	"media": `vcut media probe 本地视频
vcut media frame 输入.mp4 秒数 输出.png
vcut media cut 输入.mp4 0:2.5,6:8 输出.mp4
按起止秒数顺序截取合并，结束点不含，保留首条原音轨，静音源保持静音。
使用本机 FFmpeg 和 ffprobe，H.264/AAC 重编码。禁止覆盖已有目标。`,
	"hf": `vcut hf <命令> [原参数]    私有 HyperFrames CLI，支持
` + hfCommands + `
例  vcut hf lint ./demo     默认最多五项，完整输出加 --json
    vcut hf check ./demo
    vcut hf render ./demo -o result.mp4
查看各工具参数用 vcut hf <命令> --help。需要 Node.js 22.19+ 和 FFmpeg，检查及渲染还需要浏览器。`,
	"update": `vcut update [--only vcut|skill|mcp|cutcli|libtv|hf] [--apply] [--from 新版vcut可执行文件]
默认只查。--apply 安装或更新私有副本，并同步内置 Skill，保留手改文件。
vcut 暂无线上发布源，--from 仅指向可信新版程序，检查时会运行其 --version。
例  vcut update --only libtv --apply    原 PATH 上的程序不改动。`,
	"libtv": `vcut libtv models [关键词]    精简视频模型列表
vcut libtv <命令> --help    查看官方画布、项目、节点、上传、下载或模型参数
vcut libtv node create 镜头 -p 画布ID -t video -s 'model=Seedance 2.5' -s resolution=480p -s duration=5 --prompt 描述
vcut libtv generate 节点 --project 画布ID [--group 分组] --model 完整模型名 --credits 每条预计积分 --refs none|video
  只检查已保存的单节点。核实接线后填写 refs，none 表示无视频参考。credits 为已有估价。
  提交需附 --check 上次输出的校验值 --submit。变更后重查，不自动重跑。
  单价超过 20、Seedance 2.5 高于 480p、用视频参考，分别在获批后附
  --approve-cost、--approve-resolution、--approve-video。其它操作只用已授权素材。
vcut libtv download -p 画布ID -n 节点 -o 目录
屏蔽直接 --run、分组生成、视频高清及样片转正片。节点创建等原生命令直接生效。`,
	"project": `vcut project list [--query 名称] [--kind editor|hub] [--limit 1..50] [--cursor 游标]
默认最近 5 个。hasMore 为真时，保持条件、用 nextCursor 翻页。
vcut project state [--kind editor|hub]
vcut project open 工程ID [--kind editor|hub] [--session 对话ID]
vcut project create [--name 名称] [--kind editor|hub] [--session ID] [--request-id ID] [--confirm]
默认 editor。未指定 --confirm 仅计划创建。list/state/open 可省略 project。
例  vcut project list --query 片头 --limit 2`,
	"ai": `vcut ai create [--name 名称] --text 原话 [--file 本地路径]... [--submit]
vcut ai edit 工程ID --text 原话 [--file 本地路径]... [--submit]
Hub 画布改用 vcut hub create 或 vcut hub edit。画布需在当前宿主看到后按原回执续接。
--text - 从标准输入读取。最多 2999 字符、10 个文件。默认仅本地计划。
--session 对话ID 默认 CODEX_THREAD_ID 或随机。--request-id 指定请求编号。
--submit 实际向剪映发送，会涉及素材和积分，首次先读 vcut notice。
例  vcut ai edit PROJECT --text '校对现有字幕'   （不提交）`,
	"task": `vcut task status 任务ID [--kind editor|hub]
vcut task wait 任务ID [--kind editor|hub] [--timeout 10m]
vcut task cancel 任务ID [--kind editor|hub] [--confirm]
默认 editor。status 单次查询。cancel 需明确授权，未确认时仅输出计划。
例  vcut task wait TASK --kind hub --timeout 15m`,
	"preview": `vcut preview 工程ID
vcut preview 工作区ID --kind hub [--video 成片ID]
仅请求预览卡片，终端无法展示时返回 E_CARD。未导出，不能证明播放。例  vcut preview PROJECT`,
	"export": `vcut export 工程ID [--request-id ID] [--confirm]
vcut export 工作区ID --kind hub [--video 成片ID] [--job 原导出ID] [--confirm]
--dir 目录 --title 文件名 --resolution original|480P|720P|1080P|2K|4K|8K
--format MP4|MOV --fps 23.976|23.98|24|25|29.97|30|50|59.94|60|120
省略按剪映设置。无 --confirm 只生成计划。多格式导出参见 vcut help export_video。
例  vcut export PROJECT --resolution 1080P --fps 29.97`,
	"mcp": `vcut mcp serve   以标准输入输出运行原版剪映 MCP。vcut mcp 同义。
vcut tools       列出安装包的所有工具。vcut help 工具名 查看官方说明和参数。
vcut mcp call 工具名 [--args JSON|@文件|-] [--execute] [--fields a,b.c] [--raw]
按官方参数单次直调，无自动轮询。非只读工具需 --execute，否则只打印计划。
仅 App 可用的接口由支持 MCP Apps 的客户端调用。--raw 含敏感回执，按需使用。
例  vcut mcp call list_projects --args '{"pageSize":1}'`,
	"legacy": `vcut legacy 原参数 或 vcut cutcli 原参数 原样转交 PATH 中的 cutcli。
draft 草稿/打包，cloud 云渲染，timer 定时，captions 字幕，text-style 高亮，keyframes 关键帧，masks 蒙版，query 素材检索。
以下命令可直接写 vcut <命令>，参数、输出及退出码透传
` + legacy + `
例  vcut draft --help    vcut legacy --version    vcut videos add --help`,
	"install": `vcut install [--skill] [--codex]
安装锁定版官方连接器到 ~/.local/share/vcut/connector，需要 Node.js 18.17+ 和 npm。
--skill 将精简技能装入 Codex。--codex 额外注册官方 jianying MCP，保留已有条目。
安装后新开 Codex 会话。例  vcut install --skill --codex`,
	"errors": `退出码 / code
0 成功、单次快照或 dry_run。非终态不表示任务完成。
1 E_NATIVE / E_STOP 官方失败或已停止，查看 nativeCode。
2 E_USAGE 参数错误。3 E_INPUT / E_CARD / E_CLIENT 等待人工处理。
4 E_WAIT 停止本地等待，原任务可能继续。5 E_CONNECT / E_RPC / E_DISCOVERY 连接异常。
6 E_ID / E_POLL / E_REPLY / E_FILE 回执、轮询或产物校验失败。
14 E_TOPAZ 超分预设或运行失败。15 E_SVFI 补帧预设或运行失败。
13 E_INDEX 通用索引或标签错误。12 E_SEARCH 素材检索失败。9 E_DEP 缺少依赖。10 E_HF 工程检查失败。11 E_MEDIA 媒体处理失败。2 E_EXISTS 已有输出。
7 E_INSTALL / E_UPDATE 安装或更新失败。8 E_LIBTV 官方节点异常。3 E_PREFLIGHT 待核对。127 E_EXEC 找不到外部程序。旧命令保留 cutcli 的退出码。
有 mcp 时按 server、tool、arguments 切到原生接口核对。未知结果禁止重复提交。`,
}

const generic = `用 --fields a,b.c 仅补充需要的字段，--raw 返回完整结构化回执。创作、导出、任务支持 --once 单查或 --timeout 10m 限制等待，默认按官方心跳跟进。错误见 vcut help errors。`

func help(args []string) int {
	if len(args) == 0 {
		fmt.Println(overview)
		return 0
	}
	k := args[0]
	if k == "libtv" && len(args) > 1 && contains("models generate", args[1]) {
		fmt.Println(pages[k])
		return 0
	}
	if k == "libtv" && len(args) > 1 {
		return libtv(append(args[1:], "--help"))
	}
	if k == "all" {
		fmt.Println(overview)
		for _, n := range strings.Fields("index find similar tag plugins deps quark media repair color voice animate motion fx enhance hf install update project ai task preview export mcp editor timeline otioz capcut captions legacy libtv errors") {
			fmt.Println("\n" + pages[n])
		}
		fmt.Println(generic)
		if _, e := catalog(); e == nil {
			return help([]string{"tools"})
		}
		fmt.Println("可选功能：安装剪映连接器后用 vcut tools 查看其接口。")
		return 0
	}
	if k == "doctor" {
		fmt.Println("vcut doctor [--raw]  检查本地客户端、连接器、工具数与可选 cutcli 版本。")
		return 0
	}
	if k == "upscale" || k == "interpolate" {
		k = "enhance"
	}
	if k == "hub" {
		k = "ai"
	}
	if contains("list state open", k) {
		k = "project"
	}
	if k == "cutcli" {
		k = "legacy"
	}
	if k == "captions" && (len(args) == 1 || args[1] == "presets" || args[1] == "apply") {
		fmt.Println(pages[k])
		return 0
	}
	if contains(legacy, k) {
		return passthrough(exec.Command(binary("cutcli"), append(args, "--help")...))
	}
	if s := pages[k]; s != "" {
		fmt.Println(s)
		if contains("ai project export preview task", k) {
			fmt.Println(generic)
		}
		return 0
	}
	c, e := catalog()
	if e != nil {
		return problem(7, "E_INSTALL", e)
	}
	if k == "notice" {
		_, notice, ok := strings.Cut(strings.Split(c.Instructions, "统一工具")[0], "：")
		if !ok || notice == "" {
			return problem(6, "E_REPLY", fmt.Errorf("无法提取告知，请读官方说明"))
		}
		fmt.Println(notice)
		return 0
	}
	if k == "tools" {
		for _, t := range c.Tools {
			suffix := ""
			if appOnly(t) {
				suffix = " [App]"
			}
			fmt.Println(t.Name + suffix)
		}
		return 0
	}
	t, e := lookup(k)
	if e != nil {
		return problem(2, "E_USAGE", e)
	}

	if len(args) > 1 && args[1] == "--schema" {
		b, _ := json.Marshal(t.InputSchema)
		fmt.Println(string(b))
		return 0
	}
	fmt.Println(t.Name, t.Description)
	props := obj(t.InputSchema["properties"])
	keys := []string{}
	for k := range props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	required, _ := t.InputSchema["required"].([]any)
	for _, key := range keys {
		v := obj(props[key])
		suffix := ""
		for _, req := range required {
			if key == req {
				suffix = "*"
			}
		}
		fmt.Printf("  %s%s %s", key, suffix, str(v["type"]))
		for _, n := range strings.Fields("enum minimum maximum maxLength maxItems pattern") {
			if v[n] != nil {
				fmt.Printf(" %s=%v", n, v[n])
			}
		}
		fmt.Println(" " + str(v["description"]))
	}
	fmt.Println("* 必填。完整约束用 vcut help", k, "--schema")
	return 0
}
