# Contributing · 参与开发

Start with Go 1.27.5 or newer. A local checkout is enough for development. No service login, personal footage or API key is needed to run the tests.

```sh
go mod verify
go vet ./...
go test -count=1 ./...
go test -race ./...
go build -trimpath -o vcut .
python3 examples/demo.py --bin ./vcut
```

The media smoke test needs FFmpeg with libx264 and ffprobe. It uses temporary fixtures and refuses to replace an existing demo file. For release checks on a POSIX host run `./build.sh` and `python3 package.py`. Verify the archives in dist against SHA256SUMS and test a fresh extract. Check that the packaging allowlist contains every new source file and no runtime data.

When reporting a bug, include the version, OS, command with synthetic paths, expected outcome and error code. Redact paths, user names, signed links, session IDs and account details. Never attach live indexes, private media, credentials or raw tool responses.

Keep local search offline. Add tests for new source routing, dry runs, stale files and errors. Update the four README editions when the quick start changes. Use temporary homes and `VCUT_INDEX_DIR` for integration tests. Never submit a real paid job in CI.

开发前请先在临时目录复现问题。素材、账号、外部工具和机器配置不进仓库。涉及 CLI 接口、默认来源或打包时，请同步更新帮助、文档和测试。提交流程不包含任何对外发布或付费生成操作。
