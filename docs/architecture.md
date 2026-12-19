# 架构

本文描述当前产品代码。开发边界见 [AGENTS.md](../AGENTS.md)，命令与发行流程见[构建文档](building.md)。

## 入口与依赖

产品入口为 `cmd/launcher`。安装版由 `cmd/stub` 构建的 `Oddward.exe` 选择版本目录，再运行其中的 `oddward-launcher.exe`。

```text
cmd/launcher
  ├─ internal/launcher/system → 领域包
  ├─ internal/launcher        → UI、输入、副作用调度
  └─ internal/launcher/state  → 纯状态规则
```

依赖单向向下。`state` 不访问文件、网络、时钟、goroutine 或 UI 框架；`launcher` 通过最小接口使用系统能力；真实实现由 `system` 提供并在入口注入。

## 目录职责

| 目录 | 职责 |
|---|---|
| `cmd/launcher` | 命令行、素材、依赖注入、主窗口、隔离登录界面角色（`--cnlogin-ui`）与隔离游戏内活动叠加层角色（`--cnweb-ui`） |
| `cmd/stub` | 安装版按版本启动与回退 |
| `internal/branding` | 原创图标的 SVG、PNG、ICO 源资源及 Go 嵌入数据 |
| `internal/launcher/state` | Model、Event、Reduce、Present，以及抽卡页、签到页、游戏数据页、海特洛相册与游戏时长规则 |
| `internal/launcher` | MyGo 视图、Shell 和副作用调度 |
| `internal/launcher/system` | 登录、设置、网络、更新、档案、签到、海特洛相册、游戏时长等系统适配 |
| `internal/playtime` | 本地游戏时长统计：会话持久化、异常中断收敛、跨零点自然日拆分、趋势/热力图/月历聚合与 JSON/CSV 导出 |
| `internal/gallery` | 海特洛相册：照片与视频发现、纯 Go MP4 解析、收藏/相册/标签/搜索、增量扫描、监听、归档、崩溃恢复、自定义静态背景与分级缩略图缓存 |
| `internal/cnlogin` | 国服登录、加密账号库、游戏启动及 SDK 会话 |
| `internal/cnlogin/loginui/state` | 登录窗口与欢迎横幅的纯状态机（表单、校验、倒计时保留、键盘与重建恢复） |
| `internal/cnlogin/loginui/native` | 纯 Go + MyGo Native UI 登录窗口与欢迎横幅独立助手进程实现（`--cnlogin-ui`） |
| `internal/cnlogin/weboverlay` | 与隔离游戏内活动叠加层助手（`--cnweb-ui`）的有界帧协议、布局尺寸规则与来源校验 |
| `internal/cnlogin/weboverlay/native` | 基于 MyGo 内置 Windows Edge WebView2 的普通权限隔离活动叠加层进程与 `WebViewJavascriptBridge` 桥接 |
| `internal/checkin` | 逐日签到记录、自动开关及跨进程互斥 |
| `internal/overlaywin` | Windows 窗口与进程身份适配：PID＋创建时间校验、WinEvent 监听、DPI 上下文与 HWND 绑定 |
| `internal/game`、`gamelocate` | 只读安装检查与用户所选目录规范化 |
| `internal/gameres` | 游戏资源元数据解析、补丁图和分资源组下载计划 |
| `internal/voicepack` | 国服语音包纯逻辑：`resconfig.data` 解密与动态收集、路径安全校验、官方 `ManageResTag` 计划、`managerestagdelete.data` 解析与 `GameUserSettings.ini` 的 `AudioCulture` 精确读写 |
| `internal/process` | PID＋创建时间的进程身份及退出观察 |
| `internal/database` | SQLite 连接、事务、迁移、备份与旧数据镜像 |
| `internal/launchlog` | 启动器本地诊断日志：跨进程目录锁与无覆盖按日/体积轮转、Windows `FILE_FLAG_OPEN_REPARSE_POINT` 句柄打开、URL 查询串/Cookie 头/带引号与常见凭据字段脱敏、支持进程内安全清空 |
| `internal/launchsettings`、`netcfg` | 非秘密设置（`launch_settings` 表与 JSON 镜像）、代理及 GitHub 文件镜像 |
| `internal/news` | 官方公告、国服主页标语和版本名的读取与解析 |
| `internal/brandingcache` | 已验证国服 Logo、标语图片与元数据的独立缓存 |
| `internal/gacha` | 抽卡档案、统计、合并、导入导出 |
| `internal/bwiki` | BWIKI 弧盘名称/稀有度/图标的只读缓存 |
| `internal/pinyin` | 弧盘效果名的拼音索引（内嵌 Unihan 表） |
| `internal/gamemedia`、`imagecheck` | 图片来源限制、解码边界和缓存 |
| `internal/tajiduo` | 用户主动发起的账号关联、抽卡同步、签到、角色信息与游戏数据 |
| `internal/curtain` | 空幕（卡带与驱动块）评分的纯计算规则与异环工坊权重解析，不包含 I/O |
| `internal/selfupdate`、`buildinfo` | 签名更新、版本布局、构建版本及公钥 |

新增业务规则放在 `state`，新增副作用定义为 `Effect`，需要真实系统时在 `launcher` 定义接口、在 `system` 实现。领域能力放在对应的 `internal` 包中，不把文件、进程或网络操作放入视图。

## 主界面数据流

输入经 `Shell.Dispatch` 进入 reducer，产生新模型和副作用，并按脏域驱动 `internal/launcher/reactive.go` 中的 MyGo 1.0 保留式信号实现局部细粒度更新（空闲帧零视图重建）。后台工作携带 context 与任务 token，将结果写入有界 channel 并通过 `Context.Post` 合并唤醒 UI 线程再次分派事件。过期结果由 reducer 丢弃，后台不直接修改界面。

颜色和尺寸集中在 `internal/launcher/view.go` 顶部，页面与浮层转场动效集中在 `internal/launcher/transitions.go`（主导航页之间采用方向感知横向位移+淡入淡出、启动器设置采用纵向深景切换、子页共用持久化的全出血大气毛玻璃幕层避免叠暗与缓存抖动，设置分区列表具备滑动指示条与分区切换动效，相册画布/列表支持淡入切换，弹窗、浮层与侧滑面板均采用 MyGo 原生 Enter/Exit 动效；减少动态效果与系统设置下立即关闭动效，减少透明度与高对比度下立即回退不透明表面，空闲帧保持零重建），光学材质分层集中在 `internal/launcher/frost.go`（MyGo 原生 `glass.Glass` 棱镜液态玻璃浮岛与弹窗、吹制宝石质感启动主按钮、`glass.Blur` 全出血大气模糊幕层、单层轻盈晶体平面，以及分段计量表；减少透明度与高对比度下统一回退不透明表面）。窗口采用无左侧竖栏的全出血宽屏影院架构：顶部为天际三联悬浮岛（左上 Oddward 轨道徽标、居中图标+文字导航浮岛、右上「设置+窗口控制」胶囊），主页右下将游戏时长胶囊、实时体力胶囊、账号切换与启动核心聚合为一座启动控制台，左下为可折叠轻盈公告浮卡；子页统一采用无框中框的单层玻璃平面与 1px 细线排版（抽卡页三池单层账本、签到页左角色信息+右统一签到平面双栏、数据页角色概览+左侧细线名册+右侧探索资产单平面双栏、相册为 100% 边到边无上下黑边无限画布与轻盈悬浮玻璃工具条、设置页采用无框开放侧栏+右侧带实时主题微缩预览的工作区）。强调色使用 `s.tone()`，自动派生前景字 `s.onTone()`、深色玻璃高可读强调字 `s.toneText()` 及色散伴色 `accentCompanion()`。共享控件放在 `controls.go`。素材以 contain 方式呈现，不假设宽高比；无障碍标签、高对比度及减少动态效果应覆盖每个可交互页面。主页体力胶囊与便签内嵌官方「本性像素」「都市活力」图标，版权与来源见 `THIRD_PARTY_NOTICES.md`。

