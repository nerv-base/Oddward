# 构建与发布

## 环境

- Windows 10/11 x64、PowerShell 7。
- Go **1.27.3 windows/amd64**。
- 创建安装器时还需要 Inno Setup 6。本机请自行安装，或通过 `ODDWARD_ISCC` 指定 `ISCC.exe`；`scripts/install-inno.ps1` 会查找已有安装，仅在 CI 环境允许自动安装。

从 [Go 官方下载页](https://go.dev/dl/) 获取工具链并核对官方校验值。可以安装到 PATH，也可以将压缩包解压到项目的 `.tools/go1.27.3`，使 Go 位于 `.tools/go1.27.3/go/bin/go.exe`。

`scripts/go.ps1` 优先使用项目内工具链，否则使用 PATH 中的同版本 Go。脚本固定 `windows/amd64`、默认关闭 cgo，并禁止隐式切换工具链；仅 `test -race` 为竞态检测启用 cgo，需安装兼容的 MinGW-w64 编译器。环境设置只对当前调用生效。

## 开发构建

在项目根目录执行：

```powershell
pwsh -File scripts/go.ps1 mod download
pwsh -File scripts/build-launcher.ps1
.\artifacts\native-launcher\oddward.exe
```

默认构建脚本会：

1. 使用 `mygo_noinspector` 标签构建纯 Go + MyGo Native UI Windows GUI 程序（内置 `--cnlogin-ui` 隔离登录窗口与欢迎横幅角色）。
2. 将许可证与第三方声明一同放入输出目录。

可以通过 `-Output` 指定目标文件。分发时保留输出目录中的许可证文件，不要只拿走可执行文件。

```powershell
pwsh -File scripts/build-launcher.ps1 -Output artifacts/local/Oddward.exe
```

不传 `-Version` 的产物为开发构建，不检查更新。

## Linux 构建与运行

### 统一构建

Linux CI 的 `package` 作业和本地打包共用 `scripts/build-linux.sh`。在 Ubuntu 24.04 x86_64 上准备 Go 1.27.3、curl、jq、dpkg、rpm、binutils、patchelf、squashfs-tools 和常用 GNU 命令行工具。脚本使用 `CGO_ENABLED=0` 和 `mygo_noinspector` 构建一次 Linux 主程序及 Windows 登录助手，先生成 DEB、RPM，再下载并验证锁定的 GTK 运行库和 AppImage 运行时，制作两个便携包。

```bash
version=0.0.0-local
bash scripts/build-linux.sh "$version"
cd "artifacts/linux/$version"
sha256sum -c SHA256SUMS.txt
chmod +x "Oddward-$version-x86_64.AppImage"
./Oddward-"$version"-x86_64.AppImage
```

Linux CI 使用 `0.0.0-ci.g<检出提交前 12 位>`。`oddward-linux-amd64-*` 提供上述四个包及 `SHA256SUMS.txt`，`oddward-arch-x86_64-*` 提供两套 Arch 包、配方和对应的输入归档，两个构件均保留 14 天。

### 便携包

普通用户可直接运行 AppImage。没有可用的 FUSE 时，添加 `--appimage-extract-and-run`，或用 `tar -xzf "oddward-$version-linux-amd64.tar.gz"` 解压后运行 `"./oddward-$version/bin/oddward"`。

两种格式都内置 GTK 4、GLib、Pango 和 Cairo。启动器优先使用系统 GTK 4.14 及以上版本。仅缺 GTK 时，优先让包内 GTK 和系统 GStreamer 共用兼容的系统 GLib。组合不可用时回退到包内运行库，无需设置 `LD_LIBRARY_PATH`。主机仍需 glibc ≥ 2.38、X11 和 Wayland 客户端库、Fontconfig、Vulkan 加载器及可用的图形会话。

动态背景使用系统 GStreamer。播放 MP4 需要 `qtdemux` 解封装插件和对应的视频解码器。可用 `gst-inspect-1.0 qtdemux` 检查插件。Ubuntu 由 `gstreamer1.0-plugins-good` 提供，Arch / CachyOS 由 `gst-plugins-good` 提供。

AppImage 挂载点内的 `usr/` 与 tar 包的 `oddward-<版本>/` 共用以下布局，AppImage 另带运行时许可。

```text
bin/oddward
lib/oddward/cnhelper.exe
lib/oddward/gtk/
share/applications/
share/icons/
share/licenses/
```

在仓库根目录以普通用户执行 `xvfb-run -a -s '-screen 0 1440x900x24' dbus-run-session -- bash scripts/verify-linux.sh "$version"` 可校验文件与实际窗口。需要 binutils、patchelf、Xvfb、xauth、xdotool、dbus-daemon、file 和 desktop-file-utils。脚本使用临时目录和内存账号后端，检查 ELF 依赖、glibc 版本要求、GLib 和 GIO 的导出符号及进程实际加载的库，依次验证 tar 包、AppImage 解包运行及可用时的 FUSE 挂载运行。

CI 在独立挂载和网络命名空间内离线测试四种场景。验包脚本的第二个参数指定预期环境。

- `system` 使用系统 GTK 和 GLib。
- `mixed` 屏蔽系统 GTK，检查包内 GTK 与系统 GLib 共用。
- `bundled-video` 同时屏蔽系统 GTK 和 GIO，检查包内 GLib 与系统 GStreamer 配合播放。
- `bundled` 进一步屏蔽 `libselinux.so.1`，检查无缓存视频时能否开窗。

前三组用 GStreamer 合成 MP4，经经典主题缓存加载并核实解码帧，需要 `gstreamer1.0-tools`、`gstreamer1.0-plugins-base`、`gstreamer1.0-plugins-good` 和 `gstreamer1.0-libav`。脚本使用独立的插件缓存，检查启动日志中的缺失符号错误，覆盖视频能播放但可选插件加载失败的情况。Ubuntu 测试工具使用单独的 GIO 和 libselinux 副本，启动 Oddward 前清除 `LD_LIBRARY_PATH`。游戏启动和登录另需实机验证。

### Linux 原生包

在构件目录校验 `sha256sum -c SHA256SUMS.txt` 后，按发行版任选一个包安装。原生包要求系统 GTK ≥ 4.6 和 Vulkan 加载器，安装后以普通用户运行 `oddward`。游戏和用户数据由用户管理，卸载程序包会移除启动器、助手、图标、桌面入口和随包文档。

| 发行版 | 安装或用新包升级 |
|---|---|
| Ubuntu / Debian | `sudo apt install ./oddward_*_amd64.deb` |
| Fedora | `sudo dnf install ./oddward-*-1.x86_64.rpm` |
| openSUSE | `sudo zypper install ./oddward-*-1.x86_64.rpm` |
| Arch / CachyOS | `sudo pacman -U ./oddward-bin/*.pkg.tar.zst` 或 `sudo pacman -U ./oddward/*.pkg.tar.zst` |

**Arch 配方**　`oddward-bin` 使用便携归档中的程序和助手，`oddward` 用 Go 1.27.3 和 jq 从源码归档编译。两者安装位置相同，只选其一。可从 Arch 构件对应目录中用普通用户执行 `makepkg -sif` 重新构建和安装。

本地验包需在仓库根目录执行下列命令。先用同一版本完成统一构建。Ubuntu 另需 git、makepkg、pacman-package-manager、fakeroot、zstd、libarchive-tools、rpm2cpio、cpio、file 和 desktop-file-utils，首次使用 pacman 可用 `sudo pacman -Dk` 初始化空数据库。

```bash
bash scripts/build-aur.sh "$version" --local
bash scripts/verify-linux-native.sh "$version"
```

`--local` 使用 Git HEAD 的源码和刚构建的 tar.gz。输出目录为 `artifacts/linux/<版本>/aur/{oddward,oddward-bin}/`。CI 在独立 X11 桌面用 `--window` 逐个启动解包后的程序，检查系统 GTK、助手路径、图标、桌面文件和许可证，并核对预编译二进制与便携版一致。

**准备 AUR 发布**　正式版源码标签、tar.gz 和校验清单公开后，在 Arch 上运行 `bash scripts/build-aur.sh X.Y.Z`。脚本下载对应归档和发行公告，按统一清单校验二进制包及公告，生成带上游 URL 和 SHA-256 的 `PKGBUILD` 及 `.SRCINFO`，再用 makepkg 构建。维护者审核后将每套配方的这两个文本文件分别同步到相应 AUR 仓库。

### 开发构建

仅编译二进制时，运行环境需自行提供 GTK 4.6 或更新版本。使用屏幕阅读器时需要 GTK 4.14 或更新版本。

```bash
export PATH=/path/to/go1.27.3/bin:$PATH
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o oddward-linux ./cmd/launcher
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H=windowsgui" -o cnhelper.exe ./cmd/cnhelper
```

Linux 运行时需要本机已有可用的 Proton（Steam `steamapps/common`、`compatibilitytools.d` 中的 Proton/DW-Proton，或在「启动器设置 → Proton」中手动选择）；Oddward 不自动下载或安装 Proton。程序自动创建默认 Prefix `$XDG_DATA_HOME/oddward/prefix/nte` 和默认游戏目录 `~/Games/NevernessToEverness`，无需手动创建目录。已有 Faugus 或 Prefix 内游戏仍按 `drive_c`/`dosdevices` 推断原 Prefix。

`cnhelper.exe` 是运行在 Proton 内的 Windows 登录助手，Linux 发行包必须随 Oddward 一起分发。启动器按以下顺序自动查找：`proton.json` 的 `helperPath`/`--helper`、启动器同目录、`lib/oddward/cnhelper.exe`、`libexec/oddward/cnhelper.exe`、`share/oddward/cnhelper.exe`、`$XDG_DATA_HOME/oddward/cnhelper.exe`。

开发构建只需把 `cnhelper.exe` 与 `oddward-linux` 放在同一目录。游戏目录可位于 Prefix 外，使用的 Bridge 指针写成 Wine `Z:\...` 路径；不要手动把 `GameLauncher.config` 改回 Linux 绝对路径。

Linux 默认目录：

- 游戏：`~/Games/NevernessToEverness`
- Prefix：`$XDG_DATA_HOME/oddward/prefix/nte`
- 配置：`$XDG_CONFIG_HOME/oddward`
- 数据：`$XDG_DATA_HOME/oddward`
- 缓存：`$XDG_CACHE_HOME/oddward/cache`

下载限速是全局预算（所有连接合计），0 表示不限；保存后当前任务会在约 1 秒内应用新限速。默认并行参数为 4 个文件 × 每文件 4 个连接。

## 统计与反馈

发行脚本 `scripts/build-release.ps1` 默认将公开接收地址 `https://api.oddward.org` 写入版本化启动器。自建发行包可通过 `-TelemetryURL` 指定其他 HTTPS 接收地址，或传入空字符串关闭接入。独立运行 `scripts/build-launcher.ps1` 时默认关闭接入，验证带问候弹窗和问题上报的构建需同时传入版本和地址。

```powershell
pwsh -File scripts/build-launcher.ps1 -Version 0.5.2-cloud.4 -TelemetryURL https://api.oddward.org
```

## 应用图标

原创品牌资源位于 `internal/branding`。PNG 用于原生窗口，单色 SVG/PNG 用于界面，ICO 包含 16–256 像素的九个尺寸，供 EXE、登录助手和安装器使用。

修改 ICO 后运行：

```powershell
pwsh -File scripts/update-icons.ps1
```

脚本固定使用 MIT 许可的 [`github.com/akavel/rsrc` `v0.10.2`](https://github.com/akavel/rsrc/tree/v0.10.2)，更新两个入口中的 `icon_windows_amd64.syso`。将源图与生成资源一同提交；普通 Go 构建会自动链接这些资源，无需额外安装生成器。此工具仅在图标更新时运行，不是运行时依赖。

## 常规检查

Windows 使用项目脚本运行全量检查。

```powershell
pwsh -File scripts/go.ps1 test -count=1 ./...
pwsh -File scripts/go.ps1 vet ./...
pwsh -File scripts/go.ps1 mod tidy -diff
```

Linux 使用 Go 1.27.3。无桌面环境也可以运行界面测试，中文按钮的像素断言需要中日韩字体。Ubuntu 可用 `sudo apt install libpangocairo-1.0-0 fonts-dejavu-core fonts-noto-cjk` 准备渲染环境。

```bash
export CGO_ENABLED=0 GOTOOLCHAIN=local GOFLAGS=-mod=readonly
go test -count=1 ./...
go vet ./...
go mod tidy -diff
```

窗口回归需要可交互的 Windows 桌面；CI 的无游戏构建不能替代真实游戏环境检查。

## 本地数据

开发构建运行时把结构化数据写进 `%LOCALAPPDATA%\Oddward\oddward.db`，账号目录、抽卡镜像、下载缓存等文件仍在同一目录下。`-data-dir` 可以把整套数据放到另一个目录，用于隔离验证：该目录会得到自己的数据库与迁移路径，与默认用户数据互不影响。

旧版本的 JSON 首次启动时自动导入，原文件保留为镜像；回退到旧版本后再次升级会先收敛这些镜像。想在没有旧数据的环境里演练迁移，把旧文件放进一个空的数据目录，再带 `-data-dir` 启动即可。数据库本身可以删掉重建：下次启动会把镜像文件重新导入，缓存类记录按磁盘文件重新收养；不要同时删除这些镜像文件。

## Windows 发行包

安装后的布局由启动桩和版本目录组成：

```text
Oddward/
  Oddward.exe
  app-X.Y.Z/
    .ready
    oddward-launcher.exe
    release-notes.md
    licenses/
```

安装器完成安装时写入 `.ready`，启动桩只接受带该标记的版本目录。

只准备安装器输入的暂存目录：

```powershell
pwsh -File scripts/build-release.ps1 -Version 0.1.0 -Unsigned -NoInstaller
```

此命令生成 `stage/`，不签名、不编译安装器，`publish/` 为空。暂存目录没有 `.ready`，其中的启动桩不能直接启动该版本；本地运行请使用前面的独立开发构建。

正式更新包要求 `internal/buildinfo.UpdatePublicKey` 已配置公钥，签名私钥通过 `ODDWARD_UPDATE_KEY` 提供。私钥不放入源码、构建输出或日志。密钥初始化脚本为 `scripts/new-update-key.ps1`，应仅由维护者在受控环境中运行并保留离线备份。

```powershell
pwsh -File scripts/build-release.ps1 -Version X.Y.Z
```

输出在 `artifacts/release/X.Y.Z/`。发行内容包含 GPL 许可证和第三方声明；发布二进制时还需提供对应源码。

## 全平台发版与演练

[Release 工作流](../.github/workflows/release.yml) 对新建的 `vX.Y.Z` 标签创建草稿，带预发行后缀的标签（如 `vX.Y.Z-rc.1`）自动标为预发布。维护者检查后手动发布。附注标签的正文作为签名清单的纯文本摘要，优先用 `docs/releases/vX.Y.Z.md` 作为发行页和各包内的 Markdown 公告。缺少该文档时使用摘要，缺少摘要时使用 `Oddward X.Y.Z`。

**官网与文档站**　将新封面放在 `docs/screenshots/oddward-vX.Y.Z-cover.png`，公告按 [v1.0.0 示例](releases/v1.0.0.md) 引用这张图并保留 `[@作者](https://www.pixiv.net/users/数字ID)` 署名。图片和署名齐全时，首页自动展示最近三张可用唱片封面。没有新图时沿用历史封面与原署名。

正式发布并设为 GitHub Latest 后，[Website 工作流](../.github/workflows/website.yml) 在 `main` 上重建两个站点。同步步骤检查 Windows 自更新 ZIP、安装器和四种 Linux 包。若 GitHub 缺包、上传未完成或来源地址不符，线上继续提供上次成功部署的版本。补齐后，在 Actions → Website → Run workflow 选择 `main` 重跑。

镜像上传使用仓库 Actions Secrets `ODDWARD_R2_ACCOUNT_ID`、`ODDWARD_R2_ACCESS_KEY_ID`、`ODDWARD_R2_SECRET_ACCESS_KEY`。后两项来自 Cloudflare R2 的 S3 凭据，权限限定为 `oddward-dl` 桶的 Object Read & Write。轮换后重跑 Website，检查同步日志和下载菜单。若单条线路失败，网站会按包选用通过校验的全球线路或 GitHub。恢复后重跑即可复用已上传的文件。分流和手动验收参数见[官网与文档站](architecture.md#官网与文档站)。

在 Actions → Release → Run workflow 选择提交所在分支，输入不带 `v` 的 `version`（演练可用 `0.0.0-rc.1`）和纯文本 `notes`。手动运行也执行正式签名、Windows 测试、Linux 打包和两套 AUR 本地构建及开窗验证，结果只存为 Actions 构件。下载保留 7 天的 `oddward-<版本>-signed`，解压后执行 `sha256sum -c SHA256SUMS.txt`。其中包含以下 10 个文件。

| 平台 | 文件 |
| --- | --- |
| Windows | `oddward-X.Y.Z-setup.exe`、`oddward-X.Y.Z-app.zip`、`update.json`、`update.json.sig` |
| Linux | `Oddward-X.Y.Z-x86_64.AppImage`、`oddward-X.Y.Z-linux-amd64.tar.gz`、`oddward_X.Y.Z_amd64.deb`、`oddward-X.Y.Z-1.x86_64.rpm` |
| 共用 | `release-notes.md`、覆盖其他九项的 `SHA256SUMS.txt` |

两个平台发行构建均写入版本号和 `https://api.oddward.org`。本地复现 Linux 发行配置时，先设置 `export ODDWARD_RELEASE=1` 和 `export ODDWARD_RELEASE_NOTES=/绝对路径/release-notes.md`，再按前文执行打包和 AUR 本地构建。普通 Linux CI 和本地开发包默认关闭版本检查及统计接入。

如需独立复核签名，在仓库根目录用 Go 1.27.3 执行 `go run ./tools/updatesign verify -version X.Y.Z -notes <纯文本摘要文件> -out <解压目录>`。演练使用 `release-inputs` 构件中的 `summary.txt`。该命令用内置公钥验签，校验 ZIP 摘要、每个文件和随包公告。

## 自更新

Windows 安装版先验证签名和逐文件哈希，再切换版本目录，启动失败时可回退。Linux 发行版验签后提示用户打开相应版本的发行页，按安装渠道手动升级。开发构建或缺少公钥时不会接受更新。

发布源为 [nerv-base/Oddward Releases](https://github.com/nerv-base/Oddward/releases)。验收时检查 Website 同步日志中 `oddward-X.Y.Z-app.zip` 的两条线路校验结果。分别访问 `https://dl.oddward.org/updates/latest.json?mirror=cn` 和 `?mirror=global`，核对响应中的 `manifest`、`signature` 解码后与发行附件的原文一致。清单缓存期为 120 秒。签名、下载失败或镜像尚未就绪时的回退顺序见[自更新](architecture.md#自更新)。
