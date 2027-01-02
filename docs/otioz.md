# 同一份剪辑清单，三种本地交付

`vcut editor` 只检查剪映连接器、CapCut 授权文件和用户首选项，不登录，也不能判断桌面端是否已安装、凭据是否过期。已有工程继续按原编辑器、工程类型、ID 和时间线操作。以下命令只生成新文件，不能修改已有工程。

| 输出后缀 | 内容 | 要求 |
| --- | --- | --- |
| `.otioz` | 剪映外部草稿，包含完整源文件 | 每段有本地 `file`，需要 ffprobe |
| `.stdraft.json` | CapCut STDraft 快照，按绝对帧边界取整到毫秒 | 画布宽高和每段真实的 `source`，无需剪映或 FFmpeg |
| `.mp4` | 本地 H.264 预览，空隙补黑，混合视频原声及独立音轨 | 单条视频轨、偶数宽高、FFmpeg 和 ffprobe |

后缀优先。无后缀时默认选择唯一已配置端，两端都有则要求指定，都没有则生成本地预览。可用 `vcut editor set jianying`、`capcut` 或 `local` 设置用户偏好，`vcut editor set auto` 恢复自动选择。缺少对应素材或依赖时停下。仅安装 Skill 用 `vcut update --only skill --apply`。

## 10 秒示例

保存为 `timeline.json`，与三条视频和一条音频放在同一目录。下例假定视频无原声。轨道各自从零开始。`in` 为源入点，`frames` 为长度，`gap` 为片前空隙，均按项目帧率计。省略入点和空隙均为零。项目帧率须为 1 到 240 的整数。

```json
{"name":"Demo","fps":30,"tracks":[
  {"kind":"Video","clips":[{"file":"a.mp4","in":15,"frames":90},{"file":"b.mp4","in":15,"frames":120},{"file":"c.mp4","in":15,"frames":90}]},
  {"kind":"Audio","clips":[{"file":"sync.wav","frames":300}]}
]}
```

```sh
vcut timeline export timeline.json Demo.otioz
vcut timeline export timeline.json Demo.otioz --run
vcut timeline export timeline.json Preview.mp4 --run
```

默认只预检，加 `--run` 才写文件，目标目录须已存在。剪映也可用 `vcut otioz pack`。清单中的相对路径以清单目录为准。OTIOZ 会装入每个文件的完整内容，包括未用片段，分享前检查。剪映首页「… → 导入外部剪映草稿」导入为独立工程，核对画幅、时长、切点及声音。画布尺寸不会写进 OTIOZ。已实测 30 fps 三段视频和独立音轨。字幕、转场、关键帧和特效不在此清单范围内。

CapCut 在根对象增加 `"width":1920,"height":1080`，每段增加 `"source":"vid://真实素材ID"`，可省略 `file`。用 `vcut timeline export timeline.json Demo.stdraft.json --run` 生成本地快照。仅检查引用格式，不检查云端可用性。上传素材和推送快照须另行授权，见 [CapCut](capcut.md)。
