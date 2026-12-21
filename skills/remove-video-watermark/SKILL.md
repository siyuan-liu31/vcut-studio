---
name: remove-video-watermark
description: Select clean intervals or restore authorized video with translucent marks, solid logos, hard subtitles or residual text. Use for local repair, seam inspection and color checks.
---

# VCut · Overlay repair

Respond in the user’s language. Use this guide in any language. For extra detail in Chinese, consult only the relevant section of `SKILL.zh-CN.md` or the matching .zh-CN.md reference.

Start with the earliest clean source available. Keep originals, framing, dimensions, duration, frame rate and sound unless the request changes them. Save a separate output. Limit work to authorized material.

1. Distinguish selecting naturally clean shots from removing text while retaining the shot. Inspect subtitle streams with ffprobe and view decoded frames with subtitles disabled. Disable or remove only requested soft tracks. Mixed sources may also contain burned-in text.
2. Read [shot repair](references/shot-repair.md) for selection, tracking, shot boundaries and diagnostics. Use `vcut help repair` and `vcut deps repair ocr lama`. Automatic text detection needs macOS Vision and Swift. Use a known `--roi x,y,w,h` to bypass OCR. Inspect `vcut repair subtitles input.mp4 clean.mp4` first. Choose watermark for a logo or both for both tasks. Inspect ranges and protect signs with `--protect`. Use `--tracks keep` if separate subtitle streams must survive. Append `--run` to write.
3. Start with automatic method and model. For a stubborn region consult [restoration](references/restoration.md). Compare temporal borrowing, spatial repair and inpainting on the hardest segment. Avoid borrowing across cuts. Verify `vcut deps sttn raft` before requesting optional models. Use `--low-memory` for long or high-resolution input. Do not silently replace a requested model.
4. Review frameRanges, operations, verification, colorCheck, modelCounts, modelWarnings and reviewRanges. Inspect the first and last affected frames, changes of text, faces, moving edges and foreground crossings. Compare against the original and prior version. Diagnose leftover text, shifted colors, broken lines and flicker independently.
5. Confirm file streams and duration. Explain repairs and remaining uncertain ranges. If a revision is needed, rebuild the affected region from original footage while protecting approved areas. Cropping, muting, uploading or paid generation require the corresponding user scope.
