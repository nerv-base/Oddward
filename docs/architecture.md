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
| `cmd/cnhelper` | Wine prefix 内的薄 Windows helper：认证后持有 SDK host、启动并绑定固定游戏、转发 broker 消息 |
| `cmd/stub` | Windows 安装版按版本启动与回退，入口和启动错误提示测试仅在 Windows 目标下编译 |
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
| `internal/cnlogin/gameid`、`gameicon`、`desktopentry` | Linux 游戏窗口合成 app_id 常量、PE32/PE32+ 嵌入图标提取与用户级 XDG desktop/icon 原子安装 |
| `internal/checkin` | 逐日签到记录、自动开关及跨进程互斥 |
| `internal/overlaywin` | Windows 窗口与进程身份适配：PID＋创建时间校验、WinEvent 监听、DPI 上下文与 HWND 绑定 |
| `internal/game`、`gamelocate` | 只读安装检查与用户所选目录规范化；跨平台路径安全与本地卷校验（Windows 使用 Win32，Linux 使用 POSIX/`statfs`） |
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

`cmd/launcher` 在创建窗口前向 MyGo 注册 zh-Hans、zh-Hant、ja、ko、en。常规设置通过 `StationLanguage` 事件校验选择，Shell 执行 `ApplyLanguage` 并调用 MyGo 的 `SetLocale`。空值表示跟随系统，MyGo 持久化用户选择并触发界面和托盘菜单刷新。启动器用简体中文作为源文和缺失翻译的回退，其他四份字典嵌入 `internal/uitext/locales/`。`internal/uitext` 同时注册 MyGo 自带的简中、繁中和日语语言包，内置菜单、控件及无障碍角色名称随界面语言切换。MyGo 暂无韩语包，其内置文案在韩语界面下沿用英语。先翻译模板再格式化数值和外部内容。抽卡展示行缓存包含当前语言。角色和弧盘通过 `internal/uitext/game_names.go` 的编号索引关联到简中词典键，仅在渲染时翻译，原始档案、物品目录及导出内容保持原值。抽卡必须先命中原物品目录。装备套装、属性和探索区域按来源名称匹配。房产和载具分别传递塔吉多的 showId 和 showName，按类别优先匹配展示编号，再回退到来源名称。语音包投影保留缺失及待修复文件数，界面按当前语言格式化。旧签到奖励和系统提示仅解析已知格式，保留未识别内容。名称核对参考[异环工坊角色权重表](https://yh.zzzmap.com/api/open/game-character/weight-configs)和[1.6.6 多语名称](https://github.com/Waifus-Grace/NTE_Assets/tree/607f08361a48da93d3e7101b4a98cc1f624f2401/Localization)。花匣剧场和奇迹花车的多语名称暂用自译。独立登录窗口和网页活动窗口注册相同的语言列表，读取同一用户的 MyGo 语言设置，翻译登录告知、表单、活动窗口导航及加载提示。网页标题与正文保留来源语言。安装版引导程序在主程序启动前遇到错误时，按 Windows 首选界面语言显示提示。

输入经 `Shell.Dispatch` 进入 reducer，产生新模型和副作用，并按脏域驱动 `internal/launcher/reactive.go` 中的 MyGo 1.0 保留式信号实现局部细粒度更新（空闲帧零视图重建）。后台工作携带 context 与任务 token，将结果写入有界 channel 并通过 `Context.Post` 合并唤醒 UI 线程再次分派事件。过期结果由 reducer 丢弃，后台不直接修改界面。

主窗口由 cmd/launcher 注入 Windows 可见性检测和会话、电源通知。Shell 监听 MyGo 窗口隐藏与激活信号，有动态内容时每 750 毫秒复查一次。system 读取最小化、DWM 隐藏状态和窗口边界，按 Z 序逐个减去上层不透明窗口的矩形，排除自身弹窗和透明窗口。剩余区域超过 256 块时停止枚举，按窗口仍可见处理，限制单次检查的开销。最小化或隐藏时停止轮询。窗口完全不可见时暂停动态背景、公告轮播和界面计时，在窗口线程合并待刷新的区域。恢复时同步时钟、撤销期限和传输状态。后台下载与游戏进程监测独立运行。公告卡使用独立信号，轮播和图片加载只更新公告卡。控件复用只读过渡配置，便于 MyGo 按指针复用样式。

Windows 上的本地和缓存背景共用舞台的片尾监听。MyGo 的 Media Foundation 后端会同时收到引擎唤醒和定时取帧回调。播放器到达片尾后，窗口线程等待一个取帧周期（1/60 秒），让已排队的回调在停止状态下退出，再按当前播放器、可见性和动效设置决定是否重播。时长不超过一秒的短片在重播定位后的一秒内使用原生循环，避免反复定位延长 MyGo 的取帧窗口。播放器卸载时一并取消监听和延迟回调。Linux 的 GStreamer 由新帧唤醒，使用原生循环。

背景视频暂停后由窗口线程设置一次性计时器。10 秒内重新可见会取消释放，超过时限则关闭当前和预载播放器，保留海报、取色和视频来源。窗口恢复且当前页面、主题及动效设置允许播放时，后台只重读已缓存的视频，显式指定的本地视频按原路径重开。恢复过程复用已有的刷新结果，不额外请求清单。读取失败时显示海报。切换至相册静态背景或销毁窗口会取消待执行的释放和加载任务。

首页缺少 Logo 时的游戏名、电台分区标题与签到任务标题通过 MyGo 的 `TextBoxTrim` 和 `EdgeIdeographic` 按字框排版，避免系统字体的额外行距挤占正文。电台布局的按钮图标、资源仪表和游戏管理唱片在窗口宽度跨过 `stationCompactWidth` 时切换尺寸或显隐。按钮、开关、通知抽屉的边框及角色封面、头像底色直接订阅系统显示偏好。

颜色和尺寸集中在 internal/launcher/view.go 顶部，共享按钮和开关使用 controls.go 中的实色控件，圆弧和仪表由 frost.go 绘制。transitions.go 管理主导航、设置和浮层转场。首次停留在电台主页时，舞台被封面与侧栏完全遮挡，跳过底层绘制。离开主页时恢复底层以支持转场。GPU 就绪后，首页电台背景通过 MyGo 的 `Element.Cache` 复用合成结果，封面、旋转反光和尺寸变化由子节点触发重绘。黑胶反光使用同一扇形遮罩按角度叠加。首页装饰曲线用二次贝塞尔中点细分，抽卡趋势图的水平网格线也分段绘制，缩小路径遮罩的范围。station_motion.go 在 UI 线程记录封面切换和装备选择的时间，使用 MyGo 帧时钟驱动盘沿、反光、波形与选中弧段。反向切换从当前角度继续，迟到的封面只播放剩余入场时间。侧栏、卡池和设置的选中标记分别使用独立的 Transition.Match，点击目标固定，业务状态立即变更。启动按钮悬停只转半圈，公告唱片在移出时收回。电台主导航保持固定，正文按导航顺序纵向进退。角色档案与游戏管理二级内容共用 subpageArrival，只有层级变化才播放。居中弹窗与二次确认共用 dialogMotionAttrs，选择安装路径仅做中心缩放；高对比度或减少透明度时跳过弹窗面板渐变。控件在 controls.go 中统一处理按钮按压、图标悬停、开关滑块和输入框焦点。关闭时由 MyGo 保留退场画面，业务事件和焦点释放无需等待动画。电台子页使用深色不透明背景，经典黄色和主视觉取色模式在清晰的版本背景上增加深色遮罩。高对比度或减少透明度时，子页幕层切换为不透明主题底色。减少动态效果时关闭转场。主窗口左侧为 76 像素导航栏，右上角保留通知、更新和窗口控制。电台封面和角色详情通过 gamemedia 的 detail、drive 键加载，复用后台队列，单独限制最多缓存四张大图。主视觉取色和经典黄色使用原版首页。强调色使用 `s.tone()`，自动派生前景字 `s.onTone()`、深色背景上的强调字 `s.toneText()` 及辅助色 `accentCompanion()`。素材以 contain 方式呈现，不假设宽高比；无障碍标签、高对比度及减少动态效果应覆盖每个可交互页面。主页体力胶囊与便签内嵌官方「本性像素」「都市活力」图标，版权与来源见 `THIRD_PARTY_NOTICES.md`。

普通主进程通过 system.ClaimOpening 在本地 app_meta 中按启动器版本插入唯一记录，只有首次插入成功才启用 Shell.PlayOpening。无版本号的开发构建共用一条记录。手动跳过和无障碍自动跳过都计入首次打开。演示模式直接显示页面并保留首次机会。开场记录与遥测问候、更新说明的偏好分别存储。opening.go 使用 MyGo 帧时钟按绝对时间绘制波形、唱片和品牌标志，后台加载与首帧健康回执照常执行。点击或 Esc 可以跳过，减少动态效果、高对比度、减少透明度时直接交接。结束时优先处理待显示的更新说明，再挂载问候弹窗。

应用图标统一来自 `internal/branding`：主窗口与内置 MyGo 登录助手通过 MyGo `SetIcon` 设置任务栏图标，导航栏与登录卡片使用单色 SVG（`symbol.svg`）。两个 Go 入口链接已提交的 Windows/amd64 COFF 图标资源，安装器直接使用同一 ICO；修改 ICO 后用 `scripts/update-icons.ps1` 再生成 COFF。

state.Model.StationLayout 根据当前页面和外观选择正文与控件布局。主视觉取色与电台共用游戏数据、抽卡分析和每日签到的布局，页眉操作区位于窗口控制条下方。经典黄色使用原版布局。游戏数据页与签到页在电台布局中复用弧形资源仪表和周本剩余次数圆点。角色档案左侧展示立绘与属性，右侧展示装备唱盘、评分与所选装备的词条。无法排布的装备组合回退为可滚动的选择列表。抽卡页的卡池及记录选择保存在 WishState，切换档案或导入时复位。电台布局的趋势图按所选记录每 10 条分组，右侧记录每页 5 条。经典黄色与窄窗的卡池卡片展示各池最近至多 12 条本地记录，按时间正序绘制并沿用物品高亮。时长页的 24 小时分布由 internal/playtime.Aggregate 在加载快照时计算，按本地时区和有效会话时长分配，年度热力图仍按所选年份显示。

电台偏好由 launchsettings.LoadRadio 和 SaveRadio 在数据目录读写 radio.json。单写入者串行替换文件并保留未知字段，退出等待已接收的写入。首次通过旧设置镜像识别经典黄色。窗口收起按当前启动请求记录，手动操作会放弃自动恢复。通知只收集固定状态标题，桌面通知及使用统计均需单独开启。

隐私模式在展示副本中遮盖角色身份，保留业务操作所需的真实标识。通知设置按本地账号散列存储本性像素阈值、最近采样时间与是否低于阈值。只有角色匹配的新同步读数可以触发越线提醒。解除关联清除对应提醒。手动连通性检测通过当前网络传输层并发发送四个无凭据的 HTTPS HEAD 请求，禁止跟随重定向。

## 统计与反馈

入口将启动器的网络配置传给 system.NewTelemetry。发行构建默认将 `https://api.oddward.org` 写入 buildinfo.TelemetryURL，使用统计和问题报告分别提交到 `/v1/active` 和 `/v1/reports`。客户端要求 HTTPS 和有效版本，禁止重定向。发行构建配置见[统计与反馈](building.md#统计与反馈)。接收端和管理后台独立维护。

首次安装或版本变化时，state.WelcomePrompt 保存预勾选草稿。问候弹窗等待其他启动弹窗结束。确认后统计选项和版本一起写入 radio.json，写入成功才调度统计。拒绝和 Esc 关闭统计，保存失败时可重试。参与统计的客户端在启动和 UTC 日界触发，按月更换 128 位随机标识，按日确认去重。关闭取消调度并清理本机标识。

手动问题报告与统计开关独立。打开预览时固定报告编号、版本、类别、系统构建号、近期状态和日志快照。用户可填写描述或移除诊断和日志。日志只在内存中缓存白名单事件和错误分类，预览取本次运行近 10 分钟最多 500 行。主线程异常只在本地记录项目函数名供 7 天内的后续预览使用。提交前再次检查字段格式和报文大小，失败重试沿用同一编号和内容。

## 手动关闭游戏

主页仅在当前启动会话提供关闭能力时显示「关闭游戏」。进程扫描只提供运行状态。按钮和确认事件都携带启动请求编号，确认后由 Shell 在后台调用本次会话的 `CloseGame`，关闭期间保持 `ManagedRunning` 和启动锁。等待窗口退出 5 秒后，仍未观察到退出才再次核验并请求强制结束。身份失配停用关闭操作，权限不足或超时提示原因并继续观察。

Windows 的直接启动和受限宿主、Proton 内的 `cnhelper` 共用 `launch.Game`。宿主通过 `started` 声明关闭能力，`closegame` 请求只能匹配本连接已绑定的游戏。每次操作都用保留的进程句柄复核 PID 和创建时间，向核对过的主窗口投递 `WM_CLOSE`。宿主独立检查宽限期，超时后在取得终止权限的同一句柄上复核并结束。Linux 额外检查本次 Proton 组长 PID、进程组、启动时刻、CompatData 目录以及握手时的前缀目录和 C 盘映射身份。组长退出或目录被替换时停止操作。关闭请求只走已认证的助手连接，保留共享 Wine 服务和进程组内其他进程。

真实退出由原有 `Wait` 路径确认。宿主在发出 `exited` 前关闭 SDK host 并释放游戏锁。会话停止登录助手、结算一次时长，完成清理后再通知主页。IPC 断开仍按观察丢失处理并保留启动锁。关闭启动器只停止观察。

## 国服登录

`internal/cnlogin/session` 编排配置加载、HTTP 登录、准入、身份投递和窗口生命周期。登录状态机与平台实现分离：`Host`、`Game`、`UI`、`Accounts` 接口位于平台无关核心，Windows 装配集中在 `plan_windows.go` 与 `wiring_windows.go`，核心流程的 fake 测试可在非 Windows 平台直接运行。相关子包各自负责一项能力：

- `launch`：安装和 SDK 兼容性检查、单实例约束、启动环境、游戏进程身份；Linux 还提供 Proton/Wine 前缀推断、解析以及新安装目录必须位于可用前缀 `drive_c`/`pfx/drive_c` 内的校验（校验能力已提供，下载流程尚未强制调用）。
- `sdkhost`：SDK 管道、宿主窗口和原生回调。
- `elevatedipc`、`broker`：受限宿主启动、私有 IPC、身份校验及请求转发。`broker` 的协议、客户端和 `EventKind` 与平台无关，Windows 侧保留 `elevatedipc` 装配和 overlay 绑定，helper 复用同一个 `serve` 与消息定义。
- `helperipc`：Linux 启动器与 `cmd/cnhelper` 之间的 loopback 一次性 token 双向挑战握手；只负责认证并把流交给 broker，不提供帧加密、心跳或重连。
- `runner`：Linux 侧通过 Proton 启动 `cmd/cnhelper`，负责 runner 路径与进程组生命周期；helper 路径与游戏根、Bridge 指针共用同一 `winepath` dosdevices 映射解析（重映射 `Z:` 时按实际目标），不关闭 prefix 的 wineserver。
- `laohu`、`bootcfg`、`cnproto`：登录客户端、配置解析和 SDK 消息编码。
- `accounts`：Windows DPAPI、Linux Secret Service/Bitwarden 主密钥保护、私有目录权限及账号保存事务。
- `loginui`：与独立登录 UI 助手（`oddward.exe --cnlogin-ui`）的有界帧通信。
- `loginui/state` 与 `loginui/native`：纯 Go + MyGo Native UI 登录窗口与欢迎横幅状态机、DirectComposition 渲染及 Win32 窗口生命周期控制。
- `weboverlay` 与 `weboverlay/native`：基于 MyGo 内置 Windows Edge WebView2 的隔离普通权限游戏内网页活动叠加层助手（`oddward.exe --cnweb-ui`），不引入任何新增第三方依赖。

helper IPC 由 Linux 侧 `helperipc.Listen` 绑定 `127.0.0.1:0` 并生成每会话 32 字节随机 token，endpoint 和 token 只通过专用环境变量 `ODDWARD_CNHELPER_ENDPOINT` / `ODDWARD_CNHELPER_TOKEN` 交给 runner 启动的 helper，不进入 argv、日志或持久化文件；helper 在连接前读取并立即从自身环境移除，随后启动游戏时不继承。TCP loopback 无法使用 `SO_PEERCRED`，因此不校验对端 UID，同 UID 进程视为可信边界；双方用基于 token 的 HMAC 挑战响应互相确认，认证成功后首个连接独占会话并关闭监听和其他待认证连接，token 随即清零，整体启动超时/取消同样清理。握手有 5 秒单连接超时、整个启动总超时、并发握手上限和固定预认证读取上限；单条连接失败只关闭该连接，不影响合法 helper。首版不提供心跳、重连和额外帧加密。helper 的 `start.root` 使用 Wine 内 Windows 路径语义，helper 自行校验安装和内置 profile 后才启动固定游戏；helper 不启用窗口嵌入。IPC 断开不等于游戏退出：游戏启动后断开只清理连接和挂起请求，helper 保留 SDK host 直到真实游戏退出。broker 将启动失败映射为有限错误码并回传已知 launch sentinel，不传输原始路径或错误文本。启动请求已发出但尚未收到 `started` 时断连按结果未知（`ErrUnobserved`）处理：启动器只关闭 IPC，不终止可能已启动游戏的 helper；只有请求确定未发出或 helper 明确拒绝时才终止 helper 进程。Linux 启动前按所选前缀的 `drive_c`/`pfx/drive_c` 与 `dosdevices/<盘符>:` 实际映射校验 Windows 游戏根：C 盘与 Z 盘（含重映射到子目录的 `pfx/dosdevices/z:`）均按实际目标解析，游戏根、helper 参数、Bridge 指针和画质切换预检共用同一映射实现；尚未创建的默认 Prefix 视为首次初始化并允许默认映射回退，已有但损坏的 dosdevices 映射与映射外路径 fail closed；自定义 Proton 环境（设置或 `--proton-env`）拒绝 `STEAM_COMPAT_DATA_PATH`、`STEAM_COMPAT_CLIENT_INSTALL_PATH`、`PROTON_USE_WINED3D`、`PYTHONHOME`、`PYTHONPATH`、`SteamAppId` 与 `ODDWARD_CNHELPER_*` 等保留变量。Linux Proton 启动始终注入 `SteamAppId=oddward_nte`，使 DW-Proton winewayland 生成窗口 app_id/StartupWMClass `steam_app_oddward_nte`；helper 启动前尽力从游戏或启动器 PE 资源提取嵌入图标，并以原子替换写入用户级 `$XDG_DATA_HOME`（或 `$HOME/.local/share`）下的 `applications/oddward-nte.desktop` 与 `icons/hicolor/<size>/apps/oddward-nte.png`，只管理这两个 Oddward 文件，提取或写入失败不阻止启动。启动前按当前布局校验官方 PatcherConfig 并生成完整五个 `_PATCHER_*` 路径环境变量；配置缺失或损坏时 fail closed 阻止启动，不再静默退回 legacy 两变量模式。helper 持有启动锁后、启动进程前以拒绝符号链接/重解析点逃逸的安全方式创建缺失的 Patcher 运行目录（`UserData`、对应布局的 `PatcherSDK` 与日志目录），不要求这些运行时目录预先存在。

Linux 由 `cmd/launcher` 的 `main_linux.go` 提供主界面入口：可定位已有游戏根目录、选择已有 Proton/前缀/helper，接入共享下载后端、下载设置、网络设置、游戏管理、游戏时长、持久化账号下的塔吉多/签到、首次打开记录、语言切换、诊断日志与匿名统计，并在主界面触发 Proton 启动与原生登录。默认游戏目录为 `~/Games/NevernessToEverness`，默认 Prefix 为 `$XDG_DATA_HOME/oddward/prefix/nte`；游戏目录和 Prefix 分离，迁移目标只要求是本地安全空目录，不再要求位于 Prefix 内（已有 Prefix 内/Faugus 安装仍可推断沿用）。下载阶段若游戏根目录不在 Prefix 内，Windows 根路径通过 Wine `Z:` 映射；`GameLauncher.config` 的 Bridge 指针在 Linux 按所选 Prefix 的实际盘符映射写入（未创建 Prefix 默认 `Z:`，重映射 Z 时写实际盘符/路径），Windows 保持本机路径，Linux 检查端使用同一映射解析并兼容旧版主机路径。默认安装路径通过 `DownloadState.DefaultInstallRoot` 预填并自动规划，`~/Games` 等缺失父目录以 `0700` 安全创建；`downloadFree` 对尚不存在的叶子路径向上取最近存在的父目录查询空间。下载进行中保存限速会在下一轮进程检查时更新正在运行的普通下载或预下载引擎。启动与下载提交共享按安装目录隔离的 mutation 锁：直接对规范化安装根目录本身 `flock`，锁对象是安装目录 inode，完全不依赖 `HOME`、`XDG_STATE_HOME`、`XDG_RUNTIME_DIR`、`TMPDIR` 等进程环境；启动保护由不依赖下载后端可用性的 `LaunchGuard` 执行，数据库或旧记录导入不可用时 fail closed 阻止启动，同时账号仍可回退进程内内存会话。启动前检查事务恢复状态并暂停预下载；安装事务在修改安装前将事务 ID 写入 `.oddward/active-transaction`。当前数据目录找不到对应日志时阻止启动和继续提交，原事务完成发布或回滚后清除标记。首装在同一事务内移入运行组件、重写桥接指针、同步官方配置并通过启动预检后才发布安装记录。Linux 事务在修改安装前持久化日志目录项，并在发布 SQLite `ready` 记录前同步备份目录与放置目标父目录；官方元数据快照持久化在事务工作目录并写入日志，恢复按实际安装记录是否已发布决定保留新元数据或恢复旧快照，回滚同步按回滚后实际存在的目录树计算且重复恢复幂等。`cnhelper.exe` 不运行时下载，Linux 启动器依次从显式配置、可执行文件同目录、`../lib/oddward`、`../libexec/oddward`、`../share/oddward` 与 XDG 数据目录自动定位，发行包必须随 Oddward 分发 helper。Linux 启动器提供 StatusNotifierItem 托盘（由 MyGo 直接经 D-Bus 导出，不依赖额外库）：托盘菜单包含「启动游戏」「显示主界面」「退出 Oddward」，左键激活显示并聚焦主窗口，语言切换刷新菜单；支持 KDE Plasma、GNOME AppIndicator 扩展、waybar、quickshell 等带 `org.kde.StatusNotifierWatcher` 的宿主，裸 niri 等无托盘宿主时不会显示图标。关闭窗口在 `CloseToTray` 开启且 Watcher 的 `IsStatusNotifierHostRegistered` 为真时隐藏到托盘。后台监听服务名称变化，每两秒复查面板注册状态，面板消失时在 UI 线程恢复隐藏的主窗口，托盘「退出」或关闭该设置后走正常退出/未完成任务确认流程；无托盘宿主时关闭窗口回退为正常退出，避免隐藏后无法恢复。Linux 启动器设置页提供仅 Linux 显示的「Proton」分类：管理本机已有 Proton 路径、前缀、Windows 游戏路径、Helper 路径以及 LLauncher 风格的 Wayland、SDL、Gamescope、GameMode、MangoHud、DXVK Async、FSYNC/ESYNC、PRIME、DLSS、Vulkan Reflex、Canonical Hole 与自定义环境变量设置；不提供 Proton 下载或安装。配置保存到 `$XDG_CONFIG_HOME/oddward/proton.json`（私有目录、`0600`、原子替换），命令行与环境变量在启动时覆盖文件；保存后立即更新下一次启动配置。`--wrapper` 与可重复的 `--wrapper-arg` 在不经 shell 的前提下把 gamescope、MangoHud 等命令前缀放在 Proton 之前，`--proton-env KEY=VALUE`（可重复）透传额外环境变量（例如 OptiScaler 所需的 `WINEDLLOVERRIDES` 或 DW-Proton 选项）；`--proton-env` 拒绝保留的 `ODDWARD_CNHELPER_*` 变量，界面不下载或安装 Proton。`runner.DiscoverProton` 在常见 Steam 目录及 `compatibilitytools.d` 中优先选择 DW-Proton，手动配置优先。

Linux Wayland 下，`internal/desktopactivation` 在当前 Oddward 窗口仍聚焦时通过 GDK launch context 向合成器申请一次性 XDG activation token；交互式登录窗口每次启动前重新申请，启动游戏开始时另在启动器仍聚焦时预保留首次登录窗口的 token，以覆盖游戏全屏并夺走焦点后才弹出登录窗口的情况。token 只通过子进程环境变量 `XDG_ACTIVATION_TOKEN` 传给隔离窗口助手并由 GTK 消费，不进入 argv、日志或磁盘；没有有效授权时不抢占其他应用的焦点，欢迎横幅始终不激活，X11 路径不变。Bitwarden 主密码窗口在触发时即时申请 token。

账号存储在后台完成初始化与切换。空内存库直接切换，已有账号的迁移由账号目录锁串行化，数据库提交失败时恢复关联镜像。登录流程开始检查告知时若还在使用内存库，本次运行固定使用该库，迟到的初始化结果不能将临时账号转为持久化账号。账号后端可用性探测在窗口创建后异步执行（有界超时、可取消），保存新选择会使进行中的旧探测失效，迟到的探测结果不会覆盖已保存的 Stored/Effective；Bitwarden 非交互命令带默认超时。Linux 账号默认按 `--account-backend auto`（或环境变量 `ODDWARD_ACCOUNT_BACKEND`）选择主密钥保护：优先 Secret Service（GNOME Keyring 原生支持，KDE 经 `org.kde.secretservicecompat` 覆盖），其次本机 `bw` CLI 的 Bitwarden；二者可用时生成随机 32 字节 Oddward 主密钥，账号记录仍以 AES-256-GCM 加密保存到 `$XDG_DATA_HOME/oddward` 下的本地 SQLite 数据库与账号目录。Bitwarden 采用单个 `Oddward Accounts Master Key` 安全笔记，复用已有 `BW_SESSION`；锁定或无会话时通过同可执行文件的 `--account-password-ui` 助手在独立 MyGo 主密码窗口中输入，经 `bw unlock --raw --passwordfile /proc/self/fd/3` 的匿名管道解锁，密钥只经 stdin 写入或更新条目，不落盘、不进 argv 或日志。也可显式指定 `--account-backend auto|secret-service|bitwarden|memory`，或通过非秘密偏好文件 `$XDG_CONFIG_HOME/oddward/account-backend.json` 保存选择；优先级为命令行、环境变量 `ODDWARD_ACCOUNT_BACKEND`、偏好文件、默认 `auto`，命令行与环境变量不覆盖偏好文件。Linux 专属的 Proton 设置页提供「Linux 账号存储（主密钥后端）」卡片，可在自动 / Secret Service / Bitwarden 间保存选择（只写后端名，不存密钥，下次启动生效），并展示下次启动生效后端、CLI/环境变量覆盖、Secret Service 与 Bitwarden 非交互探测结果，以及内存回退警告；Windows 不渲染该界面。后端不可用或用户取消解锁时回退进程内 `accounts.MemoryStore`，不写账号数据也不弱加密。切换后端不自动删除旧记录，旧主密钥缺失时记录需重新登录保存。代码边界与后续界面设计见 [linux-account-backend.md](linux-account-backend.md)。Linux 的账号目录、数据库、锁与镜像文件使用 `0700`/`0600`、`openat`+`O_NOFOLLOW`、单链接 inode 及符号链接祖先校验。Linux 不绑定或嵌入登录窗口，`--cnlogin-ui` 使用独立的普通顶层窗口，欢迎横幅只有淡入淡出与停留动画，网页活动走系统浏览器降级。

Linux 的磁盘持久化统一以有效 home 和 `$XDG_DATA_HOME/oddward`、`$XDG_CONFIG_HOME/oddward`、`$XDG_CACHE_HOME/oddward` 全部通过私有目录校验为前提；不满足时禁用所有磁盘持久化，账号回退内存。满足时共享 `oddward.db` 仍服务设置（`launchsettings.NewStore`，镜像 `$XDG_CONFIG_HOME/oddward/launcher-v1.json`）、抽卡档案、相册、公告/品牌缓存与主题资源缓存，`radio.json` 位于 `$XDG_CONFIG_HOME/oddward/radio.json`。主题资源复用 `internal/launchmedia`（`$XDG_CACHE_HOME/oddward/cache/launcher-media`）、`internal/brandingcache`（`$XDG_DATA_HOME/oddward/branding`）、公告缓存（`$XDG_CACHE_HOME/oddward/cache/news`），支持 `--background`、`--background-still`、`--logo`、`--slogan`、`--news-art` 与 `ODDWARD_*` 本地覆盖；Linux 视频播放使用 MyGo `ui/video` 的 GStreamer 后端，缺少运行库或打开失败时停留在静态海报并记日志。抽卡使用 `system.WishArchives`（`$XDG_DATA_HOME/oddward`）、`system.WishImages`（`$XDG_CACHE_HOME/oddward/cache/gamemedia`）与可选 BWIKI 缓存（`$XDG_CACHE_HOME/oddward/cache/bwiki`）；账号后端为持久化 `accounts.Store` 时接入 `TajiduoBackend`、塔吉多关联/抽卡云同步/每日签到与游戏数据，账号回退内存模式或私有目录不可用时保持未关联。游戏时长使用 `system.PlayTimeBackend` 记录会话并在启动时跟踪 `session.Session` 的进程身份；游戏迁移、占用统计、存储清理、截图目录和连通性检测已接入 Linux 入口。相册通过 `system.NewGalleryBackendWithOptions` 使用 `$XDG_DATA_HOME/oddward` 作为自定义背景目录、`$XDG_CACHE_HOME/oddward/cache/gallery/thumbnails` 作为缩略图缓存，并扫描所选 Proton 前缀的导出媒体。Linux 下载复用 `internal/gamedl`、`internal/gameinstall` 与 `internal/gameres` 的校验缓存和事务恢复：路径校验拒绝符号链接与非本地文件系统，进程检查读取 `/proc`，剩余空间用 `statfs`，提交锁使用 `flock`，性能采样读取 `/proc` 与 sysfs，性能档案替换使用同目录 `rename` 后同步目录；网络传输通过 `internal/netcfg` 读取 `http_proxy`、`https_proxy`、`all_proxy` 与 `no_proxy` 环境变量作为系统代理。诊断日志写入 `launchlog` 并支持清理，匿名统计沿用显式开启/关闭语义，`CloudDiagnostics` 在 Linux 使用内核版本与架构信息。Linux 语音包复用同一对账、下载和可恢复提交后端，从启动游戏所用的 Proton 前缀定位 `drive_c/users/<user>/AppData/Local/HT/Saved/Config/Windows/GameUserSettings.ini`，找不到唯一用户设置时仍可下载但禁用切换。

`internal/launcher/system` 中下载、更新、校验、恢复、游戏管理、游戏时长、塔吉多/签到、语音包、诊断与统计的主体为跨平台代码，Linux 编译并复用背景、公告、抽卡档案、愿望图片、相册适配器与游戏资源后端；语音包的设置路径、文件指纹和原子替换按平台拆分，Windows 原生系统与 Windows 更新等专属文件仍以 `//go:build windows` 隔离，`wish_archives_other.go` 提供 Linux 的同目录原子替换与目录同步原语。Proton 设置页的导航与渲染通过 Linux/非 Linux 构建文件隔离，非 Linux 构建没有该分类或页面；Linux 运行时把设置转换为 `runner.Proton` 的安全 wrapper argv 与 `KEY=VALUE` 环境变量，不经过 shell，并对本机 Proton、gamescope、gamemoderun、mangohud、`/dev/ntsync`、NVIDIA 与混合显卡进行探测；配置路径与可选工具缺失时在界面禁用对应选项并给出提示。下载与迁移平台差异拆分为 Windows/Linux 文件：Windows 保留 Win32 句柄、卷 GUID、具名互斥量与 `MoveFileEx` 语义，Linux 使用 `/proc` 进程与压力采样、`flock` mutation 锁、`statfs` 卷与空间检查、设备号性能键、`renameat2(RENAME_NOREPLACE)`/`rename`+目录同步。底层 `internal/gamedl`、`internal/gameinstall` 与 `internal/game` 同样按平台拆分：Windows 保留原有 Win32 句柄、卷和重解析点语义，Linux 使用 `flock`、设备/inode 身份、`statfs` 本地文件系统校验与逐级符号链接拒绝。

登录预检先按官启程序和桥接 DLL 的完整 SHA-256 配对查[内置表](../internal/cnlogin/cnproto/profile.go)，命中时不请求版本清单。官启 `1.0.7.1216_2` 的桥接构建 `2.0.9.0.1870f4a` 与上一版使用相同的注册版本 `2.0.9.0`，不能只按版本号放行。

未命中时，[自动发现](../internal/cnlogin/launch/sdk_windows.go) 只接受官启目录下的标准桥接路径。对两个文件分别用禁止写入和删除共享的只读句柄执行 [Windows Authenticode 验签](../internal/cnlogin/launch/publisher_windows.go)，检查撤销状态并固定已验证签名链叶证书的公钥指纹，再以同一文件句柄重算 SHA-256。只读解析 AMD64 DLL 的 `.rdata`，要求唯一构建标记、独立完整构建串、独立注册版本相符，且注册版本已有内置协议支持；不加载 DLL。签名密钥轮换或协议变化须重新审查。

[清单核对](../internal/launcherfiles/sdk.go) 限定官方 HTTPS 源、版本目录和清单文件名，拒绝重定向，两个请求合计限时 10 秒。版本信息须一致，两个文件必须分别唯一命中同一清单的大小与 MD5。清单没有独立签名，MD5 仅用于确认配对，不代替发行方验签。任何一步失败均不新增兼容项。

仅在进程内按双 SHA-256 缓存成功结果，不落盘、不从 IPC 导入。受限宿主独立预检，`sdkhost` 只认内置配置或本进程验证过的完整配置。启动前重新核对桥接路径与文件指纹，绑定后仍逐次检查游戏进程身份和实际注册帧。HTTP 登录服务的 SDK 版本与桥接版本独立。可设置 `ODDWARD_SDK_CHECK_ROOT` 后运行 `pwsh -File scripts/go.ps1 test -count=1 ./internal/cnlogin/launch -run TestOfficialSDKDiscoveryReadOnly`，直接测试当前清单与本机组件的自动发现，不启动游戏或登录。

主 UI、登录 UI 助手（`--cnlogin-ui`）、游戏内活动叠加层助手（`--cnweb-ui`）、账号库和 HTTP 登录均为普通权限。`--cnlogin-ui` 与 `--cnweb-ui` 均在 `cmd/launcher` 最早阶段分流，拒绝多余参数及非管道标准流，不打开数据库、账号库或主界面。主界面在完成内部子进程角色分发与参数解析后取得 MyGo 单实例锁；后续实例不打开日志、数据库、托盘或窗口，直接以 0 退出并把命令行交给主实例。主实例通过 `OnSecondInstance` 清除隐藏状态、恢复、显示并聚焦主窗口，启动早期到达的激活请求延迟到窗口创建后执行，并沿用 MyGo 的 Wayland activation token 转发。受限宿主只持有游戏与 SDK 会话，不接受任意命令、账号文件或任意进程操作。窗口嵌入仅作用于本次会话的登录窗口、欢迎横幅与活动叠加层，核对进程身份、窗口、隐藏状态与 DPI 后才完成绑定，并将 MyGo 无边框顶层装饰位（`WS_CAPTION|WS_SYSMENU|...`）随 `WS_POPUP` 一并清除；助手等待精确 `window_bound` 确认及原生关系检查后才显示。

登录层优先使用原生子窗口，由 MyGo 处理子窗口取消隐藏（上游 PR #2248），移动由 Windows 随父窗口处理，缩放由 WinEvent 钩子与低频兜底同步。DPI 不匹配时由受限宿主自动回退为从属窗口。游戏主 HWND 销毁或切换时，助手记录已销毁父窗口避免竞态回绑，仅在内存中保留未提交表单、光标选区与滚动位置并在新游戏窗口出现后重建。

登录窗口同时支持短信验证码（配置项 `92`）与密码登录（手机号密码对应 `92`，老虎账号/邮箱密码对应 `0`，走 `POST /openApi/secureLogin`，凭据字段按渠道密钥后半段做 AES-128-ECB 加密）。密码仅在内存中使用并在提交后立即清空，绝不写入日志或账号库；保存账号时只保存脱敏标签与加密后的渠道会话凭据。遇到风控、实名、人脸验证或要求改用短信登录的响应时立即停止并提示用户使用短信登录或官方启动器。短信冷却以客户端为唯一状态源：有效请求开始即消费 60 秒，错误不返还，切页、切标签或重开不重置。界面刷新保留输入和选择状态。

游戏内网页活动、问卷、客服与合规协议请求（`op 0x77`、`op 0x10`、`op 0x27` 对话框 `5`，配合 `op 0x73` 角色上下文、`op 0xA5` 活动 SDK 初始化配置、`op 0x78` 窗口控制/`nativeToJs`、`op 0x8D`/`0x8E`/`0x8F` JS 双向回调、`op 0x90`/`0x91` 生命周期以及 `op 0x3EA` 管道读缓冲扩容，上限 4 MiB）由 `sdkhost` 解析并校验 `http`/`https` 链接后经 `broker` 转发回普通权限主进程。主进程按需拉起隔离的普通权限 `--cnweb-ui` 助手（复用 MyGo 内置 Windows Edge WebView2 控制器与无痕内存会话 `NewEphemeralSession`，经同一 `embed_overlay`/`bind_overlay` 通道挂载到游戏窗口上方，并按官方 `extraJson`/`typeJson`/`barStyle` 规则自动选择全客户区透明无边框视图或原生 MyGo 遮罩容器：暗色遮罩背景、居中卡片、35 px 顶栏含后退/前进/刷新/居中标题/外链/关闭、900 ms 延迟加载环及「加载失败~ / 重试 / 关闭页面」错误页，WebView2 子窗口直接贴合顶栏下方渲染且不向网页 DOM 注入工具条；问卷链接自动补齐 `uid`/`roleid`/`serverid` 与 `roleSign` 签名，客服页自动补齐鉴权参数）；助手通过 `mygo.Intercept` 仅放行单个 `WmBridge.Call` 入口（拦截全部 `mygo:window.*` 与非预期调用），禁用 DevTools、下载与设备权限，仅向初始活动同源或官方 HTTPS 域（`laohu.com` / `laohu.cn` / `wanmei.com` / `pwrd.com` / `perfectworld.com` / `wmupd.com` / `173.com`）暴露完整官方字段集的 `getDeviceInfo`/`getUserMes`（含 `serviceId`/`osType:"4"`/嵌套 `extendMap`）、本地 `custom.getLoginData` 与 `op 0x8D`/`0x8F` 双向桥接。若本机未安装 WebView2 Runtime、请求带真值 `deeplink` 或需外链打开（`safariOpen`/`OuterOpen`/`target="_blank"`），自动回退由普通权限主进程调用 `mygo.Shell.OpenExternal` 交系统默认浏览器打开并按序回发 `op 0x90`/`0x91` 解除 SDK 防重入锁。受限高权限宿主绝不直接打开浏览器，URL 与角色/会话 JSON 在内存使用后清零、退出登录即销毁无痕会话且绝不进日志。无 URL 的 `op 0x76`/`op 0x8A` 活动列表查表签名位于官方加壳二进制内部，继续按边界保持不支持。

主页选定的账号就是本次登录使用的账号。SDK 请求登录时，若公告已确认且已保存账号，会话直接用最近使用的账号完成校验、准入和身份投递，不再打开登录窗口；凭据失效、服务拒绝或需要官方环境时回退到账号列表窗口并显示原因，由用户决定下一步。首次公告确认后仍停留在账号列表，等用户自己点「登录」。

身份投递成功后显示欢迎横幅：会话换一个只带 `Banner` 的 `welcome` 快照给一个独立的助手进程（不占用登录窗口的通道），MyGo 横幅窗口同样优先使用原生子窗口（`embed_overlay`，DPI 不匹配时由受限宿主自动回退从属模式）并带 `WS_EX_LAYERED|WS_EX_TRANSPARENT|WS_EX_TOOLWINDOW|WS_EX_NOACTIVATE`，在游戏客户区顶部居中显示「<账号>，欢迎登录」，左侧是黑白的 Oddward 标记（矢量几何，取自 `internal/branding/symbol.svg`），淡入 220 ms、零重绘停留 2.4 s、淡出 380 ms 后自行退出；减少动态效果时跳过淡入淡出，只保留停留时间。横幅不获取焦点、不拦截鼠标、不进入任务栏，也不改变登录窗口的关闭计数。`welcome` 快照必须携带非空且不超过 256 字节的 `Banner`，其它屏幕不得携带；横幅启动失败不影响已经完成的身份投递。

身份投递获得原生 ACK，且账号保存或回滚结束后关闭登录窗口；自动登录没有打开窗口时直接结束本次 SDK 请求。SDK 会话仍可回答后续查询。管道断开代表观察丢失，不能当作游戏已退出；只有实际进程退出才结束宿主生命周期。

## 本地数据库

结构化业务数据统一存放在 `%LOCALAPPDATA%\Oddward\oddward.db`；用 `--data-dir` 指定数据目录时改为该目录下的 `oddward.db`，与默认库互不混用。数据库不放在游戏安装目录，也不随 `app-X.Y.Z` 版本目录删除。连接、事务、迁移、备份与完整性检查由 `internal/database` 提供，业务规则仍留在各领域包。

数据库开启 WAL、外键约束与 `synchronous=FULL`。每个进程只有一个写连接，写事务以 `BEGIN IMMEDIATE` 开始；读连接可以并发，`busy_timeout` 让偶发争用排队而不是直接失败。WAL 是库级设置，写进文件头；外键、超时与同步级别是每连接设置，读写两个池都会应用。关闭连接时执行 WAL checkpoint。

迁移前为已有数据库在 `backups/` 下保存校验过的快照。取得写锁后重新核对迁移记录，一次事务内按顺序执行全部待应用脚本并将校验和写入 `schema_migrations`。每次可写打开都核对记录的连续性和校验和，遇到未知迁移或高于当前程序的 `user_version` 时拒绝启动。

表按领域划分，时间戳统一存 Unix 纳秒（零值存 NULL），抽卡记录时间存毫秒以对齐记录身份 `(角色, 卡池, 物品, 时间, 保底)`。图片、视频、游戏资源等大文件仍在文件系统中，数据库只保存索引、摘要与状态；路径与摘要校验仍在读取侧执行。

旧版本的 JSON 文件保留为镜像。`compat_mirrors` 按领域与路径逐文件记录本版写出的摘要；启动时只要有一个镜像的摘要与磁盘文件不符（或文件已消失），就说明旧版本运行过并改过数据，导入器先把文件内容收敛进数据库再继续，因此升级后回退旧版、再升级回来，旧版期间的修改不会丢失。

Windows 入口先通过 `RunImport` 核对并导入设置镜像，再读取启动快照，用它创建网络传输并初始化下载与界面偏好。导入失败时在报告首帧之前退出，交给启动桩回滚。其余领域随后并行导入。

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

非秘密设置、账号索引、抽卡档案、签到记录、下载任务、安装记录与缓存索引都存在本地数据库；设置、账号、抽卡和签到同时保留旧版 JSON 镜像（见上）。Windows 下账号及塔吉多续期凭据先经 DPAPI 包装并用 AES-256-GCM 加密再入库，主文件、WAL 与 `-shm` 都设置私有 ACL，路径逐级拒绝 symbolic link、junction 与 reparse point；Linux 下主密钥由 Secret Service 或 Bitwarden 保管，账号记录同样以 AES-256-GCM 加密入库，目录与文件强制 `0700`/`0600` 并逐级校验 `O_NOFOLLOW` 与单链接 inode。验证码不持久化。塔吉多关联优先读取已保存的游戏渠道凭据换取用户中心会话，换取失败才走短信登录；两条路径共用同一续期凭据存储，不额外保存游戏令牌副本。删除账号会一并删除其关联凭据，解除塔吉多关联不删除本地抽卡档案。签到记录按「账号 + 角色 + 类型 + 日期」去重、按日期在 60 天后淘汰，同一天重新关联不会重复提交。

抽卡页只展示实际记录，名称不明时保留原始 ID，图标不可用时使用占位。塔吉多官方补充名称优先；官方没有收录的弧盘才读取 BWIKI 的公开名称、稀有度和图标，缓存 7 天、只保留这三项显示字段，刷新失败保留旧缓存。读取、导入和导出经系统适配完成，视图只使用档案类型与纯函数。

抽卡图标在界面进程内由四个有界 worker 加载，同一 ItemID 的重复请求合并为一次；解码和缩放离开窗口线程，窗口线程只把结果放进 Bitmap LRU 并刷新。档案加载完成后先按首屏可见行数为三个卡池预取图标，其余记录随滚动按需请求，切换角色或离开页面会取消尚未交付的请求。`internal/gamemedia` 的磁盘缓存命中已验证文件时直接返回旧图，条目不新鲜时先显示旧图再后台重新验证，访问时间合并成批量更新而不重写索引。解码后的缩略图按 ItemID 与解码边长存到 `cache/wish-thumbs`（30 天过期、约 24MB 淘汰目标），重启后直接读取像素；损坏、过期或尺寸不符的文件一律当作未命中，仍按原流程重新取值。

HTTP 使用统一网络设置。媒体下载限制来源、重定向、大小及像素数。从国服官方启动器公告页发现原版白色 Logo，从国服官网封面发现标语。显式指定的本地 Logo 优先，官方 Logo 读取失败时界面显示游戏名。官方 Logo 校验后独立原子缓存为 `logo.png`，启动时先显示缓存并在后台刷新，不等待标语和版本名读取完成；旧版本构建会忽略该文件。版本名只接受桌面公告数据中的《异环》命名版本公告，不根据日期猜测资源，也不切换 Global 或 Taiwan 来源。已验证的标语图片和元数据单独写入品牌缓存：元数据是 `branding_record` 一行，图片按内容摘要命名，行里的摘要必须与文件名一致，读取时不匹配就当作无效记录。遇到人机验证停止自动流程，由用户在官方客户端完成。

普通模式未指定本地背景时，[启动器媒体客户端](../internal/launchmedia/media.go) 先读取本地封面，窗口立即应用封面并取强调色。电台、静态模式和媒体预览仅刷新封面，首次需要播放动态背景时才读取并刷新视频，解码期间继续显示海报。封面优先使用 `poster-preview.jpg`（不超过 1920×1080 的 JPEG），缺失时回退全尺寸 `poster`。随后按国服官方启动器的 `Version.ini` 和 `AllFiles.xml` 异步刷新，仅在 ZIP 与文件的大小、校验和、文件类型通过检查后原子替换，并且只返回变化的资产。视频固定写入 `bg.mp4`，刷新后用 `OpenData` 从内存打开新播放器，再关闭旧播放器，避免 Media Foundation 持有文件句柄阻止覆盖；封面变化时同时生成预览。刷新失败时各自保留已有缓存。媒体获取由后台执行，窗口线程只应用结果与控制播放。指定本地背景参数时使用本地素材。

公告通过系统适配层读取。后台先送回数据库里上次的列表快照，再优先读取塔吉多官方资讯公开只读接口（`bbs-api.tajiduo.com`，`columnId=4` 官方资讯，无需登录凭据，按公告/活动/资讯分类返回条目、官方横幅及正文详情；失败时自动回退官方启动器页 `yh.wanmei.com/launcher/launcher_ob2.html` 与官网数据文件），全部失败时保留快照并提供重试。缓存按官方来源白名单校验，有独立的列表、封面和正文容量上限。封面按 URL 复用，正文在线读取失败时使用同一 URL 的本地副本。UI 线程每 6 秒推进首页推荐封面，隐藏公告、窗口完全不可见、鼠标停留、键盘聚焦、离开主页、打开弹窗或减少动态效果时暂停。

## 签到、游戏信息与游戏数据

主页切号会立即清空旧角色与关联状态，保存后通过界面事件重新读取签到、体力及抽卡关联。只有明确的只读操作在认证失效时按失败令牌清除缓存，取得不同令牌后最多重试一次。签到与绑角色不自动重放；签到明确被拒后仅尝试刷新会话，成功时提示手动重试。网络中断等不确定结果仍按待核实处理。同一实例的两项签到与状态核对按关联排队，其他实例仍受签到租约限制。

签到页复用同一条塔吉多关联，不新建登录层：关联、续期凭据与 `Session` 都来自抽卡页那套实现，`internal/tajiduo` 只增加签到与 `roleHome` 的协议函数。游戏签到按角色提交，社区签到按账号提交，两者各自读写记录、各自显示结果，一种成功不会被当成另一种成功。游戏侧的 `todaySign` 只有 `gameId`，不能证明某个角色今天签过：它只在写入之后用来消解「已签到」的分歧，不会代替该角色自己的记录。

`internal/checkin` 保存逐日记录与两个自动开关，位于本地数据库的 `checkin_records` 与 `checkin_auto` 表（镜像仍写在 `%LOCALAPPDATA%\Oddward\checkin`），只写账号 ID、角色 ID、日期、结果和一句说明。写入先记 `pending` 意图再发请求，因此“请求已发出但结果未知”可以跨重启识别：这种记录在刷新时向服务器核实，核实前既不显示为完成，也不会被自动重试。交给服务器的证据（`todaySign` 等状态）优先于本地推断；服务器称已签而状态未确认时记为待核实。

每日签到由界面上的开关逐个启用，默认关闭，只在启动器运行期间按天执行一次，不注册计划任务。唯一触发点是用户点击「启动游戏」。它与启动流程并行，签到状态刷新成功后才尝试提交。打开签到页、启动器空闲和演示模式都不会触发。账号 ID 随请求下传：过期页面或已切换账号的请求会被拒绝，不会用当前凭据替另一个账号签到。多个启动器实例通过记录目录上的独占锁互斥，抢不到锁的操作直接报忙。

游戏信息面板显示角色信息、本性像素、都市活力、每日活跃度和周本剩余。塔吉多 `roleHome` 的都市活力在北京时间周一 05:00 重置后，到首次消耗前可能返回 0 或上周残留值。`role_home_history` 按账号、角色保留最近 64 条未纠偏的读数。`state.CorrectRoleStatus` 结合重置点、当日活跃度、上周读数与本周真实正数判断，保留有依据的 0，暂按上限显示时标注「周重置 · 按满显示」。`weekcopiesremainCnt` 缺失或为 null 时，主页显示「未同步」，签到页与游戏数据页显示「—」并解释原因。`areaProgress` 保留超过总量的实际进度，视图只限制进度条长度。

角色头像是按 `roleHome` 返回的头像 id 从官方社区 CDN 读取的公开图片，失败时回退到姓名首字。接口只提供当前值与上限，没有提供恢复时间、备用池、溢出资源或派遣数据；主页的本性像素卡片按 6 分钟/点计算下一点与回满时间，卡片右上角可手动刷新，备用体力不推算，轨外之境不展示。读取由用户主动刷新，失败时保留上次成功快照并标注失败原因，不在后台轮询。

「游戏数据」页复用角色状态快照，显示角色收集、区域探索、房产与载具概览。角色头像按角色 ID 从 `internal/gamemedia` 缓存异步加载，失败时回退到姓名首字。媒体缓存也支持按 `detail:` 和 `drive:` 键区分角色立绘与空幕图标。

刷新角色状态时，若 `roleHome` 返回角色列表，系统层会另读塔吉多的 `characters`，按角色 ID 补充战斗属性、弧盘和空幕数据。详情读取失败时仍可显示原有概览。异环工坊公开权重缓存在 `curtain_weight_cache` 中，有效期 4 小时，刷新失败后可用旧缓存，1 分钟内避免重复请求。权重缺失时仍保留角色属性与弧盘。

`internal/curtain` 按 `suit.core` 和 `suit.pie` 区分卡带和驱动块，记录每件得分、评级、词条权重与高亮。副词条比例为已装备副词条权重之和除以最高四项权重之和。卡带按 `(主词条权重 × 50 + 副词条比例 × 100) × 品质系数` 计算，满分 150。驱动块按 `副词条比例 × 格数 × 10 × 品质系数` 计算，20 格满分 200。角色列表用文字显示总分和评级，已装备但无法计分时显示「未评分」。

## 海特洛相册

「海特洛相册」（`internal/gallery`、`internal/launcher/state/gallery.go`、`internal/launcher/system/gallery_backend.go`、`internal/launcher/gallery_*.go`）坚持 Local-first，完全离线运行，不发起网络请求、不依赖塔吉多登录、不注入游戏进程，也不修改、移动或删除游戏原始文件。

- **来源发现与隔离**：通过 `internal/gamelocate` 规范化后的安装目录只读探测 `Client/WindowsNoEditor/Selfie/<UID>/ScreenShots`（游戏拍照 PNG）与 `Client/WindowsNoEditor/Selfie/<UID>/FFMpeg`（游戏录像 MP4，含 `HT/Selfie/<UID>/...` 变体，并兼容极致画质的 `fhd/Client/WindowsNoEditor` 布局），同目录伴生缩略图 `*_KeyFrame.jpg` 不作为独立照片入库，仅配对为对应 MP4 的封面缩略图；Windows 通过 Known Folder API（`SHGetKnownFolderPath`）探测 `Pictures/NevernessToEverness` 与 `Videos/NevernessToEverness`，Linux 通过 XDG 用户目录解析同一相对位置并在每次扫描时按游戏根目录解析当前 Proton 前缀，读取 `drive_c/users/*/Pictures|Videos/NevernessToEverness` 和 `pfx/drive_c` 下的同名目录，并允许用户添加或移除自定义目录。无法确认归属的导出或自定义媒体保留 `uid = NULL`（界面标为「未知归属」），不猜测账号映射。所有路径逐级拒绝符号链接、junction、reparse point；Linux 使用逐级 `lstat`、`O_PATH|O_NOFOLLOW` 与单链接 inode 校验。Linux 默认归档目录为 `$XDG_PICTURES_DIR/Oddward/Gallery`。
- **元数据、视频解析与组织**：结构化元数据与组织关系存在本地 SQLite（`gallery_settings`、`gallery_sources`、`gallery_assets`、`gallery_asset_locations`、`gallery_archive`、`gallery_favorites`、`gallery_albums`、`gallery_album_items`、`gallery_tags`、`gallery_asset_tags`），大文件留在文件系统。图片校验魔数、体积、边长与像素上限；MP4/MOV 使用纯 Go 偏移寻址解析 ISO BMFF（跳过 `mdat` 直接读取尾部 `moov`），验证容器并提取真实分辨率、时长与编解码器（如 `H.264`/`AAC`），单文件体积上限 2 GiB，不引入外部 FFmpeg。实机验证国服原始截图与录像均不含拍摄地点、角色或相框元数据，因此界面只展示真实文件与媒体属性，不编造字段。增量扫描通过 `(file_size, modified_at, file_identity)` 跳过未变化文件；仅当文件真实包含 EXIF 拍摄时间时写入 `captured_at`，未知时保持 `NULL`。支持收藏、自定义相册（创建/重命名/删除仅变更分组，绝不删文件）、多标签与多条件即时搜索；重建索引保留收藏、相册、标签和归档副本。
- **实时监听、归档与空间管理**：Windows 通过重叠 I/O 的 `ReadDirectoryChangesW` 监听，Linux 通过 `inotify`（含新子目录补挂监听与事件溢出/休眠唤醒对账）监听目录创建、写入、重命名和删除事件，合并去抖并等待文件稳定后处理；监听器的启停与关闭串行执行，目录协程负责取消在途 I/O、等待内核完成后释放缓冲区与句柄；监听溢出、休眠唤醒及切换游戏目录时取消旧任务并触发增量对账。自动归档开关默认关闭，开启后将游戏缓存的照片与视频原始字节通过同卷临时文件、校验和原子发布复制到内容寻址目录 `originals/<sha256[:2]>/<sha256>.<ext>`（默认位于 `<Pictures>\Oddward\Gallery`），视频伴生封面同步备份至 `posters/<sha256[:2]>/<sha256>.jpg`，绝不使用硬链接；不同画质与相框版本因哈希不同分别保留。磁盘空间不足时停止归档并保留源文件；启动时自动对账清理遗留临时文件、补录或收养孤立归档并标记丢失副本。界面明示归档照片容量、归档视频容量与目标卷剩余空间；单条与批量删除均需居中弹窗明确确认且只删除 Oddward 自己管理的归档副本，另提供只清理已消失且未归档条目、绝不删文件的「清理失效索引」。
- **自定义静态背景**：用户可在相册内将任意有效照片设为 Oddward 自定义静态背景，复用 `internal/imagecheck` 校验后原子复制为 `%LOCALAPPDATA%\Oddward\background\custom-static.<ext>`（Linux 为 `$XDG_DATA_HOME/oddward/background`，均独立于游戏缓存，缓存清理不影响背景），实时更新主页静态背景与强调色；可在「启动器设置 → 外观」一键恢复官方背景，命令行 `-background` / `-background-still`（Linux 为 `--background` / `--background-still`）仍保持最高优先级。
- **绘制复用**：无限画廊按素材 ID 保留可见单元，平移时用 style.Offset 保留负坐标并由画布统一裁剪，内容、缩略图、色调或像素尺寸变化时重新绑定。
- **渲染与播放**：相册默认采用直角无缝紧贴的多尺度二维无限画廊画布（`internal/launcher/gallery_canvas.go`），在 `224×126` 精确 `16:9` 原子网格上结合收藏、视频、导出、标签/相册、归档等真实策划信号与确定性视觉节奏，以零空洞天际线算法无重叠装箱出 `3×3` 主视觉、`2×2` 重点、`1×2` 原生竖幅与 `1×1` 紧凑四档尺寸（全横幅档位均为精确 `16:9` 且大图按实际像素档位请求更高清缩略图），画布视口与边界零上下黑边、完全边到边平铺于窗口全区域，由实色悬浮工具栏承载筛选与缩放控制并抑制主页背景播放条弹出，支持左键拖拽二维漫游（含阻尼惯性与小图库有限边界弹性回弹，不重复填充作品）、滚轮滚动（`Shift+滚轮` 横向）及 `Ctrl+滚轮` / 触控板双指以光标为锚点缩放，按行桶 O(visible) 裁剪渲染并可一键切换至按日期分组的 MyGo `ui.List` 虚拟化列表。缩略图解码由 4 个有界后台 worker 执行，磁盘缩略图缓存存于 `%LOCALAPPDATA%\Oddward\cache\gallery\thumbnails`（Linux 为 `$XDG_CACHE_HOME/oddward/cache/gallery/thumbnails`，默认 256 MiB 预算），UI 线程 Bitmap LRU 受 64 MiB 字节预算约束并在离开页面时调用 `ReleasePixels`。统一查看器支持图片缩放/平移/1:1/剪贴板复制，以及基于 MyGo `ui/video`（Windows 使用 Media Foundation GPU 硬件解码，Linux 使用 GStreamer 后端且缺少运行库时回退封面）的原生视频播放、进度拖拽、静音与导出；切换作品、关闭查看器或离开页面时立即关闭播放器释放句柄，减少动态效果模式下打开视频默认暂停。设置、相册管理、标签编辑与删除确认均采用居中扁平化毛玻璃模态框，遵循启动器原生分隔线排版层级。

底片模式沿用相册筛选结果、焦点和查看器，主预览请求较高分辨率缩略图，底部仅挂载可见的缩略图。

## 游戏时长统计

「游戏时长统计」（`internal/playtime`、`internal/launcher/state/playtime.go`、`internal/launcher/system/playtime_backend.go`、`internal/launcher/home_playtime.go`、`internal/launcher/playtime_dialog.go`）采用本地离线、单游戏整体累计模式，不区分账号，不引入任何网络请求、进程轮询或提权修改：

- **观测与落库**：复用 `NativeManagedBackend` 启动游戏后已通过受限宿主核验的 `(PID, CreationTime)` 与游戏版本元数据，在普通权限侧向 `oddward.db` 的 `playtime_sessions` 表（`0009_playtime.sql`，`UNIQUE(pid, creation_time)`，UTC Unix 纳秒时间戳）写入运行中会话，后台每 60 秒更新一次 `last_seen_at` 心跳；确认退出后闭合为 `completed` 或 `crashed`（附退出码），若启动器中途异常关闭或观察丢失，仅以最后一次真实确认的 `last_seen_at` 收敛为 `interrupted`（「记录中断」），不推算未观测时间。
- **统计与界面**：主页显示累计时长，游戏运行时显示本次时长。点击可展开概览，再从「详细统计」打开统计面板。电台主题占满侧栏右侧，「统计概览」展示时段唱盘、近 7 天或 30 天趋势和年度热力图。「月度日历」独占内容区，「游玩记录」提供会话明细与删除确认。经典模式在居中面板内切换视图。跨零点会话按本地自然日拆分，导出支持 JSON 和 UTF-8 BOM CSV，采用原子写入。

删除已结束记录时，0013_playtime_soft_delete.sql 增加的删除表保存 10 秒撤销期限。查询、聚合和导出立即排除这些记录。重启时读取仍有效的最近一次删除，沿用原截止时间。启动收敛、下一次软删除及过期撤销会清理到期记录。

## 游戏资源规划

继续下载时，状态机在收到启动事件前保留原暂停阶段。若此时空间预检失败，状态机接受当前恢复请求的资源暂停事件，结束本次请求、保留进度并显示原因，允许释放空间后重试。上一轮请求的迟到事件由请求编号隔离。

游戏设置通过 state.LibraryState 串行管理目录选择、确认、进度和取消。运行中使用请求编号丢弃旧结果。占用统计按文件身份去重，分列逻辑大小和磁盘分配字节。截图入口复用相册的 Selfie 目录检查。最近成功校验的目录和时间写入电台偏好，仅用于展示。

国服迁移在源和目标各取得写锁与工作目录锁，检查进程、恢复状态和空间，按迁移日志续传。复制和校验通过后，在设置锁内再次确认原路径再切换，原安装保留。界面启动新目录的恢复扫描，重载语音包并同步相册监听。


官方启动器按画质保存资源：极致（FHD）位于 `fhd/Client/WindowsNoEditor`，高清（HD）位于 `hd/Client/WindowsNoEditor`；Oddward 首装与旧版安装使用根目录 `Client/WindowsNoEditor`。定位、校验、修复、语音包、迁移和启动同时识别这三种布局，并保持各布局自身的官方元数据目录。启动预检以实际存在的 `HTGame.exe` 一次确定有效布局，残留的空 `fhd`/`hd` 目录不会覆盖有效布局；名称为 `HD`/`FHD` 的平铺安装根按自身结构优先识别。预下载核对与应用保持预下载记录的原始布局；FHD/HD 主动切换使用目标画质基线写入目标布局且不改动另一画质文件与元数据；跨画质提交事务同时持久化目标布局与目标画质归属基线，供中断恢复按对应布局校验清理与回滚目标；发布 ready 或回滚清日志前同步所有放置、清理及回滚涉及的目标或父目录，同步失败保留可重试证据；FHD/HD 跨画质切换前核验目标布局 EXE、启动指针、PatcherPath、布局模板与顶层 PatcherConfig（目标布局完全缺失或元数据不完整时直接失败，保留原画质），并在发布前同步、回读核验官方元数据，失败则回滚事务并恢复旧元数据；语音包提交事务持久化开始时的布局并按原布局恢复。Linux 的 `SameManagedRoot` 与 `InstallKey` 使用清理后的精确路径比较，Windows 保持大小写不敏感语义。

未定位到游戏时，点击主页的「下载游戏」打开居中的「选择安装路径」窗口。首装默认选择极致（`PC_160_FHD`），也可选择高清（`PC_160_HD`）。选中空目录后生成安装计划，并显示下载量、磁盘空间和所需运行组件；切换画质时重新规划。「定位游戏」链接用于选择已有安装。定位有效安装后，主按钮显示「启动游戏」或已确认的「更新游戏」。主页的主操作与事件由 `state` 使用同一个下载状态投影；正式更新与预下载在规划完成后直接开始，空间不足时主按钮停在「空间不足」等用户换目录或清理，首装计划的确认仍在路径窗口里完成。

主页右下角的主按钮随任务状态变化。未开始任务且已是最新版本时显示「启动游戏」，有正式更新时显示「更新游戏」。空闲轮询优先读取 Oddward 的安装记录，尚未接管时读取官方补丁配置中的本机版本，与对应分支的官方正式版本比较。点击更新后按需轻量接管已有安装（仅核对官方清单元数据与文件大小，不强制在更新前重算整盘 MD5），随后直接进入更新规划；完整整盘校验留给游戏设置面板里的「校验游戏文件」按需触发。

电台和经典主题共用首页进度卡。进度卡和电台预下载入口使用无描边实色底板，高对比度模式增加浅色轮廓。下载、校验、重建、提交和暂停期间，卡片位于启动区上方，打开账号菜单时临时让位。进度卡未常驻时，state.CanPeekTransfer 允许悬停查看规划、异常和待处理的预下载详情。仅有开放提示、过期或已应用的预下载记录时，启动区保留账号和读数。主按钮负责正式下载的暂停和继续。预下载未开始时，入口在电台主题启动区上方或经典主题主按钮左侧，开始后操作移至进度卡。卡片按下载阶段及 CanPause、CanResume 决定手动操作，游戏运行时隐藏空闲入口的规则只作用于入口。容量行右侧显示预下载目标版本，校验时优先显示文件数。按策略自动暂停时显示恢复条件。取消任务仅在允许取消时可用，须二次确认。

`state.PresentDownload` 按当前任务阶段投影进度、字节数、文件数、实测速率和剩余时间。剩余时间仅指当前阶段，界面不自行倒计时。`Shell` 按界面时钟标记通过令牌和进度检查的样本，每半秒保留最后一个速率，绘制最近 30 秒的折线。样本不足两个时隐藏曲线，切换任务、切换阶段、暂停或采样中断时清空历史。连续 5 秒没有有效样本则隐藏速度、曲线和估时，保留进度。

预下载可用、已就绪、待核对、可应用或失败时，预下载入口分别给出对应动作。预下载暂存完成后仍继续按空闲间隔轮询正式版本；正式版发布后主按钮变为「更新游戏」，点击时优先核对已有预下载并自动完成补下载、重建与应用，若预下载已失效或存在早于预下载版本的正式热更则回退普通更新。

顶栏铃铛打开右侧 NotificationCenter 抽屉，关闭时保留当前页面。Shell 将事件时间传给 CollectNotice，最近八条通知仅保存在内存中，按本地日期分组，单条跳转或批量标记已读时同步更新未读数。游戏数据页的角色头像使用独立的 256 像素解码缓存，与抽卡页共用原始文件。启动区齿轮打开居中的游戏管理弹窗，可查看安装目录和版本、切换画质包、重新校验或打开安装文件夹。语音包管理使用弹窗内的二级页面。游戏存储占用用独立对话框显示。目录迁移、缓存清理和游玩记录删除在确认弹窗中获得确认后才执行。顶栏「下载与网络」打开传输策略，「预下载管理」直达暂存目录。胶囊上方是账号行，列出下次登录会使用的已保存账号，可切换、重命名或删除。电台首页在没有已保存账号时保留账号入口并提示如何添加。时长和本性像素以图标和数值显示。左侧栏齿轮打开独立的「启动器设置」。两种主题均在「启动器设置 → 关于 → 使用统计」提供匿名统计开关，下方可单独预览并确认问题报告。未配置可用接收服务时禁止开启和发送。常规控制关闭窗口时最小化到托盘、启动时检查 Oddward 更新、更新后显示更新内容，以及按当前已关联账号单独保存的「塔吉多会话」选项（登录失效时自动恢复、后台低频保持塔吉多登录，均默认关闭）；外观控制背景动画、减少动态效果和强调色跟随主视觉；下载与网络在同一滚动页面依次呈现传输策略、游戏期间、代理与镜像、暂存目录。state.Model.ShowMaintenance 控制入口的滚动定位。传输策略包含全局限速与连通性检测，游戏期间控制预下载限速与自动暂停，暂存目录包含磁盘预算与任务维护（暂停、继续、取消、检查更新、预下载核对/应用/清理），并发、连接数与缓存上限已从界面和存储中移除，自动恢复与差分更新始终开启；文件页通过 `StorageBackend`（`internal/launcher/system/storage.go`）在后台统计 Oddward 自身配置与本地数据目录的真实磁盘占用，提供按类与一键安全缓存清理（背景媒体缓存、海特洛相册缩略图缓存、角色/物品图标与缩略图缓存、公告与更新缓存以及主进程经 `internal/launchlog` 写入 `%LOCALAPPDATA%\Oddward\logs` 的自动轮转脱敏运行日志，逐级拒绝符号链接与重解析点，绝不触碰数据库、已保存账号、抽卡与签到档案、自定义静态背景、相册归档副本或游戏安装目录），并显示设置与账号目录、本地数据与缓存目录、运行日志目录及游戏安装目录；关于页包含版本、检查更新和项目链接。关闭窗口默认隐藏到托盘，托盘菜单可恢复窗口、启动游戏或退出；Linux 仅在托盘面板注册后隐藏，否则回退正常退出。网络表单切换分类时保留未保存的输入。开发者状态预览通过 F8 打开。

[资源规划器](../internal/gameres/plan.go) 接收已核对的国服配置、清单和本地状态，生成本体与受管理资源组的安装计划。首装、接管、更新和预下载读取 `NTELauncher/Config/Config.ini` 中的 `ResourceTags`、目录排除和文件名映射规则；配置不存在或旧版未声明资源组时，默认管理 `baseTag`、`MoviesTag` 和 `ManageResTag`，排除 `TagPatchPaks/*`，按游戏的 `notneed.data` 和 `managerestagdelete.data` 跳过已清理资源。差分按资源组版本匹配 `lastdiff` 的 `Section`。计划区分已安装且验证通过的文件、已验证缓存、完整下载和满足能力条件的差分链，并附带同卷空间预算和逐目标回退来源。

安装记录保存已处理的资源组版本与逐路径归属（迁移 `0010_install_tags.sql`，旧记录默认为无资源组）。空闲轮询比较本体版本和官方 `BaseVerson` 中的资源组版本，未接管时只读官方本地配置。本体同版但资源组缺失或落后时也提供「更新游戏」，不提前应用未来版本的预下载。规划时对尚未纳管的同名资源按大小及 MD5 核对后复用；需替换时仅允许已映射到选中资源组的目标随事务备份和回滚。手动校验和更新清理会重新读取玩家排除名单。常规更新沿用安装分支并跟随官方迁移；在游戏设置中主动切换画质时，改按目标分支规划，提交成功后再更改当前画质、清除原分支的更新提示。

[系统适配层](../internal/launcher/system/download_backend.go) 只访问配置的官方 CDN，读取分支头 `config.xml` 时附带 `?tValue=<tick>` 与 `no-cache` 头避免边缘缓存遮蔽热更，探测对象可用性时仅对缺失资源所在的 Pak 包、当前更新可达的补丁边和独立文件发起有界 `HEAD`。包内条目的备用 CAS 只在包撤回或范围下载失败时按需请求，并使用已校验的投递清单生成范围下载任务。[下载引擎](../internal/gamedl/engine.go) 在同一个安装锁下按块持久化断点位图，使用 1 MiB 缓冲单遍同时校验分块与整文件 MD5 后发布缓存，并为每个已入库 blob 持久化 NTFS 句柄指纹（卷序列号、FileID、大小、mtime、ChangeTime、单链接约束）与首尾 8 KiB 抽样摘要（`cache/stamps.json`）；后续规划、空间估算（`Remaining`）、续传启动、预下载核对与 `StageVerify` 优先命中指纹毫秒级放行，仅对缺失或失配指纹的 blob 回退有界并发（LPT 从大到小调度）全量 MD5。在分块下载中按 250 ms 节流上报实测网速（已落盘进度仍严格按已提交分块计）。[安装事务](../internal/gameinstall/txn.go) 在单次独占租约内复用调用方通过 `TrustedBlobs` 传入且在租约下复核实时 NTFS 句柄一致的已验缓存指纹，仅对未命中指纹的候选文件与待删除旧文件执行有界并发全量 MD5 校验；复用的未变化文件与待替换旧文件优先命中已持久化的 `verify.json` 指纹账本，缺失指纹时在普通更新路径（`AllowMetadataBaseline`）下通过安全句柄 `stat(size)` 放行，并在事务内通过 NTFS 文件句柄指纹账本防止提交中篡改。旧文件在提交完成前留在同卷备份用于崩溃回滚，发布 Oddward 安装记录并同步写出仅包含已验 MD5 文件的新版 `verify.json`（未全盘核验时诚实记录 `verifyCoverage="metadata"`）后立即清理当次备份与安装内已退休的未引用缓存 blob（外置共享缓存仍保留 14 天以便复用）；既有历史保留备份（`retained/`）在到期后同样支持在 `metadata` 覆盖度下安全验证并清理。若安装目录同时存在官方启动器的 `NTELauncher/UserData/Patcher/PatcherSDK/config.xml`，更新事务发布后再尽力同步官方元数据，逐文件原子替换，先写清单再写版本配置。同步内容包括 `tmp/ResList.xml`、`tmp/lastdiff.xml`（与 `listHash` / `diffHash` 一致的 `PatcherXML0` 远端清单缓存）、`ResList.xml`（`PatcherXML0` 封装）、`config.xml`（保留限速设置并写入 `<Compressed>` / `<Encrypt>` 标记）以及共存的 `NTELauncher/ResFilesM/1289/PatcherConfig/PatcherConfig.json` 和当前画质子目录（`fhd/` 或 `hd/`）中的分支配置，不改另一个画质子目录。首装发布运行组件后也会同步已有的分支配置，不凭空创建官启用户数据。将选中的资源组版本与实际文件分别写入 `<BaseVerson>` 和 `<BaseVersion>`；同分支更新保留与目标分支 tag 模式兼容的 `<BaseVerson>` / `<BaseVersion>` 与 `<Removed>`，跨分支切换（如 `PC_150` → `PC_160_FHD`）时清理旧分支遗留 tag 元数据，避免游戏内 `PatcherSDK` 误判版本回退或官方启动器将新版文件判为损坏而删除。更新规划经 `PlanTargets` 对已有指纹快速核对、对已变指纹单文件重算、对无指纹基线按安全 `stat(size)` 毫秒级选路，不写盘且不阻塞在整盘 MD5；普通更新规划同时会自动从已陈旧、已过期、无主或已被当前正式版本覆盖（预下载版本 ≤ 目标正式版本）的预下载缓存目录按同卷原子移动吸纳可复用的已验 blob（同时清理主缓存中对应对象的冗余半成品，并保留未来更高版本或事务中的预下载目录）；只读 `TrustedTargets` 与手动「校验游戏文件」（`VerifyInstallation`）仍做严格全量核验，跨清单版本时按 `(Path, MD5, Size, Mtime, FileID)` 复用未变化文件的既有指纹。

首次下载会写入游戏资源及两份引导配置。登录与启动还需要官方运行组件（登录器可执行文件、SDK 桥、渠道配置和 patcher 元数据），这些文件不由游戏资源清单提供。[运行组件包](../internal/launcherfiles/launcherfiles.go) 在资源校验后读取厂商公开的版本清单，按逐文件 ZIP 下载 10 个必需文件并校验大小与 MD5，先暂存在下载工作目录；安装提交成功后才发布到安装目录并写入 SDK 桥指针，因此提交前不会污染目标。仓库不打包任何官方二进制。启动预检随后要求这些文件、`Config.ini` 中的 OneAppId 以及兼容的官方登录 SDK。用户可为首装选择另一块本地卷暂存下载，规划分别检查暂存卷和安装卷容量。提交把已验证文件复制到目标卷，再按同卷事务发布。跨卷暂存路径随任务保存在本地，重启会重新校验路径和清单。

[差分调度](../internal/gameres/schedule.go)按路径区分安装身份与已验预下载源。选路考虑剩余断点字节、共享输入、链就绪时间、流式校验与多路径复制，限制全局替换次数，预算不足时按串行峰值重新选择。单个补丁与整链上限各为 16 GiB，最多四步。普通本体链末步要求 `Patch.v` 等于当前 `CheckHash`。只有经官方预发布公告或 `ResConfig` 明确迁移的跨分支直达边，才允许使用旧的非空 `v`。当前投递必须通过 `listHash` 和 `diffHash` 校验，旧版本官方清单须匹配安装记录的 `listHash`，两端均为同路径本体文件，旧源在解码前全量验算。资源组仍按 `Section` 筛选。

下载计划按安装目录缓存，暂停、可重试的预下载和提交前临时失败保留所需计划。切换首装目录、放弃首装草稿、重新规划、恢复扫描、计划失效、取消、暂存完成或进入提交事务后，适配层释放旧计划。清理时按计划实例核对，避免旧任务回收新计划。

[下载流水线](../internal/launcher/system/download_pipeline.go)在安装租约内运行。规划中的安装目标扫描与提交后的官启清单同步分别按清单下标并行检查文件，最多八路，按原顺序汇总结果。事务已发布、清理证据核验通过且未设置检查点时，确认暂存目录为空可跳过逐文件删除，仍须移除目录；读取失败或有残留时沿用逐项清理。引擎将对象落盘并持久化传输状态后，通过本轮有界通道报告任务、清单与对象身份。协调器按唯一补丁依赖释放目标，保留大文件名额，其余按解锁重建量与单位剩余字节收益的几何平均数排序，共享补丁累加各链收益。网络期间单独上报重建字节和文件数，最后一批传输结束后切换到重建吞吐，再处理单文件回退。预下载收尾阶段仍可暂停，若还有延后下载的完整资源则保留网络进度。正式核对最多自动触发两轮补下载，第二轮结束后再次核对，仍需补下载时提示重新规划。预留量包括剩余下载、所有输出、共享文件副本、同时在途链的中间文件及安全余量。同一份已落盘分块只抵扣一次空间，位图填满后仍需完整校验和发布。若发布后成果事务中断，重试会先核验产物再补记成果。每次准入都用实际余量复核未落盘的下载、留存和中间文件。空间紧张时降低并发或恢复顺序重建。预下载可在同一写租约内延后无关的完整文件，先取得补丁，按补丁大小降序逐个重建并回收，再核对剩余空间。回收失败时不预支预计释放量。首装沿用原有同卷或跨卷暂存与复制预算。

Windows 前台默认从一个重建任务开始。系统确认工作卷没有寻道惩罚、供电与内存允许时可从两个任务开始。已确认 NVMe、至少八个可用逻辑处理器且补丁全部缓存时，64 MiB 至 1 GiB 的短批次可直接准入最多四个任务。历史显示相邻档提升不足 12% 时限制起始并发。预计重建至少 30 秒或已经持续 30 秒时，优先使用相同档位的持续写入样本。每 250 ms 汇总进度，每两秒根据 CPU、内存、提交余量、供电、网络和写入延迟调整准入，最多四个。正式更新在默认四文件、每文件四路时，按断点抵扣后的剩余大小选一个至少 256 MiB 的最大补丁，优先排到首位并允许七路请求，其余文件各三路，总计最多十六路。补丁范围请求结束后归还连接。调度器收紧任一限制时按普通限制准入，退出后恢复原值。重建准入和运行时检测到物理可用量或提交余量低于 64 MiB 时，取消在途私有写入并保留可恢复任务。采样不可用时保守使用单槽。同一档在持续积压且没有外部压力时两次出现超过 10% 的吞吐回退，本轮停止探测该档。长期统计在本机 `download-perf` 下保存。原 `profile.json` 继续按 1/4 权重平滑网络、校验和重建 I/O。网络至少 5 秒和 16 MiB，校验与重建至少 2 秒和 64 MiB，重叠重建按活跃时间并集累计。`windows-v2.json` 按匿名卷组合、物理盘关系、内存档位和逻辑处理器数保存有限窗口，校验、重建与跨卷首装复制分开学习，通过近期同并发、同网络重叠状态的中位数判断是否继续扩容。按实际并发边界分段，短窗口可跨任务累计。整轮重建在独立分组记录文件实际读写字节、各链最近 64 次写入的 P95 最大值和同步延迟峰值，保留原规划器的 I/O 口径。仅在现有官方节点间根据近期请求成功率和吞吐调整顺序，节点统计以序号存储。独立校验默认两个槽位，受可用处理器、内存和电源状态约束。跨卷首装只统计经校验、同步和暂存成功的副本，事务完成后才合并样本。两份文件共用写锁，合计上限 128 KiB，读取失败时采用保守初值。

差分重建使用 HDIFF13 未压缩补丁：解码前检查旧文件大小并采用 256 KiB 段缓冲、1 MiB 源读前瞻与输出缓冲，边写边流式计算产物 MD5 并经 `PublishVerified` 原子发布已验产物并记录缓存指纹，常规链省去解码前整文件重算；任何解码错误或产物 MD5 不匹配都会自动回退全量输入 MD5 核验以区分源损坏（`patch-source-mismatch`）与补丁损坏，并单文件回退完整下载。正式更新在重建后紧接的校验阶段复用本次已校验的差分目标结果，并借助缓存指纹避免重复全量重算。差分始终开启，不再提供用户开关；补丁不可用或产物校验失败时，按目标重新检查空间和完整资源来源，再通过原事务提交。预下载通过已观测的官方版本化配置路径（`<branch>/Version/Windows/version/<version>/config.xml` 与 `ResList.bin.zip`）查询并校验清单，支持独立暂存、空闲期持续轮询正式版本、按 `<ResConfig>` 跨分支迁移识别正式发布、点击「更新游戏」时自动核对/补下载/差分重建与事务提交（跨分支切换同步经事务更新 `Patch_Windows.json` 并在中断时回滚），提交完成后清理对应的预下载工作目录。在预下载、核对或补下载期间退出启动器时，启动扫描通过缓存指纹快速恢复未完成记录为 `PreloadPaused`（若全部文件已落盘则恢复为 `PreloadWaitingRelease`），保留所有已校验落盘的预下载资源，重开后点击「继续预下载」或正式发布后点击「更新游戏」均可直接复用并续传；启动扫描同样先释放滞留的预下载记录（只读扫描发现滞留时报告需要恢复而不是已清理），再优先恢复未完成的普通热更任务并保留盘上的预下载记录；续传前校验发现分支、版本或清单已陈旧的任务会标记为 `StateStale`，避免下次启动再次续传。

「提前准备游戏文件」随启动器偏好保存，默认关闭。仅用户启动预下载后，后台才会处理非 EXE/DLL 目标，优先 PAK 和 UCAS。从单槽开始，接电且 CPU 至少一半空闲、预算充足时可升至两槽。游戏启动前取消并等待在途解码释放句柄，游戏退出且预下载仍在传输时可继续准备。产物同步、验证和发布后先更新 SQLite 重建行，再把预下载记录的补丁引用转成完整文件引用。定向回收会重新检查其他任务、预下载及当前链的共享依赖。恢复时按磁盘证据重新接纳已发布产物，下次运行差分任务时在写租约内清理中断链的私有临时文件。用户发起预下载和正式补下载时，只探测计划中仍需传输的补丁，最多 64 个。仅所有官方节点均返回 404 或 410 才排除对应补丁并重算，保留原断点和已验缓存。正式补下载重新比较安装源和同分支、同路径、同资源组的已验预下载源，补下载结束后再核对正式清单。提交仍由安装事务接管。

预下载通过 GameDownloadBackend.SetGamePreloadPolicy 设置游戏期间的独立限速或暂停策略，进程监视器每秒应用。GameLimitKiB 默认为 0，表示仅沿用全局速率设置。设置正数时两项限速中较小的有效值生效。暂停只阻止新文件及新请求获得执行名额，已放行的请求继续完成，手动取消仍通过任务上下文中止等待。游戏退出解除自动限制，手动暂停的任务仍需用户恢复。

## 语音包下载与切换

「语音包管理」（`internal/voicepack`、`internal/launcher/state/voicepack.go`、`internal/launcher/system/voicepack_*.go`、`internal/launcher/voicepack_*.go`）作为独立领域能力管理《异环》国服四套语音包（中文 `zh`、日语 `ja`、英语 `en`、韩语 `ko`），不修改 `internal/gameres` 的默认 `ResourcePolicy` 及 Scene / `ManageResTag` 现有记账。

- **目录、清单与指纹缓存**：只读解密游戏目录内的 `Client/WindowsNoEditor/HT/Content/PatchPaks/resconfig.data`，按 `Sound*` 与资源前缀（`zh_`、`jp_`、`en_`、`kr_`）动态收集 `files.Windows` 并严格限定在 `TagPatchPaks/...` 下；所有文件必须全部命中官方 `ResList` 的 `ManageResTag`（优先校验本地 `PatcherSDK/ResList.xml`，缺失或不一致时通过官方 HTTPS 源拉取 `ResList.bin.zip`），同时索引顶层 `<Res>`（`SourceCAS`，保留 `Blocks`）与 `<Package><Pak><Entry>`（`SourcePakRange`，目标身份为条目自身 MD5/Size、源对象为容器 Pak 且 `Blocks` 置空），校验包条目范围并拒绝冲突重复路径。对账读取复用存放于 `app_meta`（`voicepack.stamps.<installKey>`，不升数据库 Schema）的文件指纹缓存：Windows 使用 NTFS 句柄身份（卷序列号、FileID），Linux 使用 `fstat` 的 `dev`/`ino`/`nlink`、大小、mtime、ctime 及首尾各 4 KiB 抽样摘要，两端均要求单链接并拒绝符号链接/非普通文件。未变化文件直接跳过整盘 MD5 放行，任意变更、替换、硬链接、伪造时间戳或损坏记录均自动回退完整 MD5；提交后复核与回滚删新文件始终执行完整 MD5 而不信任缓存，存在待恢复事务或锁被占用时也不写入指纹缓存。
- **下载、锁与可恢复提交**：复用 `internal/gamedl` 引擎（共享 `root/.oddward` 缓存与断点位图，支持容器 Pak 的 HTTP Range/206 按条目校验缓存，任务 `purpose = "voice-pack"`，与普通游戏更新的恢复扫描隔离）按需下载缺失/过期/损坏文件，逐文件校验大小和 MD5；下载前按防溢出的 `2*DownloadBytes + maxExistingReplace + largestDownload` 另加安全余量预检同卷可用空间。提交与切换前复用 `acquireDownloadMutation` 跨进程互斥锁与安装工作目录锁（固定 OS 线程持有互斥锁），确认 `HTGame.exe` 和官方启动器未运行，并检查 `PatchPaks/managerestagdelete.data` 未标记目标语言。待替换旧文件先备份至 `root/.oddward/voicepack-backups/<txnID>/` 并持久化记录，在替换目标文件前先把该条目标记为 `Applied=true` 写入 SQLite `voicepack_txns`（索引表为 `voicepack_installs`，迁移 `0011_voicepack.sql`），任意失败或下次持锁恢复均逆序回滚（已存在文件从备份恢复，新建文件仅在大小/MD5 匹配本次目标时删除）。`Load` 仅在存在未完成事务时非阻塞尝试获取双锁后恢复；恢复受阻时直接返回带有 `RecoveryError` 的不可用快照，跳过设置读取、文件扫描和索引更新。对账时若文件在检查后、打开前消失，按缺失处理并移除旧指纹；其他打开错误和文件身份变化仍会中止扫描。
- **安全切换与边界**：仅在目标语言文件全部校验通过且游戏关闭时修改 `GameUserSettings.ini` 中 `[/Script/HTGame.HTGameUserSettings]` 段的 `AudioCulture=` 行（保留 `Language=`、其余行原 Base64、换行风格与末尾换行状态）。Windows 读取用户级 `%LOCALAPPDATA%\HT\Saved\Config\Windows\GameUserSettings.ini`；Linux 使用启动游戏所用的 Proton 前缀（显式配置优先，否则从游戏根目录推断），在 `drive_c` 或 `pfx/drive_c` 下查找唯一的 `users/<user>/AppData/Local/HT/Saved/Config/Windows/GameUserSettings.ini`，找不到或存在多个用户设置、路径含符号链接时失败关闭并禁用切换。修改前备份至 Oddward 数据目录 `voicepack-backups/<txnID>/`，Windows 使用 `MoveFileEx`、Linux 使用同目录 rename 后对目录 `fsync` 原子替换，随后重新解密核对，失败立即恢复备份。目录/设置无法解密、段或键异常、文件不完整、存在删除标记、游戏运行中或存在不可恢复事务时均失败关闭；第一版不提供删除语音包功能，也不写 `managerestagdelete.data`。

## 自更新

Windows 和 Linux 发行版通过 `selfupdate.Updater.Check` 读取 `https://dl.oddward.org/updates/latest.json`。[Worker](../web/cdn/origin.ts) 将大陆请求重定向到 EdgeOne。全球入口与大陆回源都从 GitHub Latest 读取 `update.json` 和 `update.json.sig`，将两份原文按 `manifest`、`signature` 字符串成对缓存 120 秒。大陆重定向地址中的时间段每 120 秒更新一次，避免共享节点延长缓存期。回源允许当前和上一个时间段，跨边界的请求也能完成。客户端拆开响应后用内置公钥验证清单原文，再校验仓库和版本。连通性诊断探测同一首选入口。

Windows 的正式版更新包地址由已验签的版本、包摘要和文件名构造，沿用官网下载镜像的对象键。清单或 ZIP 获取、校验失败时依次尝试 `?mirror=global` 和 GitHub Releases。每次尝试单独验证，ZIP 连续 25 秒无进度会切换线路。用户取消或本地文件写入失败时停止。手动启用 GitHub 镜像时，清单和包直接使用交给 `netcfg` 改写的 GitHub 地址。

两个平台共用更新提示、忽略版本和公告偏好。Linux 发行构建注入 `main.linuxRelease=1`，仅向更新器传入版本号。`UpdateState.External` 隐藏 Windows ZIP 大小，将下载操作转到已验签版本的 GitHub 发行页。随包公告相对于可执行文件位于 `../share/doc/oddward/release-notes.md`，插画使用 XDG 缓存。获取其他版本的公告失败时使用其已验签摘要。

Windows 正式安装按版本目录存放文件。更新先验签、逐文件校验，再完成可恢复的版本切换。启动桩在新版首次启动时监测进程退出和 `.healthy` 标记。若在等待期内先检测到异常退出，则标记新版失败并尝试上一个可用版本。

Windows 安装版从已有的 Schema 8 至 13 升到 14 时，先应用新增表、索引和带默认值的列，保留原 `user_version`。首帧写入 `.healthy` 成功后，`ConfirmSchema` 再核对迁移记录并提交版本号。首帧前回退的 SQLite 旧版直接读写同一个库。重新升级时，已校验的脚本会跳过，回退期间的修改也会保留。仅使用 JSON 的更早版本通过镜像与导入器交换数据。新库、开发构建和 Linux 直接提交数据库版本号。

状态层分别记录后台检查发现的版本和用户正在阅读的公告。检查完成时保留当前正文。重新请求公告时清空旧正文、来源和版本数，按请求编号接收结果。加载新版详情期间显示该版本的签名摘要。

更新公告展示与验签严格解耦：`update.json` / `update.json.sig` 继续保持 Schema 1（`notes` 字段保持纯文本摘要以向后兼容旧版自更新弹窗），同时支持居中宽屏双栏（发现新版本）与单栏（升级后首次启动「最近更新内容」及「关于 → 更新日志」）原生 MyGo `ui/markdown` 渲染。公告文本优先通过 `internal/selfupdate.NotesClient` 按 `(from, to]` 区间从 GitHub Releases API 聚合多版本 Markdown，失败或限流时自动回退至走 `netcfg` 镜像的 `release-notes.md` Release 资产、版本目录内随包校验安装的 `release-notes.md` 以及已验签的 `update.json` 摘要；插画图片经仓库白名单 HTTPS、`netcfg` 与 `internal/imagecheck` 校验后缓存于 `%LOCALAPPDATA%\Oddward\cache\release-notes` 并以限高 `contain` 框呈现。窗口线程按最近使用顺序缓存至多 8 个插画槽，插画解码长边限制为 1280 像素。MyGo 管理的图片加载会响应文档取消信号，视图卸载时调用 `ClearImages`。关闭更新弹窗或释放窗口时取消加载并清空插画缓存。公告内的 `#` 锚点由 MyGo 滚动到对应标题，正文与插画署名的外链仅允许通过启动器打开 HTTP 或 HTTPS 地址。升级后首次展示与开关状态写入既有 `app_meta` 表，不升数据库 Schema 版本以保持回退兼容。

开发构建或未配置更新公钥时禁用更新（仍可在关于页查看更新日志）。镜像仅影响下载地址，不跳过签名、哈希或路径检查。签名私钥不进入源码和构建输出。

## 官网与文档站

官网和文档站使用独立的 React 和 TypeScript 前端。入口 [web/src/main.tsx](../web/src/main.tsx) 按域名选择首页或文档，文档以 `#docs/文章/小节` 定位。使用指南和开发指南分别维护在 `articles.ts`、`development.ts`，目录、页内导航和本地搜索共用这两份数据。开发教程的示例和源码链接固定到讲解的版本。

[Website 工作流](../.github/workflows/website.yml) 收到正式版的 `release.published` 事件后，通过 `workflow_dispatch` 触发 `main` 上的构建。只有触发任务持有 `actions: write`。草稿和预发布跳过此步骤。主线相关改动、发布分支 `pages` 的推送和手动部署复用同一流程，发布构建串行执行。

每次 CI 构建先运行 [bun run sync](../web/release.ts)，核对 GitHub Latest 的正式版标签、发行页、Windows 自更新 ZIP 和五种安装包的实际下载地址。优先同步自更新 ZIP，下载菜单只展示五种安装包。脚本从发行公告读取插画署名，按版本匹配仓库内的封面，把结果原子写入忽略的 `artifacts/website/release.ts`。两站共享这份静态数据。本地开发首次缺少数据时自动生成，后续运行 `bun run sync` 刷新。

[下载镜像](../web/mirror.ts) 的对象键为 `releases/vX.Y.Z/<SHA-256>/<文件名>`。同一版本替换附件会生成新地址。`main` 和 `pages` 部署时，只有同步步骤接收 R2 配置。遇到缺失的对象，脚本从 GitHub 下载并核对长度和 SHA-256，用 Bun 的 S3 客户端写入 `oddward-dl`。PR 和未配置密钥的本地构建只读取公开文件。脚本逐包下载两条线路的文件，按 GitHub 发布摘要校验后再生成链接。大陆线路校验失败时该包固定走全球线路，全球线路不可用或缺少摘要时使用 GitHub 原始地址。

官网与文档站将校验通过的五种安装包链接改为 `https://api.oddward.org/v1/download/releases/…`，保留完整对象键和可选的 `?mirror=global`。OddwardCloud 按 UTC 日、版本和平台记录发起次数并以 302 跳转到原镜像。发布官网前先上线该入口。回退到 GitHub 的链接直接使用附件地址，归入 GitHub 下载量。镜像校验和签名更新包沿用原地址，后台另行汇总更新器的 CDN 请求及 GitHub ZIP 计数。

- `dl.oddward.org` 是 R2 自定义域名。Cloudflare 缓存规则只匹配该域名的 `/releases/`，成功响应的边缘缓存期为一年，304 沿用缓存策略，其他 3xx 和错误响应不缓存。
- Cloudflare 单条重定向规则将这个前缀下来自 `CN` 的请求用 302 转到 `https://download.nerv-base.com/oddward` 加原路径。查询串 `mirror=cn` 或 `mirror=global` 可分别指定大陆或全球线路，重定向时丢弃查询串。
- 腾讯云 EdgeOne 从 `origin-dl.nerv-base.com` 回源。[回源 Worker](../web/cdn/origin.ts) 在共享域名接管 `/oddward/releases/*` 和 `/oddward/updates/*`，在 `dl.oddward.org` 接管 `/updates/*`。安装包和 ZIP 保留分段与条件请求头，通过 `?mirror=global` 读取同一份 R2 对象，避免循环跳转。修改 Worker 时，在 `web/cdn` 下执行 `bun install --frozen-lockfile --ignore-scripts`、`bun run cf deploy --dry-run` 和 `bun run cf deploy`。

Windows 作业先严格检查 TypeScript，再通过 `scripts/go.ps1` 运行三个使用合成数据的原生渲染测试。预览保存在忽略的 `artifacts/website/screens/`。Bun 将站点和资源输出到 `web/dist/`。PR 验证到浏览器测试，部署分支通过所有检查后再发布到 `oddward.org`。

GitHub Pages 为每个仓库配置一个域名。文档域名 `docs.oddward.org` 由 [oddward-docs](https://github.com/nerv-base/oddward-docs) 的 `main` 分支根目录托管，内容来自 [web/docs/](../web/docs/)。它从官网加载固定入口 `site.js`、`site.css` 和图标，插图路径相对脚本解析。文档内容随官网同步更新。若修改入口 HTML 或 CNAME，同步更新该仓库的对应文件。Cloudflare 根域使用指向 GitHub Pages 的 A 记录，文档子域通过 CNAME 指向 `nerv-base.github.io`，均为仅 DNS 模式。

## 依赖与许可

回源 Worker 使用标准 Fetch API。单独部署时使用的 Cloudflare CLI 1.3.0 和 Wrangler 4.177.0 均采用 MIT 或 Apache-2.0，版本固定在 [web/cdn/package.json](../web/cdn/package.json) 与对应的 bun.lock。

网站使用 Bun 1.4.5，直接依赖锁定在 [web/package.json](../web/package.json)，传递依赖锁定在 [web/bun.lock](../web/bun.lock)。React、Motion、Base UI、Radix UI、Bklit UI、Kubai Icons 和 NumberFlow 采用 MIT，highlight.js 采用 BSD-3-Clause，Fontsource 的 Barlow、Fraunces 与 IBM Plex Sans 采用 OFL-1.1，TypeScript 7.1.2 和 Playwright Core 采用 Apache-2.0，Bun、React 和 React DOM 的类型声明采用 MIT。网站构建和部署所用的 setup-bun、upload-pages-artifact、deploy-pages 采用 MIT 并固定到提交。构建按实际打包依赖收集声明，连同 Sunbeam、Motion Primitives 和 coss ui 许可输出为 `THIRD_PARTY_NOTICES.txt`。

`release.yml` 统一解析版本和公告，Windows 签名步骤独占更新私钥。Linux 构建复用 `linux.yml`。汇总作业用 `actions/download-artifact` v8.0.2（MIT，工作流固定到提交）取回两端产物，使用 `updatesign verify` 和客户端解包逻辑复核签名、摘要、更新包及逐文件哈希，核对 Linux 四包清单与随包公告，生成跨平台校验清单。仅创建草稿的作业具有仓库写权限。

`scripts/stage-linux.sh` 在 Linux 上统一编译启动器和 Proton 助手，按 `licenses/SOURCES.json` 的原始 SHA-256 校验并复制许可证。`scripts/package-linux-native.sh` 在加入私有库前用 dpkg-deb 和 rpmbuild 打包，`oddward-bin` 从 tar.gz 提取同一组程序和应用数据。`oddward` 的源码配方从对应源码归档重新执行暂存脚本。四个原生包都使用系统 GTK ≥ 4.6 和 Vulkan 加载器，将主程序与助手分别安装到 `/usr/bin/oddward` 和 `/usr/lib/oddward/cnhelper.exe`，许可位于 `/usr/share/licenses/oddward/`。DEB、RPM 用 `~` 标记预发行版，Arch 用紧跟补丁号的 `pre.` 前缀，让同版本的正式包可以直接升级覆盖预发行包。

Linux 便携包由 `scripts/build-linux.sh` 从同一份目录生成。`packaging/linux/gtk.lock` 固定 36 个二进制包、SHA-256 和 38 个库名。[Debian 快照](https://snapshot.debian.org/package/glib2.0/2.88.3-2/) 的 glib2.0 2.88.3-2（LGPL-2.1-or-later）提供 GLib、GObject、GModule 和 GIO，包含 GStreamer 所需的 `g_sort_array` 与 libnice 0.1.24 所需的 `g_ip_tos_message_get_type`，同时兼容 glibc 2.38。其余包取自 [Ubuntu 快照](https://snapshot.ubuntu.com/ubuntu/20261227T000000Z/)，libmount、libblkid 2.41 来自 Questing，GTK 4.14.5（LGPL-2.1-or-later）等来自 Noble。libatomic 的许可声明与 GCC 运行库例外 3.1 来自同版本的 gcc-14-base。私有库的 RUNPATH 指向 `$ORIGIN`。

便携包在链接时写入备用 GTK 相对路径。`cmd/launcher` 在进入主窗口、登录或密码窗口前通过独立子进程试加载 GTK，避免探测时加载的旧库占用同名符号。MyGo 的无障碍桥接依赖 GTK 4.14 引入的 `GtkAccessibleText`，因此便携包仅在系统 GTK 达到 4.14 时使用系统 GTK。系统 GTK 加载失败时先试系统 GIO 与包内 GTK 组合，立即解析动态符号，兼容时保留系统 GLib 供 GStreamer 使用。系统 GTK 过旧、组合不兼容或探测超时（5 秒）时整组回退到包内库。`AppRun` 清除镜像定位变量，Proton 和游戏沿用宿主库搜索环境。

整组回退时，外部 GStreamer 插件扫描器无法使用启动器已加载的 GIO。启动器在 MyGo 初始化 GStreamer 前调用 `gst_registry_fork_set_enabled(0)`，让依赖 GIO 的格式识别与解码插件在本进程内扫描。系统 GStreamer 为可选依赖，两个使用系统 GLib 的路径沿用默认扫描方式。

Ubuntu 的 GIO 和 libmount 都直接依赖 libselinux，便携包内置 libselinux（公有领域）、PCRE2（BSD-3-Clause，含二进制库例外）、libmount 和 libblkid（LGPL-2.1-or-later），以及 libffi、liblzma、Zstandard 和 zlib。各包许可详见 `share/licenses/<包名>/copyright`。验包脚本检查主程序和所有私有库的 ELF 依赖，宿主只提供基础 ABI、字体和图形栈。

AppImage 使用 [Type 2 runtime 20251108](https://github.com/AppImage/type2-runtime/tree/dd6cebedcbddde9c82f89b011e8e1d40b6e43868)（MIT，含静态依赖声明），构建脚本校验 x86_64 运行时的 SHA-256。`share/licenses/` 包含 Oddward 许可、依赖清单、Debian 和 Ubuntu 各包的 `copyright` 与通用许可证全文，镜像另含 `appimage-runtime.LICENSE`。

导航和通用操作采用 [Kubai Icons v0.28.2](https://github.com/kubai087/kubai-icons/tree/fafae2d25182d45076f64ebd2a4e7994e7406f54/packages/mygo) 的静态线稿。图标的 MIT 声明来自 packages/mygo/licenses/kubai-icons.txt，由 licenses/SOURCES.json 固定来源和摘要并随程序分发。

Go 模块固定在 `go.mod` / `go.sum`。其中 [MyGo v1.0.0-beta.20](https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.20) 采用 MIT 许可，内嵌的 `internal/shader` 和 `internal/shaderir` 采用 Apache-2.0 许可。当前主要依赖为 MyGo、purego、go-text/typesetting、Linux Secret Service 使用的 `github.com/godbus/dbus/v5`、golang.org/x 系列包，以及纯 Go 的 `modernc.org/sqlite`（静态链接 SQLite，不需要额外的 DLL 或运行库）。

版本、来源和完整声明统一维护在 [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md) 与 `licenses/`。新增依赖前需核对许可证；发行构建会携带这些声明。官方游戏 SDK 与媒体不纳入源码或发行包。

## 静态检查

Linux CI 在 Ubuntu 上使用 Pango/Cairo、DejaVu 和 Noto CJK（SIL OFL 1.1）进行无窗口渲染测试。`go test -count=1 ./...` 和 `go vet ./...` 由 Go 按目标平台选择包。Windows 专用的 `cmd/stub` 和 `cmd/cnhelper` 由 Windows CI 覆盖。

Windows CI 的测试与安装器构建分别缓存 Go 编译产物。测试任务按官方 SHA256 校验 Go 压缩包，直接在 runner 工作盘解压，用 actions/cache v6.1.0（MIT，工作流固定提交）缓存编译产物和模块。测试临时文件也在工作盘。Go 按默认并发度优先调度安装、系统适配、下载、UI 和账号包，并对完整包列表去重。每个测试进程首次调用 `dbtest.Open` 时执行迁移、关闭空库并读取快照，之后每次调用都把快照写入独立的临时文件。验证首次迁移或重开已有数据库时使用 `dbtest.OpenAt`，直接走生产打开流程。

仅在使用 `scripts/go.ps1 test -race` 时为 Windows 竞态检测开启 cgo，常规测试和发行构建保持纯 Go。

常规测试命令见 [CONTRIBUTING.md](../CONTRIBUTING.md)。结构调整或删除代码时，使用固定工具版本补充检查：

```powershell
pwsh -File scripts/go.ps1 run honnef.co/go/tools/cmd/staticcheck@v0.8.2 -checks=U1000,SA*,S1* ./...
pwsh -File scripts/go.ps1 run golang.org/x/tools/cmd/deadcode@v0.52.0 -test ./...
pwsh -File scripts/go.ps1 mod tidy
```

分析结果需要结合入口与测试用途判断；不要仅凭工具报告删除被其他入口使用的代码。
