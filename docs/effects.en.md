# Plan effects from an audio track

[Chinese guide](effects.md) · [Motion](motion.en.md) · [Anime environment](anime.en.md)

Run `vcut fx list` to inspect the effect IDs. The planner needs the anime Python environment. Analysis does not require model weights. Use local audio or video lasting 0.1–600 seconds. Choose an integer frame rate from 12 to 120. Check the offset of the first decoded audio stream against picture start.

```sh
vcut fx plan music.mp4 --output cues --fps 60 --run
vcut fx plan music.mp4 --shots shots.json --output pass01 --fps 60 --run
```

Omit `--run` for a path and argument check. Use fresh output folders with existing parents. Spectral onsets include voices, effects and reverb. Listen before treating one as a drum. Two-second search suggestions can span a shot boundary.

## A lift, a reversal and a spin

Save as shots.json beside the clips. Ensure music covers the last boundary.

```json
[
  {"start":0,"end":88,"source":"lift.mp4","scene":"lift","sourcePivot":18,"pivot":44,"effect":"lift"},
  {"start":88,"end":116,"source":"turn.mp4","scene":"turn","effect":"mirror-in","amount":0.16,"reversible":true,"compact":true},
  {"start":116,"end":144,"source":"spin.mp4","scene":"spin","direction":"left"}
]
```

Frames start at zero. Each shot covers start inclusive to end exclusive, lasts 5–3600 frames and must fit the audio. Provide clean single-shot sources. Check screen direction, reversibility and usable poses.

| Effect | Use | Check |
| --- | --- | --- |
| hold, push, pull | Rest or reveal | Keep faces readable |
| lift, orbit | Accelerating gesture or turn | Real motion and perspective |
| mirror, mirror-in | Forward and reverse with a pull or push | One smooth turnaround |
| reverse, recoil | Backward action or a short retreat | Reversal explicitly allowed |
| punch, whip, freeze | Hit, sideways travel or a pause | Actual contact on the accent |
| relay | One gesture across people | Matching angle, scale and eye position |

`pivot` is shot-local. The motion JSON uses local impact. The report uses global impact. Freeze starts and recoil turns on impact. With fewer than two frames left after impact the shot needs review. For lift, orbit, punch or whip use sourcePivot to land an interior source pose on the hit. Mirror modes accept fractional pivots, reverseFirst and an amount from 0.02 to 0.55.

Use compact only for mechanical holds. With keys [0,3,6,9], original frame 5 belongs to retained drawing 1. A pose at either retained endpoint requires review. Keep the original and key list. The temporary 24 fps lossless clip stores retained drawings. Apply identical keys to the matched finishing source.

## Match a gesture

```json
[
  {"start":0,"end":15,"source":"a.mp4","scene":"relay","anchors":[[0.48,0.53,0.21],[0.5,0.5,0.22]],"targets":[[0.5,0.62,0.33],[0.5,0.55,0.34]]},
  {"start":15,"end":30,"source":"b.mp4","scene":"relay","anchors":[[0.51,0.48,0.23],[0.5,0.42,0.24]],"targets":[[0.5,0.55,0.34],[0.5,0.46,0.35]]}
]
```

Each anchor and target is [center x, center y, width] in normalized units at the start and end. Use the same landmark, such as an eye midpoint and pupil distance. The planner interpolates a crop. Limits are 2.8× or 1.65× for soft inputs, with at most 0.045 change across adjacent targets. Inspect intermediate drift. Keep the cut clean and never interpolate between people.

## Render

Read pass01/plan.json and inspect status, reason, effect, analysis.keys and cuts. For planned shots use compactSource when present and otherwise the original source. Paths for motion and compactSource are relative to the plan directory. A review item has no renderable motion. Check the first shot before running this example.

```sh
vcut interpolate lift.mp4 draft.mp4 --engine anime --style 2d --motion pass01/shot-001.json --fps 60 --draft --run
```

Keep sound separate. On approval replay the same motion on native source frames using [the finishing workflow](anime.en.md).
