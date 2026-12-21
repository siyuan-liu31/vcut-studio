# Motion and speed ramps

[Chinese guide](motion.md) · [Model environment](anime.en.md) · [Plan effects](effects.en.md)

Try one silent shot with a clear direction of travel. Preview before paying the cost of interpolation.

```sh
vcut interpolate input.mp4 test.mp4 --engine anime --motion microwave+pull --frames 49 --fps 60 --draft --run
vcut interpolate input.mp4 pan.mp4 --engine anime --curve fast-slow-fast --motion whip --frames 60 --fps 60 --draft --run
vcut motion analyze reference.mp4 --output reference.json --run
```

`microwave` is a short reversal, `pingpong` travels out and back, `reverse` plays backward and `freeze` holds mid-shot. Allow at least five output frames for time presets. Combine time first and camera second with a plus. A preset or JSON providing its own time track cannot also use an external curve or speed. Camera-only presets include push, pull, whip, punch, spin and push-pull.

## A 49-frame example

Use a shot with at least 59 source frames. Save as move.json. Inspect the plan with `vcut interpolate input.mp4 preview.mp4 --engine anime --fps 60 --motion move.json --draft` and append `--run` to render.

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

- The time keys pair output and source frames. Fractional source positions are allowed. Cover output frame zero through the last frame. A six-value key adds cubic Bézier controls for the outgoing interval.
- Pan values are normalized offsets, positive to the right and down. Zoom runs from 1 to 8. Rotation is in degrees. Check actual crop at maximum rotation. The safe frame can limit travel.
- Tracking choices include none, auto, face, eye and subject. Eye tracks the midpoint. Inspect identity switches and occlusions. Lag delays camera motion in output frames. Leave enough space after the final camera key. Keep impact inside the shot.
- Overshoot and shake are bounded at 0.3 and 0.1 respectively. Start with the time track alone. Inspect shutter blur and edge duplication only after motion is readable.

## Verify the turn

Look for the last forward step, a single change of direction, then an accelerating retreat. Step through the source and export separately. A repeated drawing can be intentional. Track the subject against a fixed background to separate the camera from the gesture. Check the analyzer's cut and reverse candidates visually. Render one shot at a time from original frames, keep sound locked and use the motion plan once.
