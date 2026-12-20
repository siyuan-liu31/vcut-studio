# 分段回放、参考运动与独立运镜

先检查 `vcut help motion`。请使用 VCut v0.7.0 或更新版本。安装 [动漫引擎的 Python 环境](anime.md)，准备本机 FFmpeg 与 ffprobe。所有命令在本机运行。默认预检，写入新文件时加 `--run`。渲染仅输出静音 MP4，含音轨的目标须加 `--mute`，参考分析只读画面。

## 先看一个镜头

```sh
vcut interpolate input.mp4 test.mp4 --engine anime --motion microwave+pull --frames 49 --fps 60 --draft --run
vcut interpolate input.mp4 pan.mp4 --engine anime --curve fast-slow-fast --motion whip --frames 60 --fps 60 --draft --run
vcut motion analyze reference.mp4 --output reference.json --run
```

- `--draft` 仅用于 interpolate 的变速或动效预览，按最近帧选取，不调用 RIFE。省略时按小数源位置补帧。精修时复用同一干净源镜和参数，换 `enhance` 并省略 `--draft`，先做时间重映射和 RIFE，再按需用 AnimeVideo V3 超分，最后在有效画面内运镜、补边。动效路径保留整数源帧，避免改变锁定的转向与停留。模型与混合规则见[动漫引擎](anime.md)。
- 时间预设有 `microwave` 短回拉、`pingpong` 整段往返、`freeze` 中段定格和 `reverse` 全段逆放。至少 5 个输出帧。用加号叠加一个运镜预设，时间在前。时间预设和自带 time 的 JSON 不与 --speed 或 --curve 同用。
- 运镜预设有 `push` 快推慢停、`pull` 加速拉远后刹停、`push-pull` 先推后拉、`whip` 横向甩镜、`punch` 冲击推近与回弹、`spin` 旋转转场。可单用，或配 --speed、--curve。spin 处理一条已经接好的两镜视频，若仅检测到一个切点且没有倒放，就把旋转落在切点。其他情况使用 impact，预设默认在中间。不会自动拼接文件。
- `--curve points.csv --bidirectional` 允许源位置下降。成片帧仍从 0 严格递增，列与单位见[变速选帧](anime.md)。未加该开关沿用正向校验。输出旁的 .curve.csv 只记录源时间。重做运镜应保存动效 JSON 或原预设及参数。
- 默认按镜头独立执行。检测到跨硬切的倒放会中止，临界处不向下一镜插帧。倒放会使用同目录临时文件，积压帧按原始 BGR 存储，上限 8 GiB。建议先截取短动作。

## 自定义独立曲线

把下列内容作为 motion.json，用 `--motion motion.json`。示例需要至少 59 个源帧，49 帧输出。time 对应的源帧次序为 0 → 38 → 24 → 58。镜头延迟三帧，动作回拉时镜头仍然前进。

```json
{
  "frames": 49,
  "time": [[0,0,0.23,0,0.62,1],[18,38,0.42,0,0.58,1],[30,24,0.33,0,0.74,1],[48,58]],
  "x": [[0,0],[24,0.02],[45,0]],
  "y": [[0,0],[36,-0.01]],
  "zoom": [[0,1,0.2,0.7,0.4,1],[24,1.25,0.55,0,0.22,1],[45,1.08]],
  "rotation": [[0,0],[18,2],[45,0]],
  "track": "auto", "lag": 3, "impact": 18,
  "shake": 0.012, "overshoot": 0.03, "shutter": 180
}
```

| 字段 | 含义 |
|---|---|
| frames | 输出帧数，1 至 250000。省略时按外部时钟推算。与 --frames 同时使用须一致 |
| time | [成片帧, 源帧]，可用小数源帧。从成片帧 0 覆盖至末帧。按真实源 PTS 换算 |
| x、y | 裁切中心相对偏移，以画幅为单位，向右、向下为正，各在 −1 到 1 间。无放大余量时位移受限 |
| zoom、rotation | 缩放 1 至 8，旋转 −360° 至 360°。按视口边缘限制偏移并补足旋转所需缩放 |
| track | none、auto、face、eye 或 subject。eye 跟踪双眼中点，subject 估计偏离背景运动的局部特征中心 |
| lag、impact | 以成片帧为单位的非负整数，均小于总帧数。lag 延迟相机与回弹，时间曲线和冲击点保持原位。相机末点需预留 lag |
| overshoot、shake | 0 至 0.3 的衰减回弹幅度和 0 至 0.1 的冲击位移强度 |
| shutter、spin | 0 至 360° 的变换快门采样和 −90° 至 90° 的转场旋转峰值。仅对当前帧做多次相机变换采样，不混合不同镜头 |
| cuts | 可补充硬切后的首个源帧号，严格递增，不含 0 |

每条轨道可独立设置。两项关键帧线性过渡，六项形式为 [帧号, 值, x1, y1, x2, y2]，手柄控制从该点到下一点的三次贝塞尔段，四个归一化坐标均在 0 到 1 内。支持不同的进入、离开斜率。相同的 time 值可做定格。运动模糊仅模拟相机变换，原片内运动仍由源图与补帧决定。

## 人脸与眼睛

从 [OpenCV Zoo YuNet](https://github.com/opencv/opencv_zoo/tree/main/models/face_detection_yunet) 取 face_detection_yunet_2023mar.onnx，按上游许可使用。以 yunet.onnx 存到用户目录 `~/.local/share/vcut/motion/`，或用 `VCUT_MOTION_HOME` 指定目录。SHA-256 为 `8f2383e4dd3cfbb4553ea8718107fc0423210dc964f9f4280604804ed2552fa4`。不随包分发，不自动联网下载。使用支持 FaceDetectorYN 的 OpenCV。

auto 优先跟踪眼睛，模型缺失或检测不稳定时可使用局部运动中心，最后回到居中。face、eye 显式要求模型。检测间隔内用前后向光流延续，跨切重置。遮挡、面具、侧脸、多人切换和高度风格化角色可能误识或漂移。查看 metrics 中的 faceFrames、flowFrames、subjectFrames、centerFrames 和 anchorRange。以上计数按源帧统计，blurFrames 按输出帧统计。

## 分析与迁移

`motion analyze` 最多 18000 帧。画面横置可选 `--rotate ccw` 或 `cw`。建议用恒帧率参考。输出 version 1，shots 的 start、end 为全片左闭右开帧区间。rawCuts 记录原始候选，cuts 合并连续极短段。密集闪切组标 unstable，避免自动套用。镜头内 peak、segments、reversals 的帧号从 0 起。speed 表示相对运动强弱，progress 是估计的时间进度。camera 逐帧记录归一化水平、垂直位移、比例增量和旋转角。反向检索在同镜前后各最多 72 帧内查连续倒序匹配，confidence 为匹配相似度。局部动作、镜头摇动和真实变速可能混在一起，无法从成片唯一还原作者关键帧。

AnimeFlow 的漫剪模块可用 scripts/motion.py 读取该报告，按目标画面的运动重新分配源帧。保留时间线和相机计划，逐镜预览后再精修。

见[根据已有音轨和镜头选择特效](effects.md)。正倒放交界减速并轻推选 mirror-in，反向推拉选 mirror。旧 microwave 只做局部短退。