应用图标统一来自 `internal/branding`：主窗口与内置 MyGo 登录助手通过 MyGo `SetIcon` 设置任务栏图标，导航栏与登录卡片使用单色 SVG（`symbol.svg`）。两个 Go 入口链接已提交的 Windows/amd64 COFF 图标资源，安装器直接使用同一 ICO；修改 ICO 后用 `scripts/update-icons.ps1` 再生成 COFF。

## 国服登录

`internal/cnlogin/session` 编排配置加载、HTTP 登录、准入、身份投递和窗口生命周期。相关子包各自负责一项能力：

- `launch`：安装和 SDK 兼容性检查、单实例约束、启动环境、游戏进程身份。
- `sdkhost`：SDK 管道、宿主窗口和原生回调。
- `elevatedipc`、`broker`：受限宿主启动、私有 IPC、身份校验及请求转发。
- `laohu`、`bootcfg`、`cnproto`：登录客户端、配置解析和 SDK 消息编码。
- `accounts`：DPAPI、私有目录权限及账号保存事务。
- `loginui`：与独立登录 UI 助手（`oddward.exe --cnlogin-ui`）的有界帧通信。
- `loginui/state` 与 `loginui/native`：纯 Go + MyGo Native UI 登录窗口与欢迎横幅状态机、DirectComposition 渲染及 Win32 窗口生命周期控制。
- `weboverlay` 与 `weboverlay/native`：基于 MyGo 内置 Windows Edge WebView2 的隔离普通权限游戏内网页活动叠加层助手（`oddward.exe --cnweb-ui`），不引入任何新增第三方依赖。

登录预检先按官启程序和桥接 DLL 的完整 SHA-256 配对查[内置表](../internal/cnlogin/cnproto/profile.go)，命中时不请求版本清单。官启 `1.0.7.1216_2` 的桥接构建 `2.0.9.0.1870f4a` 与上一版使用相同的注册版本 `2.0.9.0`，不能只按版本号放行。

未命中时，[自动发现](../internal/cnlogin/launch/sdk_windows.go) 只接受官启目录下的标准桥接路径。对两个文件分别用禁止写入和删除共享的只读句柄执行 [Windows Authenticode 验签](../internal/cnlogin/launch/publisher_windows.go)，检查撤销状态并固定已验证签名链叶证书的公钥指纹，再以同一文件句柄重算 SHA-256。只读解析 AMD64 DLL 的 `.rdata`，要求唯一构建标记、独立完整构建串、独立注册版本相符，且注册版本已有内置协议支持；不加载 DLL。签名密钥轮换或协议变化须重新审查。

[清单核对](../internal/launcherfiles/sdk.go) 限定官方 HTTPS 源、版本目录和清单文件名，拒绝重定向，两个请求合计限时 10 秒。版本信息须一致，两个文件必须分别唯一命中同一清单的大小与 MD5。清单没有独立签名，MD5 仅用于确认配对，不代替发行方验签。任何一步失败均不新增兼容项。

仅在进程内按双 SHA-256 缓存成功结果，不落盘、不从 IPC 导入。受限宿主独立预检，`sdkhost` 只认内置配置或本进程验证过的完整配置。启动前重新核对桥接路径与文件指纹，绑定后仍逐次检查游戏进程身份和实际注册帧。HTTP 登录服务的 SDK 版本与桥接版本独立。可设置 `ODDWARD_SDK_CHECK_ROOT` 后运行 `pwsh -File scripts/go.ps1 test -count=1 ./internal/cnlogin/launch -run TestOfficialSDKDiscoveryReadOnly`，直接测试当前清单与本机组件的自动发现，不启动游戏或登录。

主 UI、登录 UI 助手（`--cnlogin-ui`）、游戏内活动叠加层助手（`--cnweb-ui`）、账号库和 HTTP 登录均为普通权限。`--cnlogin-ui` 与 `--cnweb-ui` 均在 `cmd/launcher` 最早阶段分流，拒绝多余参数及非管道标准流，不打开数据库、账号库或主界面。受限宿主只持有游戏与 SDK 会话，不接受任意命令、账号文件或任意进程操作。窗口嵌入仅作用于本次会话的登录窗口、欢迎横幅与活动叠加层，核对进程身份、窗口、隐藏状态与 DPI 后才完成绑定，并将 MyGo 无边框顶层装饰位（`WS_CAPTION|WS_SYSMENU|...`）随 `WS_POPUP` 一并清除；助手等待精确 `window_bound` 确认及原生关系检查后才显示。

登录层优先使用原生子窗口（MyGo `v1.0.0-beta.13` 已包含 PR #2248 上游 uncloak 修复，无需应用侧 uncloak workaround），移动由 Windows 随父窗口处理，缩放由 WinEvent 钩子与低频兜底同步。DPI 不匹配时由受限宿主自动回退为从属窗口。游戏主 HWND 销毁或切换时，助手记录已销毁父窗口避免竞态回绑，仅在内存中保留未提交表单、光标选区与滚动位置并在新游戏窗口出现后重建。

登录窗口同时支持短信验证码（配置项 `92`）与密码登录（手机号密码对应 `92`，老虎账号/邮箱密码对应 `0`，走 `POST /openApi/secureLogin`，凭据字段按渠道密钥后半段做 AES-128-ECB 加密）。密码仅在内存中使用并在提交后立即清空，绝不写入日志或账号库；保存账号时只保存脱敏标签与加密后的渠道会话凭据。遇到风控、实名、人脸验证或要求改用短信登录的响应时立即停止并提示用户使用短信登录或官方启动器。短信冷却以客户端为唯一状态源：有效请求开始即消费 60 秒，错误不返还，切页、切标签或重开不重置。界面刷新保留输入和选择状态。

游戏内网页活动、问卷、客服与合规协议请求（`op 0x77`、`op 0x10`、`op 0x27` 对话框 `5`，配合 `op 0x73` 角色上下文、`op 0xA5` 活动 SDK 初始化配置、`op 0x78` 窗口控制/`nativeToJs`、`op 0x8D`/`0x8E`/`0x8F` JS 双向回调、`op 0x90`/`0x91` 生命周期以及 `op 0x3EA` 管道读缓冲扩容，上限 4 MiB）由 `sdkhost` 解析并校验 `http`/`https` 链接后经 `broker` 转发回普通权限主进程。主进程按需拉起隔离的普通权限 `--cnweb-ui` 助手（复用 MyGo 内置 Windows Edge WebView2 控制器与无痕内存会话 `NewEphemeralSession`，经同一 `embed_overlay`/`bind_overlay` 通道挂载到游戏窗口上方，并按官方 `extraJson`/`typeJson`/`barStyle` 规则自动选择全客户区透明无边框视图或原生 MyGo 遮罩容器：暗色遮罩背景、居中卡片、35 px 顶栏含后退/前进/刷新/居中标题/外链/关闭、900 ms 延迟加载环及「加载失败~ / 重试 / 关闭页面」错误页，WebView2 子窗口直接贴合顶栏下方渲染且不向网页 DOM 注入工具条；问卷链接自动补齐 `uid`/`roleid`/`serverid` 与 `roleSign` 签名，客服页自动补齐鉴权参数）；助手通过 `mygo.Intercept` 仅放行单个 `WmBridge.Call` 入口（拦截全部 `mygo:window.*` 与非预期调用），禁用 DevTools、下载与设备权限，仅向初始活动同源或官方 HTTPS 域（`laohu.com` / `laohu.cn` / `wanmei.com` / `pwrd.com` / `perfectworld.com` / `wmupd.com` / `173.com`）暴露完整官方字段集的 `getDeviceInfo`/`getUserMes`（含 `serviceId`/`osType:"4"`/嵌套 `extendMap`）、本地 `custom.getLoginData` 与 `op 0x8D`/`0x8F` 双向桥接。若本机未安装 WebView2 Runtime、请求带真值 `deeplink` 或需外链打开（`safariOpen`/`OuterOpen`/`target="_blank"`），自动回退由普通权限主进程调用 `mygo.Shell.OpenExternal` 交系统默认浏览器打开并按序回发 `op 0x90`/`0x91` 解除 SDK 防重入锁。受限高权限宿主绝不直接打开浏览器，URL 与角色/会话 JSON 在内存使用后清零、退出登录即销毁无痕会话且绝不进日志。无 URL 的 `op 0x76`/`op 0x8A` 活动列表查表签名位于官方加壳二进制内部，继续按边界保持不支持。

