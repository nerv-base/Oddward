#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# 从四种原生包反查安装内容。可在独立 X11 桌面中加 --window 验证系统 GTK。
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1:?missing version}
out="$PWD/artifacts/linux/$version"
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
(cd "$out" && sha256sum -c SHA256SUMS.txt)
(cd "$out/aur" && sha256sum -c SHA256SUMS.txt)

deb="$out/oddward_${version}_amd64.deb"
rpm="$out/oddward-$version-1.x86_64.rpm"
pkgver=${version/-/\~}
pkgver=${pkgver//-/.}
[[ $(dpkg-deb -f "$deb" Package) == oddward ]]
[[ $(dpkg-deb -f "$deb" Architecture) == amd64 ]]
[[ $(dpkg-deb -f "$deb" Version) == "$pkgver" ]]
dpkg-deb -f "$deb" Depends | grep -F 'libgtk-4-1 (>= 4.14)'
[[ $(rpm -qp --qf '%{NAME}:%{VERSION}-%{RELEASE}:%{ARCH}' "$rpm") == "oddward:$pkgver-1:x86_64" ]]
rpm -qpR "$rpm" | grep -F 'gtk4 >= 4.14'
dpkg-deb -x "$deb" "$work/deb"
mkdir "$work/rpm"
(cd "$work/rpm" && rpm2cpio "$rpm" | cpio -idm --quiet)

tar -xzf "$out/oddward-$version-linux-amd64.tar.gz" -C "$work"
archive="$work/oddward-$version"
for pkg in oddward oddward-bin; do
    recipe="$out/aur/$pkg"
    (cd "$recipe" && makepkg --printsrcinfo | diff - .SRCINFO)
    grep -Fx "pkgbase = $pkg" "$recipe/.SRCINFO"
    grep -F 'depends = gtk4>=4.14' "$recipe/.SRCINFO"
    mkdir "$work/$pkg"
    bsdtar -xf "$recipe/"*.pkg.tar.zst -C "$work/$pkg" usr
done

for kind in deb rpm oddward-bin oddward; do
    prefix="$work/$kind/usr"
    echo "Checking $kind"
    test -x "$prefix/bin/oddward"
    test -s "$prefix/lib/oddward/cnhelper.exe"
    test ! -e "$prefix/lib/oddward/gtk"
    test -s "$prefix/share/doc/oddward/copyright"
    diff -qr "$archive/share/doc/oddward" "$prefix/share/doc/oddward"
    diff -qr "$archive/share/licenses/oddward" "$prefix/share/licenses/oddward"
    test -s "$prefix/share/icons/hicolor/1024x1024/apps/org.oddward.Oddward.png"
    desktop-file-validate "$prefix/share/applications/org.oddward.Oddward.desktop"
    # 源码包从归档重编译，没有 Git 构建标记。其余包必须保留两个二进制的每一个字节。
    if [[ $kind == oddward ]]; then
        file "$prefix/bin/oddward" | grep -E 'ELF 64-bit.*x86-64'
        file "$prefix/lib/oddward/cnhelper.exe" | grep -E 'PE32\+.*x86-64'
        diff -qr "$work/deb/usr/share" "$prefix/share"
    else
        cmp "$archive/bin/oddward" "$prefix/bin/oddward"
        cmp "$archive/lib/oddward/cnhelper.exe" "$prefix/lib/oddward/cnhelper.exe"
        if [[ $kind != deb ]]; then diff -qr "$work/deb/usr" "$prefix"; fi
    fi
    if [[ ${2:-} == --window ]]; then
        bash scripts/test-linux-package.sh system '' "$prefix/bin/oddward"
    fi
done
