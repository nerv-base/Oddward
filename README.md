<div align="center">

<img src="internal/branding/icon.svg" alt="Oddward 异象眼图标" width="88" height="88">

# Oddward

**《异环》国服官方渠道的免费开源第三方启动器**

[![Listed in Awesome NTE](https://raw.githubusercontent.com/zzstar101/awesome-nte/main/assets/badge-listed.svg)](https://github.com/zzstar101/awesome-nte)
[![Listed on Awesome MyGo](https://awesomemygo.dev/badge.svg)](https://awesomemygo.dev/apps/oddward)

[官网下载](https://oddward.org/) · [GitHub 发行版](https://github.com/nerv-base/Oddward/releases/latest) · [使用文档](https://docs.oddward.org/) · [开发指南](https://docs.oddward.org/#docs/build) · [问题反馈](https://github.com/nerv-base/Oddward/issues)

</div>

Oddward 支持 **Windows 和 Linux**。打开海特洛电台，选好这次要用的账号，看看本性像素几点回满。新版本开放预下载后，还可以提前重建游戏文件，开服少等一会儿。

[![海特洛电台主页，可切换角色封面、查看游玩时长与本性像素、选择游戏账号](https://oddward.org/station.png)](https://oddward.org/)

## 开始使用

可从[官网](https://oddward.org/)下载 Windows 和 Linux 包。官网和文档站的镜像链接按版本和平台统计下载发起次数，GitHub 发行附件和 Windows 自更新包另计。

| 系统 | 安装方式 | 更新启动器 |
| --- | --- | --- |
| Windows 10 / 11 x64 | 下载并运行 `oddward-<版本>-setup.exe` | 在启动器内检查并安装更新 |
| Linux x86_64 | 推荐 AppImage，另有 DEB、RPM 和 tar.gz。启动游戏前请[配置 Proton](#linux-原生支持) | 沿用原安装方式升级 |

**已有游戏**　退出游戏和官方启动器，点击 Oddward 主页的「定位游戏」，选择原安装目录。更新时会校验并复用匹配的文件。

**首次安装**　点击「下载游戏」，选好画质包（极致 FHD 或高清 HD），再选择一个空目录，确认所需空间后开始下载。

**登录与切号**　点击「启动游戏」，按提示登录。Windows 会请求 UAC 授权以启动游戏和登录组件。勾选「在此设备保存账号」后，下次可以直接在主页切换账号，本机最多保存 16 个。[添加与切换账号](https://docs.oddward.org/#docs/accounts/switch)

## 常用功能

| 功能 | 用法 |
| --- | --- |
| [海特洛电台](https://docs.oddward.org/#docs/radio) | 用左右方向键翻看角色封面，点心形收藏，在「外观」里设置每天轮换。 |
| [预下载与提前重建](https://docs.oddward.org/#docs/preload/rebuild) | 在「下载与网络 → 暂存目录」开启「提前准备游戏文件」。关闭游戏并留足临时空间，预下载时就能重建文件。 |
| [语音包](https://docs.oddward.org/#docs/voice) | 在「游戏设置 → 管理语音包」按需下载中、日、英、韩配音，切换后保留原来的界面和字幕语言。 |
| [迁移游戏](https://docs.oddward.org/#docs/trouble/move) | 在「游戏设置 → 迁移目录」选择新盘上的空目录。复制和校验完成后自动切换路径，原目录会保留。 |
| [海特洛相册](https://docs.oddward.org/#docs/gallery) | 按日期找回照片和录像，把喜欢的照片设为启动器背景。开启自动归档后，新作品会另存一份。 |
| [游玩时长](https://docs.oddward.org/#docs/time) | 用时段唱盘、月历和年度热力图回顾通过 Oddward 启动的游戏记录，支持导出 CSV 和 JSON。 |

### 关联塔吉多后

启动游戏、切换账号和统计时长都可以独立使用。要同步角色数据，请先保存游戏账号，再到「抽卡分析」里点「关联塔吉多」并选择角色。**关联会让手机上的塔吉多退出登录。** [关联与会话设置](https://docs.oddward.org/#docs/accounts/link)

- [抽卡分析](https://docs.oddward.org/#docs/wish)　点「更新记录」同步最近约半年的 S 级记录，按卡池查看每次出 S 用了多少抽。记录保存在本机，支持导入和导出 Oddward、NTEUID 两种格式。
- [角色档案](https://docs.oddward.org/#docs/data)　按属性筛选角色，对比空幕评分和装备词条，查看区域探索进度。
- [本性像素](https://docs.oddward.org/#docs/radio/note)　点主页便签查看预计回满时间，按账号设置提醒。
- [每日签到](https://docs.oddward.org/#docs/checkin)　游戏和社区可分别开启自动签到，默认关闭。开启后仅在点击「启动游戏」时触发，每项每天最多尝试一次。

## Linux 原生支持

Oddward 在 Linux 上原生运行。启动《异环》和随包提供的登录助手需要本机已安装的 Proton。

1. 使用 AppImage 时，在文件属性中允许执行，双击打开。缺少 FUSE 时可改用 tar.gz，解压后运行 `bin/oddward`。
2. 打开「启动器设置 → Proton」，检查自动检测到的版本，或手动选择已安装的 Proton。
3. 已有游戏可沿用原来的前缀（Prefix）。保存设置后，回主页定位或下载游戏。

[AppImage 与 tar.gz 运行要求](docs/building.md#便携包) · [DEB 与 RPM 安装](docs/building.md#linux-原生包) · [Proton 配置](https://docs.oddward.org/#docs/linux/proton) · [重启后账号消失](https://docs.oddward.org/#docs/linux/storage)

## 账号与隐私

- **密码登录**支持整行粘贴账号或密码，会去掉首尾换行并保留密码里的空格。遇到短信安全校验时，窗口会自动切换到「短信验证码」页并带入刚才输入的手机号。确认号码后点「发送验证码」，输入收到的验证码再登录。
- **账号凭据**在本机加密保存。Windows 使用 DPAPI 和 AES-256-GCM。Linux 通过系统密钥环或 Bitwarden 保护本地密钥，密钥服务不可用时只在当前会话保留账号。登录密码与短信验证码只在内存中使用。
- **隐私模式**可在「启动器设置 → 外观」开启。开启后会隐藏主页账号、遮盖角色身份，并静默桌面通知。
- **匿名使用统计**在首次安装或更新后的问候页默认勾选。确认保存后，启动器每天向 `api.oddward.org` 发送 UTC 日期、版本和每月轮换的随机安装标识。可随时在「启动器设置 → 关于 → 使用统计」关闭。[隐私与反馈](https://docs.oddward.org/#docs/privacy)

## 反馈与贡献

遇到问题可以先查[常见问题](https://docs.oddward.org/#docs/trouble)，也可以通过以下方式反馈。

- **启动器内上报**　在「关于 → 上报问题」里预览报告，选择是否附带诊断信息，再手动提交。
- **[GitHub Issues](https://github.com/nerv-base/Oddward/issues)**　请写明系统、Oddward 版本和复现步骤，隐去账号信息。原始日志请留在本机。

### 从源码构建

启动器使用 Go 和 [MyGo Native UI](https://github.com/egoist/mygo)。Windows 开发需要 **Go 1.27.3 x64** 和 **PowerShell 7**。在仓库根目录执行以下命令。

```powershell
pwsh -File scripts/go.ps1 mod download
pwsh -File scripts/build-launcher.ps1
```

开发版输出到 `artifacts/native-launcher/oddward.exe`。

[构建与发布](docs/building.md) · [Linux 构建](docs/building.md#linux-构建与运行) · [架构说明](docs/architecture.md) · [测试与界面预览](https://docs.oddward.org/#docs/testing) · [贡献指南](CONTRIBUTING.md)

<details>
<summary>本地运行官网与文档站</summary>

两个站点共用 [web/](web/) 下的 React 和 TypeScript 代码。除上述 Windows 环境外，还需要 Bun 1.4.5 和 Edge。以下命令从仓库根目录开始，读取最新正式版信息并生成演示截图。

```powershell
Set-Location web
bun install --frozen-lockfile --ignore-scripts
bun run sync
bun run typecheck
bun run render
bun run build
bun run test
bun run dev
```

本地预览 [首页](http://127.0.0.1:3000/) 和 [文档](http://127.0.0.1:3000/#docs/start)。正式版发布后，[Website 工作流](.github/workflows/website.yml) 自动同步版本号、下载链接和封面。

</details>

## 许可与致谢

Oddward 原创代码采用 [GPL-3.0-or-later](LICENSE)。分发构建产物时请保留许可证并提供对应源码。[第三方声明](THIRD_PARTY_NOTICES.md)

Oddward 独立于《异环》的开发、发行和运营方。游戏文件和官方登录 SDK 由官方渠道提供。游戏名称、商标及素材归各自权利人所有。

感谢 [Starward](https://github.com/Scighost/Starward) 提供项目灵感，Oddity 和 [Hi3Helper.Plugin.NTE](https://github.com/maxinglo/Hi3Helper.Plugin.NTE) 提供实现参考，以及 [MyGo](https://github.com/egoist/mygo) 提供原生 UI 框架。
