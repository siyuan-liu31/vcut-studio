---
name: vcut
description: Operate VCut for anime portrait animation, green-screen MP4, local video search, editing, overlay repair, shot matching, color styles, motion planning, RIFE interpolation, AnimeVideo V3 upscaling, captions, Jianying and LibTV integrations.
---

# VCut Studio

Respond in the user’s language. Use this guide in any language. For extra detail in Chinese, consult only the relevant section of `SKILL.zh-CN.md` or the matching .zh-CN.md reference.

## Scope and tools
Use the user's authorized sources, project and deliverable. For advice stay read-only. Prefer the installed `vcut` command. Check `vcut version`, `vcut help COMMAND` and `vcut deps COMPONENT` as needed. Report missing prerequisites precisely. Never silently change engine, start a download, upload media or spend credits. Preserve originals, indexes, previous drafts and model installations. Use a fresh output path. For planning commands inspect the plan before `--run`. Some commands such as indexing and media cuts write by default.

## Find and prepare footage
- List libraries with `vcut index --list`. Search a named index with `vcut find coast --index trip --limit 5`. Only create or refresh an index when requested. Add `--probe` for durations or `--visual` for `vcut similar still.jpg --index trip`. Verify candidates visually. A miss does not authorize searching external services.
- Existing Manjian installations can use `vcut find KEYWORD --limit 5` and `--source asset`. Source ranges use microseconds. For Quark Drive use the quarkclouddrive skill only on request. Keep credentials with the official CLI and relay notice.text verbatim. Use `vcut help media` for cuts and `vcut help hf` for HyperFrames.
- For overlay removal first check `vcut help repair` and `vcut deps repair ocr lama`. Separate subtitle tracks from burned-in pixels. Inspect ranges and protect signs. Use subtitles, watermark or both. Set `--tracks keep` to preserve separate tracks when removing dialogue. Review shot boundaries, residuals, occlusions, color and audio. Use `--low-memory` as needed. See the remove-video-watermark skill for difficult cases.

## Animate an illustration
Use `vcut help animate` and `vcut deps animate`. For a single anime portrait, preflight `vcut animate portrait.png green.mp4`, then add `--run` for authorized rendering. Deliver **MP4 only** at the original resolution. Default green hides particles. Use `--background original` to keep the scene. Use `--lossless` for exact RGB frames if the decoder supports it. Standard H.264 is for editing and pads odd edges. For an existing constant-rate animated WebP, use `vcut animate prior.webp edit.mp4 --from-webp --run` to preserve timing. Check frame count, dimensions, matte edges and motion. No cloud service or Codex login is needed.

## Edit and finish
1. Lock soundtrack, cut points and direction. Analyze motion per shot with `vcut motion analyze`. Use `vcut fx list` and `vcut fx plan` to plan from audio. Verify hits against visible gestures. Inspect status, reason, keys and cuts. Render planned shots only. If compactSource exists, apply the motion to that selected sequence. For review items change the selection or timing. Keep intentional holds. Avoid interpolating across cuts or people.
2. Preview at original color using `vcut interpolate shot.mp4 preview.mp4 --engine anime --motion move.json --fps 60 --draft --run`. Use silent footage or explicit authorized `--mute`. Draft uses nearest frames. Compare in real time, then inspect the turn, beat and exit frame by frame. Wait for rough-cut approval before final processing.
3. For grading use `vcut deps color` and `vcut color style list`. The user's current reference takes precedence. Without one, use their chosen style or configured default. If none exists, disclose it. Save, overwrite or set a default only on request. Compare strengths with `color preview`, save an approved recipe with `color match`, then `color apply` to the matched original shot. Optional `--vision full` adds semantic and composition matching. Check dependencies and local cache. Verify faces, skin, highlight clipping, cuts and flicker. Avoid double grading.
4. Return to native source frames. Recreate any approved key selection on the graded source. Check `vcut deps anime` before installing anything. Use `--engine anime` explicitly. `enhance` runs RIFE 4.26 at source dimensions then AnimeVideo V3 to 3840×2160 UHD with padding as needed. Model blend is 100% for 2D, 70% for 3D or unknown. Skip unnecessary passes. Replay the approved motion plan or time CSV exactly once. A time CSV alone omits camera transforms. Reverse CSV segments require `--bidirectional`. Keep the locked audio separately and place rendered shots at 1×.
5. Check actual dimensions, timestamps, drift, duplicate drawings, eye and hair contours, double images, captions and seams. On macOS check `vcut captions presets` and font support before applying a preset to an editable copy. Preserve title styling separately. Report output paths, processing time, remaining issues and any stages skipped.

## Connected services
Keep versions as separate timelines in the same confirmed project. Check name, type and ID. For Jianying use the official integration and honor its exact first-use disclosure and approvals. Before a creative submission through VCut, run `vcut notice` and convey it verbatim. Confirm the scope of material transfer, billing and export. Prefer official MCP approval cards. Keep request IDs stable. On uncertainty inspect status and resume the same task using `vcut task wait ID --kind editor` or hub as appropriate. Preserve error codes and IDs. Never resubmit a pending job or fall back to cutcli. Verify the resulting timeline and exported file independently.

Use LibTV only when explicitly chosen, via its official CLI. Check the applicable skill, model, resolution, price and permissions before submission. Confirm any use of video as model input. Reuse the returned check for the authorized generation. Track the same job through download and verify its parent project.
