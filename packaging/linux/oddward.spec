# SPDX-License-Identifier: GPL-3.0-or-later
# 两个程序已在统一构建时裁剪，禁止 RPM 二次改写二进制或创建额外的 build-id 链接。
%global debug_package %{nil}
%global _build_id_links none
%global __strip /bin/true
Name: oddward
Version: %{oddward_version}
Release: 1
Summary: Unofficial launcher for Neverness to Everness (CN)
License: GPL-3.0-or-later
URL: https://github.com/nerv-base/Oddward
ExclusiveArch: x86_64
Requires: (gtk4 >= 4.14 or libgtk-4-1 >= 4.14)
Requires: libvulkan.so.1()(64bit)

%description
Native Linux launcher with game installation, updates and a Windows login
helper for use with a separately installed Proton runtime.

%install
mkdir -p "%{buildroot}/usr"
cp -a "$ODDWARD_PREFIX/." "%{buildroot}/usr/"

%files
%defattr(-,root,root,-)
/usr/bin/oddward
/usr/lib/oddward
/usr/share/applications/org.oddward.Oddward.desktop
/usr/share/icons/hicolor/1024x1024/apps/org.oddward.Oddward.png
%license /usr/share/licenses/oddward
/usr/share/doc/oddward
