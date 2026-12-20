# VCut Studio

**You remember the shot by the sea. Your camera remembers IMG_0042.**

[简体中文](README.md) · [English](README.en.md) · [日本語](README.ja.md) · [한국어](README.ko.md)

**[Download VCut v0.7.0](https://github.com/siyuan-liu31/vcut-studio/releases/tag/v0.7.0)** · macOS / Windows / Linux

**New in v0.7.0** · Preview a speed ramp or reverse motion before interpolation. Analyze a reference shot, plan effects using your own audio and repair overlays locally. [Motion](docs/motion.md) · [Effects](docs/effects.md) · [Repair](docs/repair.md)

**Reuse the color of a reference clip.** Save a local look, compare strengths in a browser and rematch each shot when you change footage.　[Style library setup](docs/color.md#本机调色风格库) · [Optional visual matching](docs/color.md#安装可选模型)

[Install the anime models](docs/anime.md) for offline RIFE 4.26 interpolation followed by AnimeVideo V3 upscaling to 4K. Install weights separately. Existing indexes remain compatible.

Choose your OS and CPU, verify the archive against SHA256SUMS, then extract it. The binaries are unsigned. No Go installation is needed for prebuilt packages.

Search footage where it lives. Narrow the list by folder, filename or tag, match a still against your clips, then cut the seconds you want. Your originals stay in place.

**Offline search** · **One Go binary** · **JSON output** · **[MIT](LICENSE)**

[Install VCut](#build-from-source) · [Try an edit](#try-a-two-second-edit) · [Use with Codex](#with-codex) · [AnimeFlow](https://github.com/siyuan-liu31/animeflow/blob/main/README.en.md)

## Save a local color style

Install VCut and FFmpeg. Replace ref.mp4 and shot.mp4 with your reference and clean target. Basic matching needs no models.

```sh
vcut deps color
vcut color style save Night --reference ref.mp4 --run
vcut color style list
vcut color preview shot.mp4 --style Night --output review.html --run
vcut color apply shot.mp4 --style Night --output graded.mp4 --run
```

The library starts empty. Run `vcut color style default Night --run` to use Night when no source is specified. Import a saved recipe with `vcut color style save MyLook --grade look.json --run`. Add `--vision full` when saving a reference for optional semantic and composition matching.

## Before and after

**Why can a turn look choppy at 60 fps?** Watch the eyes and bangs at quarter speed. The cut on the left uses frames sampled directly from the source, including repeated drawings. On the right, we removed redundant frames, interpolated the motion, selected frames to match the original beat, and upscaled the result.

![Quarter-speed comparison of a head turn, before on the left and after on the right](docs/showcase/turn.webp)

[See the finished edit and review workflow](https://github.com/siyuan-liu31/animeflow/blob/main/README.en.md#review-workflow). Review the rough cut with filters and grading before refining the selected source shots.

<details>
<summary><b>Zoom in on the eyes and hair</b> · Keeping lines clear when cropping a 4K shot</summary>

Both images show the same frame. On the left, we cropped the interpolated footage directly. On the right, we first upscaled the 26 selected frames to 8K with Topaz Proteus v4, then applied the same framing. This 2× pass used the FFmpeg build bundled with Topaz. VCut’s current UHD preset outputs up to 4K.

![Eye detail after interpolation alone and after interpolation plus upscaling](docs/showcase/detail.webp)

</details>

*These silent previews are authorized for noncommercial display only and are excluded from the MIT License. SVFI and Topaz are separate installations.*

## Build from source

Install Git and Go 1.27.5+ first. Run these commands on macOS or Linux. On Windows, use PowerShell and build with `go build -trimpath -o vcut.exe .`, then run `.\vcut.exe version`. See [installation](README.md#安装-vcut) for PATH setup and [AnimeFlow](https://github.com/siyuan-liu31/animeflow/blob/main/README.en.md) for the editing workflow.

```sh
git clone https://github.com/siyuan-liu31/vcut-studio.git
cd vcut-studio
go build -trimpath -o vcut .
./vcut version
```

## Try a two-second edit

From the extracted folder, run the [demo](examples/demo.py) with Python 3, FFmpeg with libx264, and ffprobe. On Windows use `python examples/demo.py --bin .\vcut.exe`.

```sh
python3 examples/demo.py --bin ./vcut
```

```text
1. Find    IMG_0042.mp4
2. Match   IMG_0042.mp4
3. Cut     vcut-demo.mp4 · 2.00 s
```

The demo creates two silent test clips in a temporary library, tags a pick, finds it again from a still and cuts the third second before the first. Only the MP4 remains. If the file already exists, pass `--output another.mp4`.

## Bring your own footage

Put the binary on your PATH. Builds target macOS and Linux on ARM64 and x64, plus Windows x64. To build from source with Go 1.27.5+, run `go build -trimpath -o vcut .` from the project root. Use `vcut.exe` on Windows. Binaries are unsigned. Verify the archive against SHA256SUMS.

**1. Pick a folder.** Basic indexing needs only the binary. Replace `./Footage` with your directory. A parent folder named coast makes even numbered clips searchable.

```sh
vcut index ./Footage --name trip
vcut find coast --index trip --limit 3
```

**2. Name the moment.** Replace CLIP_ID with an id from the results. Tags live in the index. Filenames stay intact.

```sh
vcut tag CLIP_ID --index trip --add backlit pick
vcut find "coast backlit" --index trip
```

**3. Match a still.** Install FFmpeg and ffprobe, then add visual fingerprints to the same library. Substitute your own paths.

```sh
vcut index --refresh --name trip --visual
vcut similar still.jpg --index trip --limit 3
vcut media cut ./Footage/IMG_0042.mp4 3:5,0:1 pick.mp4
```

The edit joins seconds 3–5 to the opening second. Visual matching compares spatial colour patterns from three sampled frames. Use it to shortlist similar compositions and palettes. Check people and actions yourself.

## Useful switches

| Goal | Command | Requires |
| --- | --- | --- |
| Preview a scan without writing | `vcut index ./Footage --name test --dry-run` | vcut alone |
| Supply synonyms | `vcut index --refresh --name trip --profile @examples/keywords.json` | [Example vocabulary](examples/keywords.json) |
| Filter by duration | `vcut find --index trip --max-seconds 4` | Index with --probe or --visual |
| Check dependencies | `vcut deps visual` | Reports missing tools and setup hints |
| Check a motion graphics project | `vcut hf check ./demo` | HyperFrames |
| Preview anime interpolation and 4K upscaling | `vcut enhance in.mp4 out.mp4 --engine anime --style 2d` | [Setup](docs/anime.md) · `vcut deps anime` |
| Preview a silent 4K upscale and interpolation job | `vcut enhance in.mp4 out.mp4 --topaz-preset ./uhd.json` | macOS · Topaz Video AI 7 + SVFI · `vcut help enhance` |
| List Jianying projects | `vcut list` | Jianying desktop and its official MCP |

Existing Manjian installations keep their default search. Use `--index` for a separate native library. Indexes live under `~/.local/share/vcut/indexes` by default. Keep them private. They contain paths, labels and optional fingerprints.

## With Codex

Run `vcut update --only skill --apply` to install just the bundled skill. For the optional Jianying connection, run `vcut install --skill --codex`. Try this in a new session.

> Use $vcut to find three backlit clips under four seconds in the trip library. Show paths and durations only.

Local queries stay local, even on a miss. Explicit integrations such as Quark Drive, Jianying and LibTV may send data or cost credits. CLI help and some diagnostics are currently in Chinese.

[Local index](docs/local-index.md) · [Integrations in Chinese](docs/integrations.md) · [Contributing](CONTRIBUTING.md) · [Changelog](CHANGELOG.md)