主页选定的账号就是本次登录使用的账号。SDK 请求登录时，若公告已确认且已保存账号，会话直接用最近使用的账号完成校验、准入和身份投递，不再打开登录窗口；凭据失效、服务拒绝或需要官方环境时回退到账号列表窗口并显示原因，由用户决定下一步。首次公告确认后仍停留在账号列表，等用户自己点「登录」。

身份投递成功后显示欢迎横幅：会话换一个只带 `Banner` 的 `welcome` 快照给一个独立的助手进程（不占用登录窗口的通道），MyGo 横幅窗口同样优先使用原生子窗口（`embed_overlay`，DPI 不匹配时由受限宿主自动回退从属模式）并带 `WS_EX_LAYERED|WS_EX_TRANSPARENT|WS_EX_TOOLWINDOW|WS_EX_NOACTIVATE`，在游戏客户区顶部居中显示「<账号>，欢迎登录」，左侧是黑白的 Oddward 标记（矢量几何，取自 `internal/branding/symbol.svg`），淡入 220 ms、零重绘停留 2.4 s、淡出 380 ms 后自行退出；减少动态效果时跳过淡入淡出，只保留停留时间。横幅不获取焦点、不拦截鼠标、不进入任务栏，也不改变登录窗口的关闭计数。`welcome` 快照必须携带非空且不超过 256 字节的 `Banner`，其它屏幕不得携带；横幅启动失败不影响已经完成的身份投递。

身份投递获得原生 ACK，且账号保存或回滚结束后关闭登录窗口；自动登录没有打开窗口时直接结束本次 SDK 请求。SDK 会话仍可回答后续查询。管道断开代表观察丢失，不能当作游戏已退出；只有实际进程退出才结束宿主生命周期。

## 本地数据库

结构化业务数据统一存放在 `%LOCALAPPDATA%\Oddward\oddward.db`；用 `--data-dir` 指定数据目录时改为该目录下的 `oddward.db`，与默认库互不混用。数据库不放在游戏安装目录，也不随 `app-X.Y.Z` 版本目录删除。连接、事务、迁移、备份与完整性检查由 `internal/database` 提供，业务规则仍留在各领域包。

数据库开启 WAL、外键约束与 `synchronous=FULL`。每个进程只有一个写连接，写事务以 `BEGIN IMMEDIATE` 开始；读连接可以并发，`busy_timeout` 让偶发争用排队而不是直接失败。WAL 是库级设置，写进文件头；外键、超时与同步级别是每连接设置，读写两个池都会应用。迁移脚本内嵌在二进制中，按 `user_version` 顺序应用并记录校验和；升级前先写一份 `backups/` 快照，文件版本高于当前程序时明确拒绝启动。关闭连接时执行 WAL checkpoint。

表按领域划分，时间戳统一存 Unix 纳秒（零值存 NULL），抽卡记录时间存毫秒以对齐记录身份 `(角色, 卡池, 物品, 时间, 保底)`。图片、视频、游戏资源等大文件仍在文件系统中，数据库只保存索引、摘要与状态；路径与摘要校验仍在读取侧执行。

旧版本的 JSON 文件保留为镜像。`compat_mirrors` 按领域与路径逐文件记录本版写出的摘要；启动时只要有一个镜像的摘要与磁盘文件不符（或文件已消失），就说明旧版本运行过并改过数据，导入器先把文件内容收敛进数据库再继续，因此升级后回退旧版、再升级回来，旧版期间的修改不会丢失。

镜像的写入顺序是个别领域各自决定的，因为「数据库是新值、文件是旧值」和「文件是新值、数据库是旧值」都会让下一次启动读错方向：

- 设置、抽卡档案、签到记录在同一个事务里写文件与行。事务被拒绝时把刚写的文件恢复成上一份字节，所以一次报告为失败的写入不会在下次启动被当成旧版本的修改重新导入。
- 账号先提交数据库行和索引摘要，再发布镜像文件，最后发布索引。账号目录写锁覆盖镜像快照、数据库事务、镜像发布和启动导入，不跨网络请求持有。数据库和文件系统之间不是原子事务。
- 下载任务、安装记录、预下载记录先提交行、再发文件。导入器比较文件时间与行的 `updated_at`：文件比行旧说明是本版自己的发布失败，以行为准并把文件重写回去；文件比行新才是旧版本的修改，导入文件。账号的镜像目录整体由一个索引文件描述，索引摘要不符才算「别的版本动过文件」，否则同样按行重写文件。

删除同样按「文件集是权威集合」处理：旧版本删掉最后一个抽卡档案或最后一个账号后，目录仍在但集合为空，导入器据此删除对应行；只有整个目录消失时才保留行（此时没有可用的来源，也没有可写回的镜像）。缓存类镜像是可重建的，导入失败只记录错误并保留原文件；设置、账号、抽卡、签到、下载与安装这些用户数据域的导入失败会让启动器以非零状态退出，避免在尚未对账的行上继续写入。

## 数据与网络

塔吉多登录返回的访问令牌只留在进程内，从待关联会话传给已确认角色的会话。默认按本地一小时缓存上限、提前五分钟按需轮换，不假定服务端的真实有效期。并发访问共享同一次轮换；单个请求取消只结束自己的等待，轮换受关联生命周期和超时约束（纯刷新 20 秒，启用自动恢复时延长至 60 秒以覆盖换取与角色核对）。切号、解除关联、退出会立即取消旧会话对调用方的返回；但已经发出的令牌轮换（及已换取会话的自动恢复）在收到服务端新续期凭据后，仍会在有限宽限窗口内（切号脱钩至多 5 秒、退出收敛至多 3 秒）经事务内旧凭据 CAS 落库而不返回访问令牌，避免丢失已轮换凭据。默认关闭自动恢复与后台保活，续期被拒或无法持久化时提示手动重新关联。

「启动器设置 → 常规 → 塔吉多会话」提供两项按账号存放于 `app_meta`（不升数据库 Schema 版本、默认关闭、解除关联自动清理）的显式可选能力：

- **登录失效时自动恢复**：仅在续期凭据明确鉴权失效时单次复用当前同一已保存游戏账号的渠道凭据换取会话，严格核对用户中心 UID、老虎 UID 与只读角色列表中的既有绑定角色一致后，经 `RecoverTajiduo` 事务原子同步新的设备标识与续期凭据；绝不发短信、不自动改绑角色、不在非鉴权错误触发，遇人机验证、凭据被拒、身份/角色偏移或落盘失败立即停止并回退手动重新关联。
- **后台低频会话保活**：仅在启动器运行期间（含最小化到托盘）由 `TajiduoBackend` 维护至多一个低频后台协程，以 `account_tajiduo.updated_at` 与上次成功刷新时间为锚点默认每 12 小时刷新一次会话令牌，支持睡眠/休眠唤醒后的时钟跳变检测与短延迟稳定、网络错误有界指数退避（1 分钟起至 1 小时上限）、以及鉴权失效/人机验证/协议变化/身份偏移/存储失败的即时熔断与界面被动状态同步；与抽卡同步、每日签到和角色状态查询完全解耦，不注册系统计划任务。

