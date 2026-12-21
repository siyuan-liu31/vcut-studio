# Local video index · 本地视频索引

[English](../README.md) · [简体中文](../README.zh-CN.md) · [日本語](../README.ja.md) · [한국어](../README.ko.md)

## Recipe

```sh
vcut index ./Footage --name trip --dry-run
vcut index ./Footage --name trip --profile @examples/keywords.json
vcut index --list
vcut find coast --index trip
vcut index --refresh --name trip --visual
vcut find coast --index trip --max-seconds 5 --resolution 1920x1080
vcut similar still.png --index trip --limit 3
```

The directory, files and user labels stay on your computer. You can use the native commands without Codex, a connector, or a Python project. Only run the demo when you want to generate test media. Legacy Manjian users can keep searching with `vcut find --source clips`. Use an explicit `--index` when you want a native library.

| Interface | Contract |
| --- | --- |
| `index DIR --name NAME` | Create a named library. Names start with a lowercase ASCII letter or digit and may also contain hyphens and underscores. Default name is `default`. |
| `index --refresh --name NAME` | Rescan the original root. Reuse unchanged paths, byte sizes and modification times. Missing files drop out of the catalog. An unexpectedly empty root aborts the refresh. |
| `--dry-run` | Show counts without saving. Combining this flag with --probe or --visual can still decode media. |
| `--probe` | Use ffprobe for duration, resolution and average frame rate. |
| `--visual` | Includes --probe. Store three 8×8 RGB samples per video using FFmpeg at 15%, 50% and 85% of its duration. |
| `--profile` | Use general, anime, film, vlog, product or @file.json. A [JSON dictionary](../examples/keywords.json) maps a keyword to an array of synonyms. Custom vocabularies persist as a snapshot. Supply the profile again to reload it. |
| `find QUERY --index NAME` | Case-insensitive substring matches on paths and manual tags. Space-separated terms must all match. Synonyms expand whole query terms. No automated recognition of people or actions. |
| `--limit`, `--offset` | Return 1–50 items, default 5. Continue at nextOffset. indexedMatches counts indexed candidates. Files that changed or disappeared since the scan are skipped when returning a page. |
| `tag ID --index NAME --add TAG` | Add one or more tags. Use --remove to remove them. Tags belong to relative paths. Renames get new IDs. A replacement at the same path inherits its tags. |
| `similar ID_OR_IMAGE --index NAME` | Rank by mean absolute colour difference on a 0–100 scale. Lower is closer. Use --distance for a maximum. A still uses its closest sample. Video IDs compare corresponding samples and exclude themselves. |
| `VCUT_INDEX_DIR` | Absolute path to a private index directory. Default is ~/.local/share/vcut/indexes. Keep separate from your source tree and media. |
| `E_INDEX` | Check name, source directory and permissions. A lock prevents simultaneous writes. After an abrupt shutdown, check for active writers before removing the corresponding .lock directory. |

## 维护本地库

- 扫描普通视频文件，跳过点号开头的文件和目录、软链接及其他特殊文件。每个命名库使用一个 JSON 文件，读取时装入内存。大量视频建议按项目分库。
- 先从默认模式开始。需要按时长筛选时刷新加 --probe，找相似画面时再加 --visual。后续刷新沿用已有级别。首次生成指纹会读取所有候选视频，时间随文件数量和解码成本增加。
- 刷新根据相对路径、文件大小和修改时间判断能否复用。若替换文件时保留大小和修改时间，可能漏检。输出中的 incomplete 和 examples 用于定位无法探测或抽帧的素材，修复后重新刷新。
- 标签绑定相对路径，改名会产生新 ID。把另一个视频放入同一路径时应复核原标签。标签和路径都保存在索引文件里，卸载前请备份。
- 四类数据源分别是 local、clips、asset 和 quark。通用库只读自己的索引，不导入或修改已有漫剪素材清单、SQLite、人工标注或画面指纹。原有 --root 仍属于 clips。命名库创建后不会把已有用户的默认检索切换到新库。
