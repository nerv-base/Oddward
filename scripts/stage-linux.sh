#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# 共用发行目录，AUR 从源码构建时只需要 Go、jq 和基础命令行工具。
set -euo pipefail
version=${1:?missing version}
prefix=${2:?missing staging prefix}
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0
if [[ $(go env GOVERSION) != go1.27.3 ]]; then
    echo 'Go 1.27.3 is required' >&2
    exit 1
fi

id=org.oddward.Oddward
mkdir -p "$prefix/bin" "$prefix/lib/oddward"
flags=(-mod=readonly -trimpath -tags mygo_noinspector)
ldflags="-s -w -X github.com/nerv-base/Oddward/internal/buildinfo.Version=$version"
notes="docs/releases/v$version.md"
if [[ ${ODDWARD_RELEASE:-0} == 1 ]]; then
    notes=${ODDWARD_RELEASE_NOTES:-$notes}
    [[ -s $notes ]] || { echo "Missing release notes for $version" >&2; exit 1; }
    ldflags+=" -X main.linuxRelease=1 -X github.com/nerv-base/Oddward/internal/buildinfo.TelemetryURL=https://api.oddward.org"
fi
if [[ ${3:-} == --portable ]]; then
    ldflags+=" -X main.portableGTK=../lib/oddward/gtk/libgtk-4.so.1"
fi
go build "${flags[@]}" -ldflags "$ldflags" -o "$prefix/bin/oddward" ./cmd/launcher
GOOS=windows go build "${flags[@]}" -ldflags '-s -w -H=windowsgui' -o "$prefix/lib/oddward/cnhelper.exe" ./cmd/cnhelper
install -Dm644 "packaging/linux/$id.desktop" "$prefix/share/applications/$id.desktop"
install -Dm644 internal/branding/icon.png "$prefix/share/icons/hicolor/1024x1024/apps/$id.png"
if [[ -f $notes ]]; then
    install -Dm644 "$notes" "$prefix/share/doc/oddward/release-notes.md"
fi

# licenses/** 按原始字节检出。只安装清单列出的许可，逐项校验上游 SHA-256。
notices="$prefix/share/licenses/oddward"
install -Dm644 LICENSE "$notices/Oddward.LICENSE.txt"
install -m644 THIRD_PARTY_NOTICES.md licenses/SOURCES.json "$notices/"
mkdir -p "$prefix/share/doc/oddward"
cat THIRD_PARTY_NOTICES.md LICENSE > "$prefix/share/doc/oddward/copyright"
jq -er 'select(.schema == 1) | .files[] |
    if (.file | test("^[a-zA-Z0-9._-]+(/[a-zA-Z0-9._-]+)+$") and (split("/") | index("..") == null))
    then "\(.sha256)  \(.file)" else error("invalid license path") end' licenses/SOURCES.json |
while read -r digest file; do
    echo "$digest  licenses/$file" | sha256sum --check --strict --quiet
    install -Dm644 "licenses/$file" "$notices/$file"
done