同一账号目录的实例用独立刷新锁串行执行重读、轮换（或恢复）和持久化。写事务内重新核对附件身份、角色和旧续期凭据，检查更新行数；解除关联或其他实例已替换的附件不可被旧响应覆盖。

非秘密设置、账号索引、抽卡档案、签到记录、下载任务、安装记录与缓存索引都存在本地数据库；设置、账号、抽卡和签到同时保留旧版 JSON 镜像（见上）。账号及塔吉多续期凭据先经 DPAPI 包装并用 AES-256-GCM 加密再入库，主文件、WAL 与 `-shm` 都设置私有 ACL，路径逐级拒绝 symbolic link、junction 与 reparse point。验证码不持久化。塔吉多关联优先读取已保存的游戏渠道凭据换取用户中心会话，换取失败才走短信登录；两条路径共用同一续期凭据存储，不额外保存游戏令牌副本。删除账号会一并删除其关联凭据，解除塔吉多关联不删除本地抽卡档案。签到记录按「账号 + 角色 + 类型 + 日期」去重、按日期在 60 天后淘汰，同一天重新关联不会重复提交。

抽卡页只展示实际记录，名称不明时保留原始 ID，图标不可用时使用占位。塔吉多官方补充名称优先；官方没有收录的弧盘才读取 BWIKI 的公开名称、稀有度和图标，缓存 7 天、只保留这三项显示字段，刷新失败保留旧缓存。读取、导入和导出经系统适配完成，视图只使用档案类型与纯函数。

抽卡图标在界面进程内由四个有界 worker 加载，同一 ItemID 的重复请求合并为一次；解码和缩放离开窗口线程，窗口线程只把结果放进 Bitmap LRU 并刷新。档案加载完成后先按首屏可见行数为三个卡池预取图标，其余记录随滚动按需请求，切换角色或离开页面会取消尚未交付的请求。`internal/gamemedia` 的磁盘缓存命中已验证文件时直接返回旧图，条目不新鲜时先显示旧图再后台重新验证，访问时间合并成批量更新而不重写索引。解码后的缩略图按 ItemID 与解码边长存到 `cache/wish-thumbs`（30 天过期、约 24MB 淘汰目标），重启后直接读取像素；损坏、过期或尺寸不符的文件一律当作未命中，仍按原流程重新取值。

HTTP 使用统一网络设置。媒体下载限制来源、重定向、大小及像素数。从国服官方启动器公告页发现原版白色 Logo，从国服官网封面发现标语。显式指定的本地 Logo 优先，官方 Logo 读取失败时界面显示游戏名。官方 Logo 校验后独立原子缓存为 `logo.png`，启动时先显示缓存并在后台刷新，不等待标语和版本名读取完成；旧版本构建会忽略该文件。版本名只接受桌面公告数据中的《异环》命名版本公告，不根据日期猜测资源，也不切换 Global 或 Taiwan 来源。已验证的标语图片和元数据单独写入品牌缓存：元数据是 `branding_record` 一行，图片按内容摘要命名，行里的摘要必须与文件名一致，读取时不匹配就当作无效记录。遇到人机验证停止自动流程，由用户在官方客户端完成。

普通模式未指定本地背景时，[启动器媒体客户端](../internal/launchmedia/media.go) 先读取本地已验证的 `bg.mp4` 与封面，窗口立即应用封面并取强调色；封面优先使用 `poster-preview.jpg`（不超过 1920×1080 的 JPEG），缺失时回退全尺寸 `poster`。随后按国服官方启动器的 `Version.ini` 和 `AllFiles.xml` 异步刷新，仅在 ZIP 与文件的大小、校验和、文件类型通过检查后原子替换，并且只返回变化的资产。视频固定写入 `bg.mp4`，刷新后用 `OpenData` 从内存打开新播放器，再关闭旧播放器，避免 Media Foundation 持有文件句柄阻止覆盖；封面变化时同时生成预览。刷新失败时各自保留已有缓存。媒体获取由后台执行，窗口线程只应用结果与控制播放。指定本地背景参数时使用本地素材。

公告通过系统适配层读取。后台先送回数据库里上次的列表快照，再优先读取塔吉多官方资讯公开只读接口（`bbs-api.tajiduo.com`，`columnId=4` 官方资讯，无需登录凭据，按公告/活动/资讯分类返回条目、官方横幅及正文详情；失败时自动回退官方启动器页 `yh.wanmei.com/launcher/launcher_ob2.html` 与官网数据文件），全部失败时保留快照并提供重试。缓存按官方来源白名单校验，有独立的列表、封面和正文容量上限。封面按 URL 复用，正文在线读取失败时使用同一 URL 的本地副本。UI 线程每 6 秒推进首页推荐封面，鼠标停留、键盘聚焦、离开主页、打开弹窗或减少动态效果时暂停。

## 签到、游戏信息与游戏数据

主页切号会立即清空旧角色与关联状态，保存后通过界面事件重新读取签到、体力及抽卡关联。只有明确的只读操作在认证失效时按失败令牌清除缓存，取得不同令牌后最多重试一次。签到与绑角色不自动重放；签到明确被拒后仅尝试刷新会话，成功时提示手动重试。网络中断等不确定结果仍按待核实处理。同一实例的两项签到与状态核对按关联排队，其他实例仍受签到租约限制。

签到页复用同一条塔吉多关联，不新建登录层：关联、续期凭据与 `Session` 都来自抽卡页那套实现，`internal/tajiduo` 只增加签到与 `roleHome` 的协议函数。游戏签到按角色提交，社区签到按账号提交，两者各自读写记录、各自显示结果，一种成功不会被当成另一种成功。游戏侧的 `todaySign` 只有 `gameId`，不能证明某个角色今天签过：它只在写入之后用来消解「已签到」的分歧，不会代替该角色自己的记录。

`internal/checkin` 保存逐日记录与两个自动开关，位于本地数据库的 `checkin_records` 与 `checkin_auto` 表（镜像仍写在 `%LOCALAPPDATA%\Oddward\checkin`），只写账号 ID、角色 ID、日期、结果和一句说明。写入先记 `pending` 意图再发请求，因此“请求已发出但结果未知”可以跨重启识别：这种记录在刷新时向服务器核实，核实前既不显示为完成，也不会被自动重试。交给服务器的证据（`todaySign` 等状态）优先于本地推断；服务器称已签而状态未确认时记为待核实。

每日签到由界面上的开关逐个启用，默认关闭，只在启动器运行期间按天执行一次，不注册计划任务。唯一触发点是用户点击「启动游戏」。它与启动流程并行，签到状态刷新成功后才尝试提交。打开签到页、启动器空闲和演示模式都不会触发。账号 ID 随请求下传：过期页面或已切换账号的请求会被拒绝，不会用当前凭据替另一个账号签到。多个启动器实例通过记录目录上的独占锁互斥，抢不到锁的操作直接报忙。

