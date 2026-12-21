# Local video index

[Chinese guide](local-index.md)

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
