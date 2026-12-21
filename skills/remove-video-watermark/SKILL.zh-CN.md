---
name: remove-video-watermark
description: 修复视频中的固定半透明水印、不透明角标、文字台标、残影和局部色块，或按镜头清除烧录硬字幕、歌词。也适用于从带字视频中筛选原生无字幕片段并清理角标。单纯添加、翻译或转写字幕时无需使用。
---

# 视频去水印与字幕处理

从最早可用的原片开始，另存结果。默认保留构图、分辨率、时序和原有音轨。用户指定静音、裁切、剪段等要求时按其范围处理。分析用的裁图只用于定位和比较。

## 先分清要保留的画面

- **“有字幕的不要”“只收无字幕片段”**。保留本来就干净的帧，排除歌词、淡入淡出的残字和叠化拖尾。若还要去角标，在选定范围内单独修复。见[无字幕选段](references/shot-repair.zh-CN.md#无字幕选段)。
- **“去掉字幕，画面保留”**。用 FFprobe 检查字幕流，再关闭字幕显示核对视频本身。可分离的字幕按要求关闭或移除指定轨道。烧录在画面里的字按[动态硬字幕](references/shot-repair.zh-CN.md#动态硬字幕)处理，保留原有时间段。混合素材可能两者都有。
- **“水印还明显”“再优化”**。对齐原片和上一版，先定位是文字残影、矩形色差、线条断裂还是闪烁。保留旧版供比较，优先从原片重做局部。不要擅自改成裁切放大。

## VCut 整片处理

先查 `vcut help repair`。自动找字需要 macOS Vision 和 Swift。已知位置时可用 `--roi` 跳过 OCR。支持整片处理时，用 `vcut repair subtitles 原片.mp4 去对白.mp4` 查看取样范围，去角标换用 watermark，两者同时处理用 both。加 --run 另存。默认自动分镜、生成遮罩、对齐借帧、插值或 LaMa 补绘并回贴。全片去对白默认移除独立字幕轨，原轨需保留时加 --tracks keep。不会裁掉尾卡。

- 先看 ranges，防止误选招牌、账号之外的字。需要保留的区域用 --protect。漏检时可提高 --sample-fps，或用 --roi 直接定位，位置固定的实心标志可加 --mask box。坐标格式为 x,y,w,h。--start 和 --end 限制修复区间，输出仍为整片。
- Agent 默认使用 --method auto。明确有干净底图可试 temporal，平坦区试 spatial，复杂缺口试 lama。按下方方法处理特殊遮挡、校准半透明图案和复核残影。核对 editedFrames、frameRanges、operations、verification 及 colorCheck，回看前景交叉和漏检片段。
- 默认用 --model auto 按镜头和局部残字风险选择修复方式。可选模型查 `vcut deps sttn raft`。单行对白可试 --model sttn-auto，已知遮罩、描边残留或角标试 sttn-det，静止底图、叠行或短镜对照 base，独立补绘试 lama。指定 STTN 时保留 --method auto 和 --flow auto，依赖缺失或推理失败会报错。核对 modelStatus、modelCounts、modelWarnings、modelRanges 与 reviewRanges，强制模型时留意 residualRisk。
- 长片、高分辨率或显存紧张时优先串行加 --low-memory，缩小 STTN 批次和参考帧缓存。先试最难的一段，复看细线和切镜。查回执 memory.lastTensorBytes 与 sampledDriverMaxBytes，后者是采样值，不能当作峰值上限。

## 按遮挡情况选方法

1. 用 FFprobe 记录分辨率、旋转、像素格式、颜色矩阵、范围、帧率及时间戳。对照亮底、暗底、运动和切镜，确认遮挡范围及其变化。先在最难的几段试修。
2. **固定半透明图案**能透出底图时，沿用[半透明修复配方](references/restoration.zh-CN.md)，在一次导出中完成反混合、轮廓复修和边缘保护淡化。更换视频后重新标定。
3. **接近不透明的文字、实心图标**按[分镜修复](references/shot-repair.zh-CN.md#分镜修复)寻找同镜头可见的底图，必要时按结构补线。复杂纹理仍缺失时，只对剩余遮罩做[LaMa 局部补绘](references/shot-repair.zh-CN.md#lama-局部补绘)。混合透明度时，半透明边缘和实心笔画分开处理。
4. **导出复核**。对照[接缝与时序检查](references/shot-repair.zh-CN.md#接缝与时序检查)，原速复看，逐帧检查遮挡交叉和转场。去字后做[OCR 复检](references/shot-repair.zh-CN.md#ocr-复检)，并从实际成片[回读色彩元数据](references/shot-repair.zh-CN.md#色彩元数据)。核对尺寸、时长、音轨及选段边界。说明仍可见的瑕疵、估计补全的区域和实际验证范围。
