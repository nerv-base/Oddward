#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# 在添加私有 GTK 前生成系统包。暂存目录由 build-linux.sh 创建和清理。
set -euo pipefail
version=$1
work=$2
prefix=$work/Oddward.AppDir/usr
out=$work/publish
# Debian、RPM 都把 ~ 排在正式版之前。RPM 的版本字段不允许短横线。
pkgver=${version/-/\~}
pkgver=${pkgver//-/.}

deb=$work/deb
mkdir -p "$deb/DEBIAN"
cp -a "$prefix" "$deb/usr"
cat > "$deb/DEBIAN/control" <<EOF
Package: oddward
Version: $pkgver
Section: games
Priority: optional
Architecture: amd64
Maintainer: Oddward contributors <noreply@github.com>
Homepage: https://github.com/nerv-base/Oddward
Installed-Size: $(du -sk "$prefix" | cut -f1)
Depends: libgtk-4-1 (>= 4.14), libvulkan1
Suggests: gstreamer1.0-plugins-good, gstreamer1.0-libav
Description: Unofficial launcher for Neverness to Everness (CN)
 Native Linux launcher with game installation, updates and a Windows login
 helper for use with a separately installed Proton runtime.
EOF
dpkg-deb --root-owner-group --build "$deb" "$out/oddward_${version}_amd64.deb"

# rpmbuild 会展开 _topdir 中的宏，避免将用户工作区路径写进 spec。
rpmroot=$(mktemp -d /tmp/oddward-rpm.XXXXXXXX)
trap 'rm -rf -- "$rpmroot"' EXIT
ODDWARD_PREFIX="$prefix" rpmbuild -bb --define "_topdir $rpmroot" \
    --define "oddward_version $pkgver" packaging/linux/oddward.spec
mv "$rpmroot/RPMS/x86_64/oddward-$pkgver-1.x86_64.rpm" "$out/oddward-$version-1.x86_64.rpm"
