# 音轨与画面驱动的特效池

使用 VCut v0.7.0 或更新版本，运行 `vcut help fx` 核对入口。旧剪映命令 `effects` 保留原义。无需上传文件。用已有音轨，输出仅含分析、曲线和可选静音工作片段。

## 选效果

`vcut fx list` 离线列出 [特效池](../effects.json)。每项有 ID、动作场景、起音条件、实现方法、避用条件和验收要点。标记 motion 的可生成单镜 JSON，composite 的需要双镜合成。规划需要本机 FFmpeg、ffprobe 和[动漫引擎](anime.md)的 Python 环境，分析本身不用下载模型。

```sh
vcut fx plan music.mp4 --output cues --fps 60 --run
vcut fx plan music.mp4 --shots shots.json --output pass01 --fps 60 --run
```

默认预检仅核对命令、路径和输出冲突。--run 写入新的本地目录，父目录需存在。支持 0.1 到 600 秒的本地音轨或视频，按第一条音轨解码后的起点计时，开始前核对与画面零点的偏移。12–120 整数 fps。plan.json 的 cues 为低中高频谱变化得到的起音候选，brief 每两秒给一个检索提示和候选效果。人声、拟音、强混响都可能误触发。窗口独立于分镜，可跨窗留镜。没有画面时不推断人物、动作或剧情。

## 指定已选的干净单镜

```json
[
  {"start":0,"end":88,"source":"lift.mp4","scene":"lift","sourcePivot":18,"pivot":44,"effect":"lift"},
  {"start":88,"end":116,"source":"turn.mp4","scene":"turn","effect":"mirror-in","amount":0.16,"reversible":true,"compact":true},
  {"start":116,"end":144,"source":"spin.mp4","scene":"spin","direction":"left"}
]
```

- 单镜路径相对镜头表，按输出帧号左闭右开排列，可有间隔，不能重叠。每镜 5–3600 输出帧、2–1800 源帧，共至多 300 镜。源素材需事先裁好，规划会使用全部源时长。先确认语义、姿态、镜头和取景。场景枚举见 list 的 scenes。
- 默认 auto 参考当前段起音、动作、近重复、切镜、上一效果选择。对白、无动作、弱声段优先保留。建议按实际动作修改选择。hold 仍按要求时长适配，含对白时保持原时长并额外校口型。短边不足 500 或缩略图细节弱会标 soft，降低自动推拉与旋转幅度。阈值用于预警，不能判断所有压缩损伤。
- pivot 是镜内输出帧号，从 0 开始。impact 在报告中使用全片帧号，在动效 JSON 中使用镜内帧号。
- freeze 在 impact 开始停留，recoil 在 impact 转向短退，随后恢复前进。两者按整帧落点，靠近片尾时缩短停留或回拉。重音后不足两帧的镜头标记为 review，可延长镜头或调整 pivot。
- lift、orbit、punch、whip 可用 sourcePivot 标出原片段内部的姿态帧，与输出 impact 对齐。启用 compact 时，同一组重复帧指向同一张保留画面。例如 keys 为 [0, 3, 6, 9] 时，原片第 5 帧对应压缩后的第 1 帧。若姿态落在压缩后的首尾画面，镜头标记为 review，可关闭 compact 或改选内部姿态。
- 回卷需显式确认 reversible，两个 mirror 支持小数折返，可设 reverseFirst 先倒后正，amount 控制缩放增量 0.02–0.55。mirror-in 中间推近，默认 0.18。mirror 中间拉远，两端近，默认 0.46。direction 为 left 或 right。
- compact 只在确认重复帧是机械重复的动作镜启用。计算相对上个保留画面的差异，按 keys 选出不同姿态，生成恒定 24 fps 的静音无损 H.264 工作片段。保留解码像素格式，编码器不支持时取消 compact 重新规划。该模式生成的文件可能较大，保留原片。会改变原来的停顿时长，故对白、设计停格、细碎发丝微动、HDR 素材不宜启用。不跨镜头补帧。先复核近重复和切点，尤其快速旋转与白闪。姿态不足时降低动作复杂度或换镜。

## 跨人物动作接剪

设 scene 为 relay。在每镜自己的源画面上标首尾锚点 anchors，在成片上指定 targets，两者都是两组 [中心横坐标,中心纵坐标,特征宽度]，按各自宽高归一化。可取双眼中点和瞳距，或掌心和拳宽。例子让视线跨切点继续抬高。

```json
[
  {"start":0,"end":15,"source":"a.mp4","scene":"relay","anchors":[[0.48,0.53,0.21],[0.5,0.5,0.22]],"targets":[[0.5,0.62,0.33],[0.5,0.55,0.34]]},
  {"start":15,"end":30,"source":"b.mp4","scene":"relay","anchors":[[0.51,0.48,0.23],[0.5,0.42,0.24]],"targets":[[0.5,0.55,0.34],[0.5,0.46,0.35]]}
]
```

只拟合平移和等比缩放，锚点间线性过渡。若放大会越界、需缩小露边、倍率超过 2.8（soft 为 1.65）或相邻目标位置或宽度跳变超过 0.045，标记 review。需要人或 Agent 选出真正接得上的动作，检查中途眼位漂移。分片渲染后硬切，不在两张脸之间做插值。

## 预览与回填

只渲染 status 为 planned 的镜头。输入优先用计划目录中的 compactSource，缺省用 source。motion 路径相对计划目录。检查 requested、effect、reason、analysis.cuts、analysis.keys 和 check。被降级的镜头先看原因。review 没有可直接执行的曲线。

```sh
vcut interpolate lift.mp4 lift-preview.mp4 --engine anime --style 2d --fps 60 --motion pass01/shot-001.json --mute --draft --run
```

试剪静音，原音轨另行锁定。最终按相同选段与映射从原尺寸干净单镜处理。若启用了 compact，须在相同原始帧序的精修输入上按已确认的 keys 取帧，避免对原片直接套用压缩后的索引，从预览切到[精修](motion.md)，按需 RIFE 后再 AnimeVideo V3。仅对用户已允许的镜头执行。查看输出帧数和实际相机裁切，前景或瞳孔合成在干净单镜精修之后完成。保留原片、原始帧索引和用户认可的版本。

## 增加新效果

更新 effects.json 的适用与禁用条件，在 effects_worker.py 的 choose 和 design 实现选择与曲线。涉及新渲染能力时同时修改 motion.go 和 motion_worker.py。增加正例、反例和实片回查。只写了操作方法的双镜效果留在 composite，禁止报告为已自动合成。
