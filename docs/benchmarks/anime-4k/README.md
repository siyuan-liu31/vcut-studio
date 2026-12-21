# Original, 2× and 4K at the same instant

[English](README.md) · [简体中文](README.zh-CN.md) · [Raw timings](timings.csv) · [Install the models](../../anime.en.md)

![A 3D conversation and 2D turn, with input on the left, 2× in the middle and UHD on the right](compare.webp)

The easiest improvement to see is the change from the original to 2×. Look at the eyelashes and the ends of the hair. At this display size the difference between 2× and UHD is smaller. The fight scene shows how both outputs can inherit a bad intermediate frame.

Each silent MP4 shows two full-speed passes, then a 3× crop at quarter speed. All columns share one clock. The source repeats the last frame between samples. The comparison file is 1920 pixels wide, 640 per column. Labels refer to the underlying outputs. Open the stills to inspect details.

## 3D dialogue

[![Hairline, eyes and cheek texture](dialogue-3d.jpg)](dialogue-3d.jpg)

[Silent MP4 · 6 seconds](https://raw.githubusercontent.com/siyuan-liu31/vcut-studio/main/docs/benchmarks/anime-4k/dialogue-3d.mp4)

The fringe separates more clearly while cheek texture becomes smoother. This test blends 70% model output with 30% conventional Lanczos resizing. The one-second 752×560 source at 24 fps produces 1504×1120 and 3840×2160 at 60 fps. The UHD image occupies 2900×2160, with side padding hidden in the comparison.

## A 2D turn at eight frames per second

[![Hair crossing the shoulder during a turn](turn-2d.jpg)](turn-2d.jpg)

[Silent MP4 · 4.5 seconds](https://raw.githubusercontent.com/siyuan-liu31/vcut-studio/main/docs/benchmarks/anime-4k/turn-2d.mp4)

Watch the lock of hair as it passes the shoulder. Motion becomes more continuous. Fine strands can merge. To simulate a difficult input, the test took every third frame from 720p and resized to 640×360. Six frames cover 0.75 seconds. Outputs are 1280×720 and UHD at 60 fps, both at 100% model blend. The 4× model reaches 2560×1440 here. Lanczos completes the resize to UHD.

## Fast occlusion

[![A moving forearm leaves a double outline in both processed versions](action-2d.jpg)](action-2d.jpg)

[Silent MP4 · about 4.5 seconds](https://raw.githubusercontent.com/siyuan-liu31/vcut-studio/main/docs/benchmarks/anime-4k/action-2d.mp4)

A forearm passes in front of a face. Both processed versions show a double outline. Inspect the intermediate frames before upscaling. Preserving the original cadence can give a better result here. Input is 18 frames of 1280×720 at approximately 23.976 fps over 0.75075 seconds. Both outputs use 100% blend at 60000/1001 fps, 2560×1440 and UHD.

## Runtime in seconds

Each column is the median of three alternating warm runs. Wall time includes decoding, transfers and encoding. The range gives the minimum and maximum wall times.

| Shot | Output | RIFE | Upscale, resize and blend | Wall | Range |
| --- | --- | ---: | ---: | ---: | ---: |
| Dialogue | 2× | 0.833 | 3.145 | 4.219 | 4.214–4.293 |
| Dialogue | UHD | 0.885 | 9.083 | 10.562 | 10.540–10.580 |
| Turn | 2× | 0.390 | 1.028 | 1.513 | 1.513–1.571 |
| Turn | UHD | 0.416 | 4.123 | 5.003 | 4.968–5.013 |
| Occlusion | 2× | 1.432 | 5.343 | 7.143 | 7.065–7.258 |
| Occlusion | UHD | 1.451 | 8.890 | 11.042 | 10.896–11.385 |

UHD took 2.50×, 3.31× and 1.55× as long respectively. Most additional time went to scaling and postprocessing. RIFE 4.26 ran at source resolution before AnimeVideo V3. Interpolation timestamps can fall between source frames, and reused frames can share upscale work.

| Shot | Input frames | RIFE calls | Frames upscaled | Output frames |
| --- | ---: | ---: | ---: | ---: |
| Dialogue | 24 | 46 | 59 | 60 |
| Turn | 6 | 35 | 39 | 45 |
| Occlusion | 18 | 36 | 41 | 45 |

## Conditions and limits

The original test used an Apple M5 Pro with 24 GB unified memory, PyTorch 2.16.0, MPS half precision and single-precision optical flow warping. FFmpeg encoded silent H.264 with libx264, veryfast and CRF 16. All 3D source frames were retained. Near-duplicate 2D drawings could share processing while retaining duration.

The standalone benchmark excludes startup, model loading, warmup, verification and comparison assembly. The 2× path resized on device. UHD used 640×480 tiles with up to 24 pixels of context and CPU resizing and padding. Encoding can overlap compute. Timings are specific to these short inputs.

Display samples came from earlier renders. The 3D pipelines applied blending at different stages and the 2D inputs had different encoding histories. There is no native 4K ground truth. Treat the images as qualitative examples. The media is for authorized noncommercial display only and is excluded from the MIT license.

[Back to VCut Studio](../../../README.md)