游戏信息面板显示服务器返回的字段：本性像素、都市活力、每日活跃度、周本剩余，以及角色名、等级、鉴别等级等；其中两个已知不可靠字段按本地规则纠偏。塔吉多 `roleHome` 的都市活力是周一 05:00 周重置的懒回填字段，重置后到首次消耗前可能返回 `0` 或上周残留值；本地数据库 `role_home_history` 保存最近 64 次成功快照（仅账号/角色、时间、都市活力当前值与上限、活跃度及是否为纠偏值），`state.CorrectRoleStatus` 结合重置点、当日活跃度、重置前真实读数与本周是否已有真实正数判断：有真实 0 证据时保留 0，无证据的 0 或回显上周残留值时按上限显示并标注「周重置 · 按满显示」。`weekcopiesremainCnt` 缺失或为 null 时表示游戏存档尚未同步，界面显示「未同步」而不是 `0/3`；`areaProgress` 的 `progress` 允许超过 `total`（服务器会返回加成后的进度），视图仅钳制进度条比例。角色头像是按 `roleHome` 返回的头像 id 从官方社区 CDN 读取的公开图片，失败时回退到姓名首字。接口只提供当前值与上限，没有提供恢复时间、备用池、溢出资源或派遣数据；主页的本性像素卡片按 6 分钟/点计算下一点与回满时间，卡片右上角可手动刷新，备用体力不推算，轨外之境不展示。读取由用户主动刷新，失败时保留上次成功快照并标注失败原因，不在后台轮询。

「游戏数据」页复用同一条 `roleHome` 快照，增加角色收集、区域探索、房产与载具概览；并在角色收集中显示空幕评分。空幕评分需要另读 `/apihub/awapi/yh/characters` 的 `suit`（卡带 `core` 与驱动块 `pie`），权重来自异环工坊公开接口（运行时按需获取，缓存到本地数据库 `curtain_weight_cache`，不随仓库或发行包分发权重数据），纯计算位于 `internal/curtain`：核心件按 `(主词条权重×50 + 副词条权重/理论满权重×100)×品质`，驱动块按 `(副词条权重/理论满权重×面积×10)×品质`，总面积 35 格、满分 350，总评按 ACE≥280 / SSS≥260 / SS≥240 / S≥220 / A≥200 / B≥180 / C≥160 / D 分档；缺少装备或权重时显示「未装备」或「未评分」，不编造分数。角色收集里的角色头像按 `roleHome` 返回的角色 ID 复用 `internal/gamemedia` 图标缓存与有界异步解码管线加载官方方形头像，缺失或离线时回退到角色首字占位。点击角色条目直接切换到游戏数据页内的全画布竖版双栏角色详情视图（`state.CurtainDetailOpen`/`CurtainDetailClose` 仅记录当前角色 ID，顶部保留返回按钮与多角色切换，支持 Esc 返回及左右方向键切角，切页、打开其他浮层或刷新后角色不存在时自动退出）：左栏固定单层玻璃角色区顶部以 `internal/gamemedia` 的 `detail:` 键按 `/character/detail/<id>.png` 异步缓存加载官方透明角色详情立绘（离线回退角色方形头像），下方以 1px 细线分隔展示已装备弧盘 `fork`（`/character/fork/<id>.png`，含等级与混频阶数）与单列斑马纹战斗面板 `properties`；右栏单层玻璃空幕区顶部展示总分、评级及卡带/驱动块分项进度条，下方以统一 3 列 1px 细线网格首屏完整展示卡带主副词条与全部驱动块（有效词条高亮、悬停提示详细权重），并通过 `drive:` 键按 `/character/suit/drive/<id>.png` 异步缓存加载官方空幕装备图标（离线回退几何占位），窄窗下自动降列或堆叠为单列滚动视图；即使异环工坊权重暂不可用，只要读取到角色面板或弧盘仍可打开查看。进入页面或主页时读取一次，手动刷新才会再次读取。

## 海特洛相册

「海特洛相册」（`internal/gallery`、`internal/launcher/state/gallery.go`、`internal/launcher/system/gallery_backend.go`、`internal/launcher/gallery_*.go`）坚持 Local-first，完全离线运行，不发起网络请求、不依赖塔吉多登录、不注入游戏进程，也不修改、移动或删除游戏原始文件。

- **来源发现与隔离**：通过 `internal/gamelocate` 规范化后的安装目录只读探测 `Client/WindowsNoEditor/Selfie/<UID>/ScreenShots`（游戏拍照 PNG）与 `Client/WindowsNoEditor/Selfie/<UID>/FFMpeg`（游戏录像 MP4，含 `HT/Selfie/<UID>/...` 变体），同目录伴生缩略图 `*_KeyFrame.jpg` 不作为独立照片入库，仅配对为对应 MP4 的封面缩略图；通过 Windows Known Folder API（`SHGetKnownFolderPath`）探测 `Pictures/NevernessToEverness` 与 `Videos/NevernessToEverness`，并允许用户添加或移除自定义目录。无法确认归属的导出或自定义媒体保留 `uid = NULL`（界面标为「未知归属」），不猜测账号映射。所有路径逐级拒绝符号链接、junction 与 reparse point。
- **元数据、视频解析与组织**：结构化元数据与组织关系存在本地 SQLite（`gallery_settings`、`gallery_sources`、`gallery_assets`、`gallery_asset_locations`、`gallery_archive`、`gallery_favorites`、`gallery_albums`、`gallery_album_items`、`gallery_tags`、`gallery_asset_tags`），大文件留在文件系统。图片校验魔数、体积、边长与像素上限；MP4/MOV 使用纯 Go 偏移寻址解析 ISO BMFF（跳过 `mdat` 直接读取尾部 `moov`），验证容器并提取真实分辨率、时长与编解码器（如 `H.264`/`AAC`），单文件体积上限 2 GiB，不引入外部 FFmpeg。实机验证国服原始截图与录像均不含拍摄地点、角色或相框元数据，因此界面只展示真实文件与媒体属性，不编造字段。增量扫描通过 `(file_size, modified_at, file_identity)` 跳过未变化文件；仅当文件真实包含 EXIF 拍摄时间时写入 `captured_at`，未知时保持 `NULL`。支持收藏、自定义相册（创建/重命名/删除仅变更分组，绝不删文件）、多标签与多条件即时搜索；重建索引保留收藏、相册、标签和归档副本。
- **实时监听、归档与空间管理**：通过重叠 I/O 的 `ReadDirectoryChangesW` 监听目录创建、写入、重命名和删除事件，合并去抖并等待文件稳定后处理；监听溢出、休眠唤醒及切换游戏目录时取消旧任务并触发增量对账。自动归档开关默认关闭，开启后将游戏缓存的照片与视频原始字节通过同卷临时文件、校验和原子发布复制到内容寻址目录 `originals/<sha256[:2]>/<sha256>.<ext>`（默认位于 `<Pictures>\Oddward\Gallery`），视频伴生封面同步备份至 `posters/<sha256[:2]>/<sha256>.jpg`，绝不使用硬链接；不同画质与相框版本因哈希不同分别保留。磁盘空间不足时停止归档并保留源文件；启动时自动对账清理遗留临时文件、补录或收养孤立归档并标记丢失副本。界面明示归档照片容量、归档视频容量与目标卷剩余空间；单条与批量删除均需居中弹窗明确确认且只删除 Oddward 自己管理的归档副本，另提供只清理已消失且未归档条目、绝不删文件的「清理失效索引」。
- **自定义静态背景**：用户可在相册内将任意有效照片设为 Oddward 自定义静态背景，复用 `internal/imagecheck` 校验后原子复制为 `%LOCALAPPDATA%\Oddward\background\custom-static.<ext>`（独立于游戏缓存，缓存清理不影响背景），实时更新主页静态背景与强调色；可在「启动器设置 → 外观」一键恢复官方背景，命令行 `-background` / `-background-still` 仍保持最高优先级。
- **渲染与播放**：相册默认采用直角无缝紧贴的多尺度二维无限画廊画布（`internal/launcher/gallery_canvas.go`），在 `224×126` 精确 `16:9` 原子网格上结合收藏、视频、导出、标签/相册、归档等真实策划信号与确定性视觉节奏，以零空洞天际线算法无重叠装箱出 `3×3` 主视觉、`2×2` 重点、`1×2` 原生竖幅与 `1×1` 紧凑四档尺寸（全横幅档位均为精确 `16:9` 且大图按实际像素档位请求更高清缩略图），画布视口与边界零上下黑边、完全边到边平铺于窗口全区域，由轻盈悬浮 Liquid Glass 胶囊承载筛选与缩放控制并抑制主页背景播放条弹出，支持左键拖拽二维漫游（含阻尼惯性与小图库有限边界弹性回弹，不重复填充作品）、滚轮滚动（`Shift+滚轮` 横向）及 `Ctrl+滚轮` / 触控板双指以光标为锚点缩放，按行桶 O(visible) 裁剪渲染并可一键切换至按日期分组的 MyGo `ui.List` 虚拟化列表。缩略图解码由 4 个有界后台 worker 执行，磁盘缩略图缓存存于 `%LOCALAPPDATA%\Oddward\cache\gallery\thumbnails`（默认 256 MiB 预算），UI 线程 Bitmap LRU 受 64 MiB 字节预算约束并在离开页面时调用 `ReleasePixels`。统一查看器支持图片缩放/平移/1:1/剪贴板复制，以及基于 MyGo `ui/video`（Windows Media Foundation GPU 硬件解码）的原生视频播放、进度拖拽、静音与导出；切换作品、关闭查看器或离开页面时立即关闭播放器释放句柄，减少动态效果模式下打开视频默认暂停。设置、相册管理、标签编辑与删除确认均采用居中扁平化毛玻璃模态框，遵循启动器原生分隔线排版层级。

