# Choose a restoration method

Work on authorized copies. Compare the earliest source against the previous result at equal scale. Protect text that belongs to the scene. Do not crop away an overlay without approval.

- A translucent mark may preserve background detail. Inspect several backgrounds to estimate its opacity and edges. Test a small area first. Bright clipped pixels and nearly opaque strokes cannot be reliably inverted. Treat residual strokes separately.
- For a solid logo, look for a clean view in the same shot. Align stable landmarks, reject occluded pixels and feather the correction locally. Prefer spatial fills on flat regions. Try LaMa for a larger hole and inspect invented textures.
- For changing dialogue, include outlines, shadows, glow, fades and overlapping lines in the mask. Change it at the actual text change. Compare short and long temporal windows at the beginning and end of a shot.
- For flicker, compare the untouched background and corrected area across several frames. Limit reuse to a stable section. Check edges against moving foreground. Preserve intentional flashes and grain.

Review the result under [shot repair checks](shot-repair.md). If a clean plate cannot be recovered, report the range and uncertainty.
