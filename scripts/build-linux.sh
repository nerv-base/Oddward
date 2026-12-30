#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
set -euo pipefail
cd "$(dirname "$0")/.."

version=${1:-}
if [[ ! $version =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
    echo 'Usage: bash scripts/build-linux.sh X.Y.Z[-prerelease]' >&2
    exit 2
fi
export GOTOOLCHAIN=local

out="$PWD/artifacts/linux/$version"
mkdir -p "$out"
work=$(mktemp -d "$out/.build-XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
app=$work/Oddward.AppDir
prefix=$app/usr
licenses=$prefix/share/licenses
id=org.oddward.Oddward
mkdir -p "$work/publish"

# 一次构建主程序与助手。保留相对目录，挂载路径和解包位置都可以变化。
bash scripts/stage-linux.sh "$version" "$prefix" --portable
bash scripts/package-linux-native.sh "$version" "$work"

fetch() {
    local url=$1 target=$2 digest=$3
    curl --fail --silent --show-error --location --retry 2 --retry-all-errors --connect-timeout 15 --max-time 120 \
        --proto '=https' -o "$target" "$url" || return 1
    echo "$digest  $target" | sha256sum --check --status || {
        echo "SHA256 mismatch: $url" >&2
        return 1
    }
}

# 两个便携包使用相同的私有库。只解包经校验的文件，不运行 deb 的安装脚本。
snapshot=https://snapshot.ubuntu.com/ubuntu/20261227T000000Z
gtk=$prefix/lib/oddward/gtk
mkdir -p "$gtk"
while read -r digest path libraries; do
    deb=${path##*/}
    package=${deb%%_*}
    if [[ $path == https://snapshot.debian.org/* ]]; then
        # Debian 的这版 GIO 提供 libnice 所需的符号，且仍兼容 glibc 2.38。
        mirror="https://snapshot-cloudflare.debian.org/${path#https://snapshot.debian.org/}"
        fetch "$path" "$work/$deb" "$digest" || fetch "$mirror" "$work/$deb" "$digest"
    else
        fetch "$snapshot/$path" "$work/$deb" "$digest" || fetch "https://archive.ubuntu.com/ubuntu/$path" "$work/$deb" "$digest"
    fi
    # libatomic1 的版权文件链接到同版本的 gcc-14-base，按锁文件顺序解到同一目录。
    dpkg-deb -x "$work/$deb" "$work/packages"
    install -Dm644 "$work/packages/usr/share/doc/$package/copyright" "$licenses/$package/copyright"
    read -ra sonames <<< "$libraries"
    for soname in "${sonames[@]}"; do
        src=usr/lib/x86_64-linux-gnu/$soname
        if [[ ! -f $work/packages/$src ]]; then src=lib/x86_64-linux-gnu/$soname; fi
        install -m644 "$work/packages/$src" "$gtk/$soname"
        patchelf --set-rpath "\$ORIGIN" "$gtk/$soname"
    done
done < packaging/linux/gtk.lock
install -m644 packaging/linux/gtk.lock "$licenses/gtk.lock"
cp -a /usr/share/common-licenses "$licenses/"

archive=oddward-$version-linux-amd64.tar.gz
image=Oddward-$version-x86_64.AppImage
tar --owner=0 --group=0 --transform="s,^usr,oddward-$version," -czf "$work/publish/$archive" -C "$app" usr

# Type 2 的运行时后直接拼接 SquashFS，构建时无需挂载镜像。
fetch https://github.com/AppImage/type2-runtime/releases/download/20251108/runtime-x86_64 \
    "$work/runtime" 2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d
install -m644 packaging/linux/appimage-runtime.LICENSE "$licenses/"
install -m755 packaging/linux/AppRun "$app/AppRun"
ln -s "usr/share/applications/$id.desktop" "$app/$id.desktop"
ln -s "usr/share/icons/hicolor/1024x1024/apps/$id.png" "$app/$id.png"
ln -s "$id.png" "$app/.DirIcon"
mksquashfs "$app" "$work/root.squashfs" -noappend -all-root -no-xattrs -no-progress -comp zstd -Xcompression-level 12
cat "$work/runtime" "$work/root.squashfs" > "$work/publish/$image"
chmod 755 "$work/publish/$image"

cd "$work/publish"
packages=("$archive" "$image" "oddward_${version}_amd64.deb" "oddward-$version-1.x86_64.rpm")
sha256sum "${packages[@]}" > SHA256SUMS.txt
flock "$out" mv -f -- "${packages[@]}" SHA256SUMS.txt "$out/"