## 游戏时长统计

「游戏时长统计」（`internal/playtime`、`internal/launcher/state/playtime.go`、`internal/launcher/system/playtime_backend.go`、`internal/launcher/home_playtime.go`、`internal/launcher/playtime_dialog.go`）采用本地离线、单游戏整体累计模式，不区分账号，不引入任何网络请求、进程轮询或提权修改：

- **观测与落库**：复用 `NativeManagedBackend` 启动游戏后已通过受限宿主核验的 `(PID, CreationTime)` 与游戏版本元数据，在普通权限侧向 `oddward.db` 的 `playtime_sessions` 表（`0009_playtime.sql`，`UNIQUE(pid, creation_time)`，UTC Unix 纳秒时间戳）写入运行中会话，后台每 60 秒更新一次 `last_seen_at` 心跳；确认退出后闭合为 `completed` 或 `crashed`（附退出码），若启动器中途异常关闭或观察丢失，仅以最后一次真实确认的 `last_seen_at` 收敛为 `interrupted`（「记录中断」），不推算未观测时间。
- **统计与界面**：主页右下控制台遥测条显示紧凑液态玻璃时长胶囊（空闲展示累计时长，游戏运行时切为绿色实时计时），点击弹出概览浮卡（累计、今日/本周/本月、启动次数、上次游玩与近 7 天迷你柱状图），点「详细统计」打开居中液态玻璃统计面板（含「统计概览」：KPI 卡片、可切换近 7/30 天的每日趋势柱状图、可切换年度 53 周热力图与月度日历，跨零点会话自动按本地自然日拆分；以及「游玩记录」：会话明细、带二次确认的单条删除与原子写入的 JSON / UTF-8 BOM CSV 导出）。

## 游戏资源规划

未定位到游戏时，点击主页的「下载游戏」打开居中的「选择安装路径」窗口。首装默认选择极致（`PC_160_FHD`），也可选择高清（`PC_160_HD`）。选中空目录后生成安装计划，并显示下载量、磁盘空间和所需运行组件；切换画质时重新规划。「定位游戏」链接用于选择已有安装。定位有效安装后，主按钮显示「启动游戏」或已确认的「更新游戏」。主页的主操作与事件由 `state` 使用同一个下载状态投影；正式更新与预下载在规划完成后直接开始，空间不足时主按钮停在「空间不足」等用户换目录或清理，首装计划的确认仍在路径窗口里完成。

主页右下角只有胶囊本身：未开始任务且已是最新版本时显示「启动游戏」，有正式更新时显示「更新游戏」。空闲轮询优先读取 Oddward 的安装记录，尚未接管时读取官方补丁配置中的本机版本，与对应分支的官方正式版本比较。点击更新后按需轻量接管已有安装（仅核对官方清单元数据与文件大小，不强制在更新前重算整盘 MD5），随后直接进入更新规划；完整整盘校验留给游戏设置面板里的「校验游戏文件」按需触发。进度、暂停与继续都收进同一颗胶囊。检测到预下载时，胶囊左侧出现「预下载」chip（进行中显示百分比，可暂停或继续）；悬停底部胶囊展开紧凑毛玻璃详情卡（临时替换账号行位置，不影响直接悬停或点击账号行），展示当前阶段、实测进度条、下载/校验/重建/提交速率、剩余时间与「取消任务」（不可取消阶段自动隐藏）。预下载可用、已就绪、待核对、可应用或失败时，chip 分别给出对应动作。预下载暂存完成后仍继续按空闲间隔轮询正式版本；正式版发布后主按钮变为「更新游戏」，点击时优先核对已有预下载并自动完成补下载、重建与应用（进度收进主胶囊），若预下载已失效或存在早于预下载版本的正式热更则回退普通更新。不再有常驻下载面板，也没有单独的详情按钮。

胶囊右侧的齿轮打开单页「游戏」面板：安装目录、当前与可用版本、画质包切换、重新校验、打开安装文件夹以及**语音包管理**，预下载管理跳转到启动器设置。胶囊上方是账号行，列出下次登录会使用的已保存账号，可切换、重命名或删除。左侧栏齿轮打开独立的「启动器设置」，分为常规、外观、下载与网络、文件、关于：常规控制关闭窗口时最小化到托盘、启动时检查 Oddward 更新、更新后显示更新内容，以及按当前已关联账号单独保存的「塔吉多会话」选项（登录失效时自动恢复、后台低频保持塔吉多登录，均默认关闭）；外观控制背景动画、减少动态效果和强调色跟随主视觉；下载与网络只保留全局限速和代理/镜像，另列下载暂存目录、磁盘预算与任务维护（暂停、继续、取消、检查更新、预下载核对/应用/清理），并发、连接数与缓存上限已从界面和存储中移除，自动恢复与差分更新始终开启；文件页通过 `StorageBackend`（`internal/launcher/system/storage.go`）在后台统计 Oddward 自身配置与本地数据目录的真实磁盘占用，提供按类与一键安全缓存清理（背景媒体缓存、海特洛相册缩略图缓存、角色/物品图标与缩略图缓存、公告与更新缓存以及主进程经 `internal/launchlog` 写入 `%LOCALAPPDATA%\Oddward\logs` 的自动轮转脱敏运行日志，逐级拒绝符号链接与重解析点，绝不触碰数据库、已保存账号、抽卡与签到档案、自定义静态背景、相册归档副本或游戏安装目录），并显示设置与账号目录、本地数据与缓存目录、运行日志目录及游戏安装目录；关于页包含版本、检查更新和项目链接。关闭窗口默认隐藏到托盘，托盘菜单可恢复窗口或退出。网络表单切换分类时保留未保存的输入。开发者状态预览通过 F8 打开。

