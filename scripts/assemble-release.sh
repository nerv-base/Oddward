#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# 只汇总本次工作流下载的三个构件，所有校验通过后再写入发布目录。
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1:?missing version}
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]
inputs=artifacts/release-inputs
windows=artifacts/release-windows
linux=artifacts/oddward-linux-amd64-$version
out=artifacts/unified/$version
mkdir -p "$out"
work=$(mktemp -d "$out/.assemble-XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
mkdir "$work/publish"

cmp "$inputs/release-notes.md" "$windows/release-notes.md"
go run ./tools/updatesign verify -version "$version" -notes "$inputs/summary.txt" -out "$windows"
archive=oddward-$version-linux-amd64.tar.gz
packages=("Oddward-$version-x86_64.AppImage" "$archive" "oddward_${version}_amd64.deb" "oddward-$version-1.x86_64.rpm")
# 对照 Linux 作业验过的四个文件重新计算摘要，独立核对两平台内嵌公告。
(cd "$linux" && sha256sum "${packages[@]}" | sort | diff - <(sort SHA256SUMS.txt))
tar -xOzf "$linux/$archive" "oddward-$version/share/doc/oddward/release-notes.md" | cmp - "$inputs/release-notes.md"
for name in "${packages[@]}"; do
    install -m644 "$linux/$name" "$work/publish/$name"
done
for name in "oddward-$version-setup.exe" "oddward-$version-app.zip" update.json update.json.sig release-notes.md; do
    install -m644 "$windows/$name" "$work/publish/$name"
done
(
    cd "$work/publish"
    for file in *; do test -s "$file"; done
    chmod +x ./*.AppImage
    LC_ALL=C sha256sum * > SHA256SUMS.txt
    sha256sum --check --strict SHA256SUMS.txt
)
exec 9<"$out"
flock 9
if [[ -d $out/publish ]]; then mv "$out/publish" "$work/previous"; fi
mv "$work/publish" "$out/publish"
