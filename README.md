<p align="center">
  <img src="docs/brand/vcut.svg" width="184" height="184" alt="VCut Studio filmstrip V with a play button">
</p>

<h1 align="center">VCut Studio</h1>

<p align="center">
  <a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a>
</p>

**Find a shot from a still. Cut it to the beat. Finish in 4K.** VCut is a local video CLI for editors and coding agents. Search across folders, preview a speed ramp, match a reference grade and render the shots you approve. The offline workflow needs no account.

**[Download v0.10.0](https://github.com/siyuan-liu31/vcut-studio/releases/tag/v0.10.0)** · [Two-second demo](#try-a-two-second-edit) · [Codex skills](#with-codex) · [AnimeFlow](https://github.com/siyuan-liu31/animeflow) · [MIT](LICENSE)

**New in v0.10.0** · Check `vcut editor` and export a [timeline](docs/otioz.md) as Jianying OTIOZ, CapCut STDraft or MP4.

Search multiple shots at once with `vcut find --source clips --batch shots.json --suggest --compact`. A compatible Manjian installation is required. Review suggestions and visual matches separately from strict matches. Run `vcut help find` for options.

![A head turn at quarter speed, original sampling on the left and refined motion on the right](docs/showcase/turn.webp)

Watch the hair cross the shoulder. The left side repeats drawings. The right side uses interpolation and a beat-aligned time map before upscaling. [See three more clips, a ghosting failure and 18 timed runs](https://github.com/siyuan-liu31/vcut-studio/tree/v0.7.1/docs/benchmarks/anime-4k).

[Convert singing voices locally](docs/voice.md) with `vcut voice convert`. Keep the backing track or export isolated vocals. Check the separate model runtime with `vcut deps voice`.

[CapCut cloud editing](docs/capcut.md) is optional. Run `vcut capcut doctor` to check the connection.

## Animate an anime portrait

Start with a single still. Export a silent green-screen MP4 at the source resolution. Use the second command for an existing animated WebP. Omit `--run` to check the plan.

```sh
vcut animate portrait.png green.mp4 --talk 23 --run
vcut animate previous.webp edit.mp4 --from-webp --run
```

Both test clips ran at 20 fps for 100 frames. The backlit portrait exported at 890 × 500 and the eye close-up at 1920 × 1080. [Setup and controls](docs/animate.md)

## Start here

| I want to… | Guide |
| --- | --- |
| Find a shot with a screenshot | [Build a local index](docs/local-index.en.md) |
| Make a turn land on a drum hit | [Motion](docs/motion.en.md) · [Effect recipes](docs/effects.en.md) |
| Match the color of another video | [Style library](docs/color.en.md#local-styles) · [Optional vision models](docs/color.en.md#optional-vision-models) |
| Interpolate and upscale | [RIFE 4.26 and AnimeVideo V3 installation](docs/anime.en.md) |
| Restore a logo or subtitle area | [Repair guide](docs/repair.en.md) · [Seam checks](skills/remove-video-watermark/references/shot-repair.md) |

**MP4 export** · Choose the default H.264 export for editing or add `--lossless` to preserve every rendered RGB pixel. [Install the animation dependencies](docs/animate.md).

## Install VCut

Choose darwin for macOS, windows for Windows or linux for Linux. Use arm64 for Apple silicon and other ARM64 systems, amd64 for Intel or AMD x64. Windows packages target x64. Compare the ZIP digest with SHA256SUMS on the release page before extracting. Binaries are unsigned. Prebuilt packages require no Go compiler.

From the extracted directory, run `./vcut version` on macOS or Linux, or `.\vcut.exe version` in PowerShell. Add that directory to PATH for the commands below. Basic search uses the binary alone. Install FFmpeg and ffprobe for media operations. Weights and external editors are separate downloads.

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

<details>
<summary><b>Zoom in on the eyes and hair</b> · Keeping lines clear when cropping a 4K shot</summary>

Both images show the same frame. On the left, we cropped the interpolated footage directly. On the right, we first upscaled the 26 selected frames to 8K with Topaz Proteus v4, then applied the same framing. This 2× pass used the FFmpeg build bundled with Topaz. VCut’s current UHD preset outputs up to 4K.

![Eye detail after interpolation alone and after interpolation plus upscaling](docs/showcase/detail.webp)

</details>

*These silent previews are authorized for noncommercial display only and are excluded from the MIT License. SVFI and Topaz are separate installations.*

## Build from source

Install Git and Go 1.27.5+ first. Run these commands on macOS or Linux. On Windows, use PowerShell and build with `go build -trimpath -o vcut.exe .`, then run `.\vcut.exe version`. See [installation](#install-vcut) for PATH setup and [AnimeFlow](https://github.com/siyuan-liu31/animeflow/blob/main/README.md) for the editing workflow.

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
| Preview anime interpolation and 4K upscaling | `vcut enhance in.mp4 out.mp4 --engine anime --style 2d` | [Setup](docs/anime.en.md) · `vcut deps anime` |
| Preview a silent 4K upscale and interpolation job | `vcut enhance in.mp4 out.mp4 --topaz-preset ./uhd.json` | macOS · Topaz Video AI 7 + SVFI · `vcut help enhance` |
| List Jianying projects | `vcut list` | Jianying desktop and its official MCP |

Existing Manjian installations keep their default search. Use `--index` for a separate native library. Indexes live under `~/.local/share/vcut/indexes` by default. Keep them private. They contain paths, labels and optional fingerprints.

## With Codex

[VCut skill](skills/vcut/SKILL.md) · [Overlay repair skill](skills/remove-video-watermark/SKILL.md) · [Chinese workflow](skills/vcut/SKILL.zh-CN.md)

Use either language in a new session. Copy the full overlay skill directory separately if needed. Keep just one active copy of each skill.

Run `vcut update --only skill --apply` to install just the bundled skill. For the optional Jianying connection, run `vcut install --skill --codex`. Try this in a new session.

> Use $vcut to find three backlit clips under four seconds in the trip library. Show paths and durations only.

Local queries stay local, even on a miss. Explicit integrations such as Quark Drive, Jianying and LibTV may send data or cost credits. CLI help and some diagnostics are currently in Chinese.

[Local index](docs/local-index.en.md) · [Optional integrations](docs/integrations.en.md) · [Contributing](CONTRIBUTING.md) · [Changelog](CHANGELOG.md)