[资源规划器](../internal/gameres/plan.go) 接收已核对的国服配置、清单和本地状态，生成本体与受管理资源组的安装计划。首装、接管、更新和预下载读取 `NTELauncher/Config/Config.ini` 中的 `ResourceTags`、目录排除和文件名映射规则；配置不存在或旧版未声明资源组时，默认管理 `baseTag`、`MoviesTag` 和 `ManageResTag`，排除 `TagPatchPaks/*`，按游戏的 `notneed.data` 和 `managerestagdelete.data` 跳过已清理资源。差分按资源组版本匹配 `lastdiff` 的 `Section`。计划区分已安装且验证通过的文件、已验证缓存、完整下载和满足能力条件的差分链，并附带同卷空间预算和逐目标回退来源。

安装记录保存已处理的资源组版本与逐路径归属（迁移 `0010_install_tags.sql`，旧记录默认为无资源组）。空闲轮询比较本体版本和官方 `BaseVerson` 中的资源组版本，未接管时只读官方本地配置。本体同版但资源组缺失或落后时也提供「更新游戏」，不提前应用未来版本的预下载。规划时对尚未纳管的同名资源按大小及 MD5 核对后复用；需替换时仅允许已映射到选中资源组的目标随事务备份和回滚。手动校验和更新清理会重新读取玩家排除名单。常规更新沿用安装分支并跟随官方迁移；在游戏设置中主动切换画质时，改按目标分支规划，提交成功后再更改当前画质、清除原分支的更新提示。

[系统适配层](../internal/launcher/system/download_backend.go) 只访问配置的官方 CDN，读取分支头 `config.xml` 时附带 `?tValue=<tick>` 与 `no-cache` 头避免边缘缓存遮蔽热更，探测对象可用性时仅对当前更新实际可达的补丁边与缺失目标发起有界 `HEAD`，并使用已校验的投递清单生成范围下载任务。[下载引擎](../internal/gamedl/engine.go) 在同一个安装锁下按块持久化断点位图，使用 1 MiB 缓冲单遍同时校验分块与整文件 MD5 后发布缓存，并为每个已入库 blob 持久化 NTFS 句柄指纹（卷序列号、FileID、大小、mtime、单链接约束）与首尾 8 KiB 抽样摘要（`cache/stamps.json`）；后续规划、空间估算（`Remaining`）、续传启动、预下载核对与 `StageVerify` 优先命中指纹毫秒级放行，仅对缺失或失配指纹的 blob 回退有界并发（LPT 从大到小调度）全量 MD5。在分块下载中按 250 ms 节流上报实测网速（已落盘进度仍严格按已提交分块计）。[安装事务](../internal/gameinstall/txn.go) 在单次独占租约内复用调用方通过 `TrustedBlobs` 传入且在租约下复核实时 NTFS 句柄一致的已验缓存指纹，仅对未命中指纹的候选文件与待删除旧文件执行有界并发全量 MD5 校验；复用的未变化文件与待替换旧文件优先命中已持久化的 `verify.json` 指纹账本，缺失指纹时在普通更新路径（`AllowMetadataBaseline`）下通过安全句柄 `stat(size)` 放行，并在事务内通过 NTFS 文件句柄指纹账本防止提交中篡改。旧文件在提交完成前留在同卷备份用于崩溃回滚，发布 Oddward 安装记录并同步写出仅包含已验 MD5 文件的新版 `verify.json`（未全盘核验时诚实记录 `verifyCoverage="metadata"`）后立即清理当次备份与安装内已退休的未引用缓存 blob（外置共享缓存仍保留 14 天以便复用）；既有历史保留备份（`retained/`）在到期后同样支持在 `metadata` 覆盖度下安全验证并清理。若安装目录同时存在官方启动器的 `NTELauncher/UserData/Patcher/PatcherSDK/config.xml`，更新事务发布后再尽力同步官方元数据，逐文件原子替换，先写清单再写版本配置。同步内容包括 `tmp/ResList.xml`、`tmp/lastdiff.xml`（与 `listHash` / `diffHash` 一致的 `PatcherXML0` 远端清单缓存）、`ResList.xml`（`PatcherXML0` 封装）、`config.xml`（保留限速设置并写入 `<Compressed>` / `<Encrypt>` 标记）以及共存的 `NTELauncher/ResFilesM/1289/PatcherConfig/PatcherConfig.json` 和当前画质子目录（`fhd/` 或 `hd/`）中的分支配置，不改另一个画质子目录。首装发布运行组件后也会同步已有的分支配置，不凭空创建官启用户数据。将选中的资源组版本与实际文件分别写入 `<BaseVerson>` 和 `<BaseVersion>`；同分支更新保留与目标分支 tag 模式兼容的 `<BaseVerson>` / `<BaseVersion>` 与 `<Removed>`，跨分支切换（如 `PC_150` → `PC_160_FHD`）时清理旧分支遗留 tag 元数据，避免游戏内 `PatcherSDK` 误判版本回退或官方启动器将新版文件判为损坏而删除。更新规划经 `PlanTargets` 对已有指纹快速核对、对已变指纹单文件重算、对无指纹基线按安全 `stat(size)` 毫秒级选路，不写盘且不阻塞在整盘 MD5；普通更新规划同时会自动从已陈旧、已过期、无主或已被当前正式版本覆盖（预下载版本 ≤ 目标正式版本）的预下载缓存目录按同卷原子移动吸纳可复用的已验 blob（同时清理主缓存中对应对象的冗余半成品，并保留未来更高版本或事务中的预下载目录）；只读 `TrustedTargets` 与手动「校验游戏文件」（`VerifyInstallation`）仍做严格全量核验，跨清单版本时按 `(Path, MD5, Size, Mtime, FileID)` 复用未变化文件的既有指纹。

首次下载会写入游戏资源及两份引导配置。登录与启动还需要官方运行组件（登录器可执行文件、SDK 桥、渠道配置和 patcher 元数据），这些文件不由游戏资源清单提供。[运行组件包](../internal/launcherfiles/launcherfiles.go) 在资源校验后读取厂商公开的版本清单，按逐文件 ZIP 下载 10 个必需文件并校验大小与 MD5，先暂存在下载工作目录；安装提交成功后才发布到安装目录并写入 SDK 桥指针，因此提交前不会污染目标。仓库不打包任何官方二进制。启动预检随后要求这些文件、`Config.ini` 中的 OneAppId 以及兼容的官方登录 SDK。用户可为首装选择另一块本地卷暂存下载，规划分别检查暂存卷和安装卷容量。提交把已验证文件复制到目标卷，再按同卷事务发布。跨卷暂存路径随任务保存在本地，重启会重新校验路径和清单。

差分重建使用 HDIFF13 未压缩补丁：解码前检查旧文件大小并采用 256 KiB 段缓冲、1 MiB 源读前瞻与输出缓冲，边写边流式计算产物 MD5 并经 `PublishVerified` 原子发布已验产物并记录缓存指纹，省去解码前整文件重算；任何解码错误或产物 MD5 不匹配都会自动回退全量输入 MD5 核验以区分源损坏（`patch-source-mismatch`）与补丁损坏，并单文件回退完整下载。正式更新在重建后紧接的校验阶段复用本次已校验的差分目标结果，并借助缓存指纹避免重复全量重算。差分始终开启，不再提供用户开关；补丁不可用或产物校验失败时，按目标重新检查空间和完整资源来源，再通过原事务提交。预下载通过已观测的官方版本化配置路径（`<branch>/Version/Windows/version/<version>/config.xml` 与 `ResList.bin.zip`）查询并校验清单，支持独立暂存、空闲期持续轮询正式版本、按 `<ResConfig>` 跨分支迁移识别正式发布、点击「更新游戏」时自动核对/补下载/差分重建与事务提交（跨分支切换同步经事务更新 `Patch_Windows.json` 并在中断时回滚），提交完成后清理对应的预下载工作目录。在预下载、核对或补下载期间退出启动器时，启动扫描通过缓存指纹快速恢复未完成记录为 `PreloadPaused`（若全部文件已落盘则恢复为 `PreloadWaitingRelease`），保留所有已校验落盘的预下载资源，重开后点击「继续预下载」或正式发布后点击「更新游戏」均可直接复用并续传；启动扫描同样先释放滞留的预下载记录（只读扫描发现滞留时报告需要恢复而不是已清理），再优先恢复未完成的普通热更任务并保留盘上的预下载记录；续传前校验发现分支、版本或清单已陈旧的任务会标记为 `StateStale`，避免下次启动再次续传。

