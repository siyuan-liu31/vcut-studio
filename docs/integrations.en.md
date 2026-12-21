# Local tools and optional integrations

[Chinese guide](integrations.md) · [Local search](local-index.en.md) · [Anime tools](anime.en.md)

You can use a named local index and the offline demo without an editor, network service or login. Run `vcut deps visual` for the FFmpeg tools. Use `vcut hf check ./demo` for a local HyperFrames project. Review paths and preserve local configuration before changing installations.

## Codex

Run `vcut update --only skill --apply` to install the bundled VCut skill. Start a new session. Modified local files are protected. For the independent overlay skill copy the complete skills/remove-video-watermark folder into your project's .agents/skills directory. Preserve existing customizations. Keep scripts and bilingual references together.

## Jianying

The desktop connector requires its supported environment and an account. Availability can vary by platform and region. Check the installed desktop application and Node environment. Work from a confirmed project identity and timeline. Review the integration's data transfer and credit notice before any submission. Use the following only when you want the connection.

```sh
vcut install --skill --codex
vcut doctor
vcut list --limit 3
```

Check name, type and ID. Keep revisions as new timelines in the same project. Capture request and task IDs. Resume existing tasks after interruptions. An unknown outcome must be reconciled before another submission. Confirm the intended export destination and read back the file. Legacy cutcli requires an explicit choice.

On macOS inspect local personal text presets using `vcut captions presets`. Verify font availability and supported status. For an offline plain draft copy use `vcut captions apply --preset "Bottom" --track 1 --input copy.json --output styled.json` with the actual preset name and track. Check the planned changes before appending `--run`. Inspect the title and lower caption tracks separately.

## Other optional tools

- Existing Manjian libraries use their own adapters. Explicitly select a named index for native search. Quark Drive searches use a separate authorized session and may contact an external service.
- LibTV uses its official CLI. Check model, resolution, input rights, quoted credits and explicit user permissions. Review the generation check before any submission. Track the same job through delivery.
- The legacy macOS enhancement route uses separate Topaz Video AI 7 and SVFI installations. Run `vcut deps topaz svfi` before planning. It uses a different stage order from `--engine anime`. Keep the engines explicit and check third-party licenses.

Review `vcut help update` before updating individual components. Replacing a binary leaves models, local indexes, private styles and caches separate. Preserve them when moving installations.
