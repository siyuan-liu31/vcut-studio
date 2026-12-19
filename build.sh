#!/bin/sh
set -eu
cd "$(dirname "$0")"
go vet ./...
go test -count=1 ./...
for target in darwin/arm64 darwin/amd64 windows/amd64 linux/amd64 linux/arm64; do
  os=${target%/*}
  arch=${target#*/}
  ext=""
  if [ "$os" = windows ]; then ext=.exe; fi
  mkdir -p "dist/$os-$arch"
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -buildvcs=false -trimpath -ldflags='-s -w' -o "dist/$os-$arch/vcut$ext" .
done