## 语音包下载与切换

「语音包管理」（`internal/voicepack`、`internal/launcher/state/voicepack.go`、`internal/launcher/system/voicepack_*.go`、`internal/launcher/voicepack_*.go`）作为独立领域能力管理《异环》国服四套语音包（中文 `zh`、日语 `ja`、英语 `en`、韩语 `ko`），不修改 `internal/gameres` 的默认 `ResourcePolicy` 及 Scene / `ManageResTag` 现有记账。

- **目录、清单与指纹缓存**：只读解密游戏目录内的 `Client/WindowsNoEditor/HT/Content/PatchPaks/resconfig.data`，按 `Sound*` 与资源前缀（`zh_`、`jp_`、`en_`、`kr_`）动态收集 `files.Windows` 并严格限定在 `TagPatchPaks/...` 下；所有文件必须全部命中官方 `ResList` 的 `ManageResTag`（优先校验本地 `PatcherSDK/ResList.xml`，缺失或不一致时通过官方 HTTPS 源拉取 `ResList.bin.zip`），同时索引顶层 `<Res>`（`SourceCAS`，保留 `Blocks`）与 `<Package><Pak><Entry>`（`SourcePakRange`，目标身份为条目自身 MD5/Size、源对象为容器 Pak 且 `Blocks` 置空），校验包条目范围并拒绝冲突重复路径。对账读取复用存放于 `app_meta`（`voicepack.stamps.<installKey>`，不升数据库 Schema）的 NTFS 句柄指纹缓存（卷序列号、FileID、大小、mtime、单链接约束及首尾各 4 KiB 抽样摘要）：未变化文件直接跳过整盘 MD5 放行，任意变更、替换、硬链接或损坏记录均自动回退完整 MD5；提交后复核与回滚删新文件始终执行完整 MD5 而不信任缓存，存在待恢复事务或锁被占用时也不写入指纹缓存。
- **下载、锁与可恢复提交**：复用 `internal/gamedl` 引擎（共享 `root/.oddward` 缓存与断点位图，支持容器 Pak 的 HTTP Range/206 按条目校验缓存，任务 `purpose = "voice-pack"`，与普通游戏更新的恢复扫描隔离）按需下载缺失/过期/损坏文件，逐文件校验大小和 MD5；下载前按防溢出的 `2*DownloadBytes + maxExistingReplace + largestDownload` 另加安全余量预检同卷可用空间。提交与切换前复用 `acquireDownloadMutation` 跨进程互斥锁与安装工作目录锁（固定 OS 线程持有互斥锁），确认 `HTGame.exe` 和官方启动器未运行，并检查 `PatchPaks/managerestagdelete.data` 未标记目标语言。待替换旧文件先备份至 `root/.oddward/voicepack-backups/<txnID>/` 并持久化记录，在替换目标文件前先把该条目标记为 `Applied=true` 写入 SQLite `voicepack_txns`（索引表为 `voicepack_installs`，迁移 `0011_voicepack.sql`），任意失败或下次持锁恢复均逆序回滚（已存在文件从备份恢复，新建文件仅在大小/MD5 匹配本次目标时删除）。`Load` 仅在存在未完成事务时非阻塞尝试获取双锁后恢复；任一锁被占用时只报告待恢复状态而不无锁写入。
- **安全切换与边界**：仅在目标语言文件全部校验通过且游戏关闭时修改用户级 `%LOCALAPPDATA%\HT\Saved\Config\Windows\GameUserSettings.ini` 中 `[/Script/HTGame.HTGameUserSettings]` 段的 `AudioCulture=` 行（保留 `Language=`、其余行原 Base64、换行风格与末尾换行状态），修改前备份至 Oddward 数据目录 `voicepack-backups/<txnID>/`，原子替换后重新解密核对，失败立即恢复备份。目录/设置无法解密、段或键异常、文件不完整、存在删除标记、游戏运行中或存在不可恢复事务时均失败关闭；第一版不提供删除语音包功能，也不写 `managerestagdelete.data`。

## 自更新

正式安装按版本目录存放文件。更新先验签、逐文件校验，再完成可恢复的版本切换；不会在未完成校验时覆盖旧版本。启动桩可在新版本启动失败后回退。数据库无法打开或升级失败时程序以非零状态退出且不写 `.healthy`，启动桩据此回退到上一个版本；回退期间的数据交换由镜像与导入器完成。

更新公告展示与验签严格解耦：`update.json` / `update.json.sig` 继续保持 Schema 1（`notes` 字段保持纯文本摘要以向后兼容旧版自更新弹窗），同时支持居中宽屏双栏（发现新版本）与单栏（升级后首次启动「最近更新内容」及「关于 → 更新日志」）原生 MyGo `ui/markdown` 渲染。公告文本优先通过 `internal/selfupdate.NotesClient` 按 `(from, to]` 区间从 GitHub Releases API 聚合多版本 Markdown，失败或限流时自动回退至走 `netcfg` 镜像的 `release-notes.md` Release 资产、版本目录内随包校验安装的 `release-notes.md` 以及已验签的 `update.json` 摘要；插画图片经仓库白名单 HTTPS、`netcfg` 与 `internal/imagecheck` 校验后缓存于 `%LOCALAPPDATA%\Oddward\cache\release-notes` 并以限高 `contain` 框呈现。升级后首次展示与开关状态写入既有 `app_meta` 表，不升数据库 Schema 版本以保持回退兼容。

开发构建或未配置更新公钥时禁用更新（仍可在关于页查看更新日志）。镜像仅影响下载地址，不跳过签名、哈希或路径检查。签名私钥不进入源码和构建输出。

## 依赖与许可

Go 模块固定在 `go.mod` / `go.sum`（其中 MyGo 固定到 `v1.0.0-beta.13`，包含保留式信号架构与 PR #2248 native child uncloak 修复）。当前主要依赖为 MyGo、purego、go-text/typesetting、golang.org/x 系列包，以及纯 Go 的 `modernc.org/sqlite`（静态链接 SQLite，不需要额外的 DLL 或运行库）。

版本、来源和完整声明统一维护在 [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md) 与 `licenses/`。新增依赖前需核对许可证；发行构建会携带这些声明。官方游戏 SDK 与媒体不纳入源码或发行包。

## 静态检查

仅在使用 `scripts/go.ps1 test -race` 时为 Windows 竞态检测开启 cgo，常规测试和发行构建保持纯 Go。

常规测试命令见 [CONTRIBUTING.md](../CONTRIBUTING.md)。结构调整或删除代码时，使用固定工具版本补充检查：

```powershell
pwsh -File scripts/go.ps1 run honnef.co/go/tools/cmd/staticcheck@v0.8.2 -checks=U1000,SA*,S1* ./...
pwsh -File scripts/go.ps1 run golang.org/x/tools/cmd/deadcode@v0.52.0 -test ./...
pwsh -File scripts/go.ps1 mod tidy
```

分析结果需要结合入口与测试用途判断；不要仅凭工具报告删除被其他入口使用的代码。
