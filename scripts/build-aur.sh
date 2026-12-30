#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# 正式配方从公开的源码 Tag 和 Release 取包。CI 使用本地归档，不生成指向虚构版本的 URL。
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1:-}
if [[ ! $version =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ || ! ${2:-} =~ ^(--local)?$ ]]; then
    echo 'Usage: bash scripts/build-aur.sh X.Y.Z [--local]' >&2
    exit 2
fi
out="$PWD/artifacts/linux/$version"
mkdir -p "$out"
work=$(mktemp -d "$out/.aur-XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
url=https://github.com/nerv-base/Oddward
binary=oddward-$version-linux-amd64.tar.gz
source=Oddward-$version.tar.gz
pkgver=${version/-/pre.}
pkgver=${pkgver//-/.}

mode=${2:-}
release=${ODDWARD_RELEASE:-0}
[[ $release == 0 || $release == 1 ]]
notes=oddward-$version-notes.md
notes_url=$notes
if [[ $mode == --local ]]; then
    git archive --format=tar.gz --prefix="Oddward-$version/" -o "$work/$source" HEAD
    cp "$out/$binary" "$work/"
    cp "$out/SHA256SUMS.txt" "$work/"
    if [[ $release == 1 ]]; then
        cp "${ODDWARD_RELEASE_NOTES:-docs/releases/v$version.md}" "$work/$notes"
    fi
else
    [[ $version == "$pkgver" ]] || { echo 'Use --local for prereleases.' >&2; exit 2; }
    for name in "$binary" SHA256SUMS.txt; do
        curl -fsSL --retry 2 --proto '=https' "$url/releases/download/v$version/$name" -o "$work/$name"
    done
    curl -fsSL --retry 2 --proto '=https' "$url/archive/refs/tags/v$version.tar.gz" -o "$work/$source"
    release=1
    notes_url="$notes::$url/releases/download/v$version/release-notes.md"
    curl -fsSL --retry 2 --proto '=https' "${notes_url#*::}" -o "$work/$notes"
    digest=$(sha256sum < "$work/$notes")
    grep -Fxq "${digest%% *}  release-notes.md" "$work/SHA256SUMS.txt"
fi

# 校验目标归档，避免把缺包或同目录其他文件的摘要写入 PKGBUILD。
checksum=$(cd "$work" && sha256sum "$binary")
if ! grep -Fxq "$checksum" "$work/SHA256SUMS.txt"; then
    echo "Missing or incorrect SHA256 for $binary" >&2
    exit 1
fi
for pkg in oddward oddward-bin; do
    if [[ $pkg == oddward ]]; then
        name=$source
        location="$source::$url/archive/refs/tags/v$version.tar.gz"
    else
        name=$binary
        location="$url/releases/download/v$version/$binary"
    fi
    if [[ $mode == --local ]]; then location=$name; fi
    hash=$(sha256sum "$work/$name")
    recipe=$(<"packaging/linux/aur/$pkg/PKGBUILD.in")
    recipe=${recipe//@PKGVER@/$pkgver}
    recipe=${recipe//@VERSION@/$version}
    recipe=${recipe//@SOURCE@/$location}
    if [[ $pkg == oddward ]]; then
        notes_source='' notes_hash=''
        if [[ $release == 1 ]]; then
            digest=$(sha256sum < "$work/$notes")
            notes_source=" '$notes_url'"
            notes_hash=" '${digest%% *}'"
        fi
        recipe=${recipe//@RELEASE@/$release}
        recipe=${recipe//@NOTES_SOURCE@/$notes_source}
        recipe=${recipe//@NOTES_HASH@/$notes_hash}
    fi
    mkdir "$work/$pkg"
    printf '%s\n' "${recipe//@SHA256@/${hash%% *}}" > "$work/$pkg/PKGBUILD"
    (
        cd "$work/$pkg"
        export SRCDEST="$work" PKGDEST="$PWD" PKGEXT=.pkg.tar.zst BUILDDIR="$PWD"
        makepkg --printsrcinfo > .SRCINFO
        # Ubuntu CI 没有 Arch 安装数据库，仅在本地归档演练中略过 pacman 依赖检查。
        args=()
        if [[ $mode == --local && ! -f /etc/arch-release ]]; then args=(--nodeps); fi
        makepkg --noconfirm --nosign "${args[@]}"
        mkdir -p "$work/aur/$pkg"
        mv PKGBUILD .SRCINFO ./*.pkg.tar.zst "$work/aur/$pkg/"
        if [[ $mode == --local ]]; then mv "$work/$name" "$work/aur/$pkg/"; fi
        if [[ $mode == --local && $pkg == oddward && $release == 1 ]]; then
            mv "$work/$notes" "$work/aur/$pkg/"
        fi
    )
done

# 两个配方都成功后再替换同版本的输出，避免重跑时混入旧归档。
cd "$work/aur"
sha256sum -- */* */.SRCINFO > SHA256SUMS.txt
exec 9<"$out"
flock 9
if [[ -d $out/aur ]]; then mv "$out/aur" "$work/previous"; fi
mv "$work/aur" "$out/aur"
