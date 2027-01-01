import type { Article, ArticleGroup } from './articles';
import { repo } from './links';
import undoExample from './undo_deadline_test.go.txt' with { type: 'text' };

// 源码链接固定到正文讲解的版本，后续主分支移动时仍能对照代码。
const tree = repo + '/blob/v1.0.0/';

function file(path: string, label: string) {
  return '<a href="' + tree + path + '">' + label + '</a>';
}

function commands(lines: string[], language: 'PowerShell' | 'Go' | 'Bash' = 'PowerShell') {
  const text = lines.join('\n').replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;');
  return '<pre data-language="' + language + '"><code>' + text + '</code></pre>';
}

function output(expected: string) {
  return '<div class="result"><b>预期输出</b><samp>' + expected + '</samp></div>';
}

function table(columns: string[], rows: string[][], style = '') {
  const header = columns.map(name => '<th scope="col">' + name + '</th>').join('');
  const body = rows.map(([name, ...cells]) => {
    const data = cells.map(cell => '<td>' + cell + '</td>').join('');
    return '<tr><th scope="row">' + name + '</th>' + data + '</tr>';
  }).join('');
  return '<table class="' + style + '"><thead><tr>' + header + '</tr></thead><tbody>' + body + '</tbody></table>';
}

const introduction: Article[] = [
  {
    id: 'build', title: '从源码构建',
    intro: '在 Windows 上跑通第一个测试，编译 Oddward 1.0，然后用独立的数据目录启动开发版。整个过程只需要源码和编译工具。',
    sections: [
      ['setup', '准备 Windows 开发环境',
        '<p>在 Windows 10 或 11 x64 上安装 Git、PowerShell 7 和 <a href="https://go.dev/dl/">Go 1.27.3 windows/amd64</a>。MyGo Native UI 由 Go 模块管理。制作安装器时才需要 Inno Setup 6。</p>' +
        commands(['git clone --branch v1.0.0 https://github.com/nerv-base/Oddward.git', 'Set-Location Oddward']) +
        '<p>Git 检出的是发布标签，看到 <code>detached HEAD</code> 属于正常情况。本文的源码链接都指向这个版本。要提 PR，请先<a href="#docs/contribute/changes">从主分支开始</a>。</p>' +
        '<p>如果你已经能编译项目，可以直接<a href="#docs/playtime-dev">写一条撤销测试</a>，或<a href="#docs/testing/preview">用合成数据渲染界面</a>。Linux 开发者可跳到<a href="#docs/build/linux">原生构建</a>。</p>'],
      ['toolchain', '确认脚本使用的 Go',
        '<p>在仓库根目录打开 PowerShell 7。后面的 Windows 命令都从这里执行。</p>' +
        commands(['pwsh -File scripts/go.ps1 version', 'pwsh -File scripts/go.ps1 env GOOS GOARCH CGO_ENABLED']) +
        output('go version go1.27.3 windows/amd64\nwindows\namd64\n0') +
        '<p>' + file('scripts/go.ps1#L10', 'go.ps1') + ' 优先使用 <code>.tools/go1.27.3/go/bin/go.exe</code>，否则在 PATH 中查找指定版本。脚本在本次调用中固定编译目标，默认关闭 cgo。版本或架构不符时，先<a href="#docs/debug/toolchain">核对工具链路径</a>。</p>'],
      ['tests', '运行第一个测试',
        '<p>这个用例模拟删除会话 17，再分别尝试撤销、重复点击和到期后点击。时钟由事件传入，用例可以立即覆盖十秒的撤销期限。</p>' +
        commands(['pwsh -File scripts/go.ps1 mod download', "pwsh -File scripts/go.ps1 test -count=1 -v ./internal/launcher/state -run '^TestUndoFinishedPlayTime$'"]) +
        output('=== RUN   TestUndoFinishedPlayTime\n--- PASS: TestUndoFinishedPlayTime (0.00s)\nPASS') +
        '<p>用时因机器而异。看到测试名和 <code>PASS</code> 就可以继续。只有包名和 <code>ok</code> 时，检查是否有<a href="#docs/debug/filter">筛选条件未命中</a>的提示。' + file('internal/launcher/state/interaction_test.go#L18', '阅读测试') + '</p>'],
      ['launcher', '编译开发版',
        commands(['pwsh -File scripts/build-launcher.ps1', 'Get-ChildItem artifacts/native-launcher']) +
        '<p>构建成功后，最后一行 <code>Built</code> 给出输出位置和 SHA-256。目录里应有 <code>oddward.exe</code> 和 <code>licenses/</code>。前者直接运行 <code>cmd/launcher</code>，后者包含随程序分发的许可声明。</p>' +
        '<p>这个命令省略了 <code>-Version</code>，开发版会跳过更新检查，默认也没有配置遥测接收地址。需要验证启动桩和版本目录时，参见<a href="#docs/packaging/stage">检查安装布局</a>。' + file('scripts/build-launcher.ps1', '构建脚本') + '</p>'],
      ['isolation', '用独立目录启动',
        '<p>先从系统托盘退出正在运行的开发版，再用下面的命令创建测试档案。<code>Join-Path</code> 从当前目录生成绝对路径，便于从不同终端重复打开同一个档案。</p>' +
        commands(["$previewDir = Join-Path $PWD 'artifacts/dev-profile'", 'New-Item -ItemType Directory -Force $previewDir | Out-Null', '& ./artifacts/native-launcher/oddward.exe -data-dir $previewDir']) +
        '<p>首次启动后，先确认已生成 <code>artifacts/dev-profile/oddward.db</code>。如果文件或窗口没有出现，先<a href="#docs/debug/profile">排查启动问题</a>。确认后切换外观，从托盘退出，再运行最后一行，检查外观设置是否保留。</p>' +
        '<p class="notice"><strong>隔离范围</strong>　<code>-data-dir</code> 指定启动器数据库、配置和缓存的位置。若要验证游戏文件写入，另备独立可写副本。界面预览可以直接使用合成数据。</p>'],
      ['linux', '在 Linux 编译',
        '<p>在 Linux x86_64 准备 Go 1.27.3 与 GTK 4，在仓库根目录执行以下命令。第一条生成本机程序，第二条交叉编译 Proton 前缀中使用的 Windows 登录助手。</p>' +
        commands(['GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o oddward-linux ./cmd/launcher', 'GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H=windowsgui" -o cnhelper.exe ./cmd/cnhelper'], 'Bash') +
        '<p>将两个产物放在同一目录。运行启动器主界面需要 GTK 4，启动游戏还需要<a href="#docs/linux/proton">本机 Proton</a>。需要可分发包时请用<a href="#docs/packaging/linux">统一打包脚本</a>。</p>'],
    ],
  },
  {
    id: 'architecture', title: '源码地图与数据流',
    intro: '用户点了「删除」，为什么下一步只出现确认框？用这次点击找到负责做决定的代码，再沿着请求追到 SQLite 和统计面板。',
    sections: [
      ['entry', '先选对进程',
        '<p>开发版从 ' + file('cmd/launcher/main.go', 'cmd/launcher') + ' 开始。这里解析参数、打开数据库，把具体的系统服务传给界面，然后创建 MyGo 原生窗口。调试主窗口时，把断点放在这个入口或它调用的代码里。</p>' +
        '<p>Windows 安装版先运行 ' + file('cmd/stub/main.go', 'cmd/stub') + '。启动桩选择可用的版本目录，拉起 <code>oddward-launcher.exe</code>。如果问题发生在版本选择或首帧回退，先读<a href="#docs/storage/schema">安装版的启动顺序</a>。</p>' +
        '<p>登录窗口有独立的进程。Windows 使用 <code>--cnlogin-ui</code>，Linux 原生界面通过 Proton 运行 <code>cmd/cnhelper</code> 构建的助手。</p>'],
      ['layers', '按改动找代码',
        '<p>以 <code>internal/</code> 为起点。窗口层定义它所需的最小接口，<code>launcher/system</code> 实现接口，产品入口把二者接起来。这样测试就能给同一个窗口换上可控的后端。</p>' +
        table(['想改什么', '从哪里读起'], [
          ['何时允许撤销', file('internal/launcher/state/playtime.go#L315', 'launcher/state') + ' 用当前模型和事件做判断。时钟由 <code>Event.Now</code> 传入，规则可在单个线程中重放。'],
          ['点击和布局', file('internal/launcher/playtime_dialog.go#L1167', 'launcher') + ' 负责绘制和派发事件。后台结果也要回到 UI 线程，才能更新窗口。'],
          ['调用哪个后端', file('internal/launcher/system/playtime_backend.go#L182', 'launcher/system') + ' 把界面的删除操作接到存储服务。在这里传递取消信号和转换数据。'],
          ['删除如何落盘', file('internal/playtime/store.go#L305', 'playtime') + ' 持有数据规则和 SQL。这里可以直接用临时数据库测试，无需创建窗口。'],
        ]) +
        '<p>例如要让确认框显示本次游玩时长，先检查已有快照能否提供数值。已有数据交给视图格式化。需要新增读取时，通过界面接口请求数据，保持 <code>state</code> 对 MyGo、数据库和后台任务的独立性。</p>'],
      ['events', '跟踪一次删除',
        '<p>' + file('internal/launcher/state/model.go#L152', 'Event') + ' 表示已经发生的事，' + file('internal/launcher/state/model.go#L339', 'Model') + ' 保存当前状态，' + file('internal/launcher/state/model.go#L260', 'Effect') + ' 描述下一步需要执行的工作。可以从一次操作产生的 Effect 判断它走到了哪里。</p>' +
        '<ol><li><strong>点删除。</strong> ' + file('internal/launcher/shell.go#L354', 'Shell.Dispatch') + ' 把 <code>PlayTimeRequestDelete</code> 交给 ' + file('internal/launcher/state/model.go#L427', 'Reduce') + '。它只记下待确认的会话编号。此时取消，数据库不会收到请求。</li>' +
        '<li><strong>点确认。</strong> 状态层设置 <code>Busy</code>，递增操作编号，返回 <code>EffectPlayTimeDelete</code>。' + file('internal/launcher/shell.go#L432', 'Shell.apply') + ' 把任务交给 ' + file('internal/launcher/playtime_shell.go#L51', 'applyPlayTimeEffect') + '。</li>' +
        '<li><strong>等待写入。</strong> 后台任务带着 context 调用存储服务。' + file('internal/launcher/playtime_shell.go#L67', 'postPlayTime') + ' 把结果和原操作编号送进有界通道。用户在此期间仍能操作窗口。</li>' +
        '<li><strong>刷新统计。</strong> UI 线程在 ' + file('internal/launcher/playtime_shell.go#L199', 'syncPlayTime') + ' 取出结果并再次派发。编号匹配时，删除成功事件会解除忙碌、开放撤销并请求新快照。</li></ol>' +
        '<p>如果数据库已经写入，界面却还在等待，从<a href="#docs/debug/busy">核对两个请求编号</a>开始。如果模型已更新，检查 ' + file('internal/launcher/reactive.go', 'reactive.go') + ' 中对应区域的信号。</p>'],
      ['ui', '修改原生界面',
        '<p>颜色、尺寸和间距集中在 ' + file('internal/launcher/view.go', 'view.go') + '，按钮和开关复用 ' + file('internal/launcher/controls.go', 'controls.go') + '。版本主视觉会变，使用 <code>s.tone()</code> 获取强调色，用 <code>s.onTone()</code> 设置强调色上的文字。</p>' +
        '<p>文案以简体中文为回退，翻译位于 <code>internal/uitext/locales</code>。先翻译模板，再填入数量或名称。交互元素要有无障碍名称和角色，便于<a href="#docs/testing/ui">按用户的操作方式测试</a>。</p>' +
        '<p>电台唱片和波形的时序见 ' + file('internal/launcher/station_motion.go', 'station_motion.go') + '。检查减少动态效果时的最终帧、高对比度下的文字和减少透明度时的不透明背景。</p>'],
    ],
  },
];

const testing: Article[] = [
  {
    id: 'playtime-dev', title: '给撤销操作写边界测试',
    intro: '删除一条游玩记录后，可以在 10 秒内撤销。恰好第 10 秒点下去，应该恢复吗？这篇练习用两次只差一纳秒的点击验证截止条件。',
    sections: [
      ['rules', '先写下两次点击的结果',
        '<p>准备好<a href="#docs/build/toolchain">工具链</a>后，在 <code>internal/launcher/state/</code> 中新建 <code>undo_deadline_test.go</code>。测试从删除成功、面板仍打开的状态开始。会话 17 的截止时刻记作 <code>deadline</code>。</p>' +
        table(['点击时刻', '期望发出的请求', 'Busy'], [
          ['提前 1 纳秒', '一次，恢复会话 17', '<code>true</code>'],
          ['恰好到期', '零次', '<code>false</code>'],
        ]) +
        commands(undoExample.trimEnd().split('\n'), 'Go') +
        '<p><strong>为什么两次都传入 m？</strong> 第一次调用返回的 <code>pending</code> 已处于忙碌状态。用它做第二次点击，即使去掉时间检查，忙碌检查也会挡住请求，测试仍会通过。复用初始模型，才能让时间成为唯一变量。</p>'],
      ['run', '让测试失败一次',
        commands(["pwsh -File scripts/go.ps1 test -count=1 -v ./internal/launcher/state -run '^TestPlayTimeUndoAtDeadline$'"]) +
        output('=== RUN   TestPlayTimeUndoAtDeadline\n--- PASS: TestPlayTimeUndoAtDeadline (0.00s)\nPASS') +
        '<p>v1.0.0 已实现这条规则。要检查断言能否抓住错误，在刚建的测试文件中把第二次点击的 <code>e.Now = deadline</code> 换成下面这一行。</p>' +
        commands(['e.Now = deadline.Add(-time.Nanosecond)'], 'Go') +
        '<p>再跑一次。现在两次点击都在有效期内，第二次也会发出请求，测试应报「恰好到期仍发出请求」。把这一行改回去，确认测试恢复通过。</p>' +
        '<p>想知道实际用户是怎样进入这个初始状态的，可以继续跟踪下面的删除流程。' + file('internal/launcher/state/interaction_test.go#L18', '仓库里的完整交互测试') + '</p>'],
      ['reduce', '截止时间从哪一刻算起',
        '<p>确认删除后，' + file('internal/launcher/playtime_shell.go#L112', 'beginPlayTimeDelete') + ' 先记录 <code>started</code>，再调用后端。成功事件携带这个开始时间。' + file('internal/launcher/state/playtime.go#L331', 'PlayTimeDeleted') + ' 核对操作编号，把会话编号保存到 <code>UndoID</code>，把开始时间加十秒写入 <code>UndoUntil</code>。</p>' +
        '<p>假设操作在 12:00:00 开始，界面在 12:00:02 收到结果。此时还剩 8 秒。' + file('internal/launcher/state/playtime.go#L315', 'PlayTimeUndo') + ' 要求面板打开、操作空闲、会话编号有效、事件时间非零，并且严格早于 12:00:10。</p>'],
      ['effect', '请求发出后谁做最后判断',
        '<p><code>EffectPlayTimeUndo</code> 只说明界面接受了点击。请求排队时可能跨过截止时间。' + file('internal/launcher/system/playtime_backend.go#L191', 'UndoDelete') + ' 进入存储层后，' + file('internal/playtime/store.go#L353', 'UndoDeleteSession') + ' 再读删除标记，遇到 <code>nowNS &gt;= undoUntil</code> 就拒绝恢复。</p>' +
        '<p>删除时写进 <code>playtime_session_deletions</code> 的标记会随数据库保留。进程重启后，' + file('internal/playtime/store.go#L443', 'PendingUndo') + ' 可以找回仍在有效期内的操作。</p>' +
        '<p class="notice">调整撤销期限时，一起检查状态层的 <code>UndoUntil</code> 和存储层的 <code>UndoWindow</code>。后台的 <code>context.WithTimeout</code> 也用了十秒，它控制单次 I/O 最长等多久。</p>'],
      ['verify', '核对统计、导出和重启',
        '<p>' + file('internal/launcher/system/playtime_backend_test.go#L304', '系统层用例') + ' 准备两条已结束的记录，时长分别为 75 和 30 分钟。删掉较短的一条，五秒后撤销。用同一批记录对照汇总和导出，能发现列表已经刷新、总数却没变的问题。</p>' +
        table(['检查点', '总时长', 'JSON 总秒数', '记录数'], [
          ['删除后', '75 分钟', '4500', '1'],
          ['撤销后', '105 分钟', '6300', '2'],
        ], 'numbers') +
        commands(["pwsh -File scripts/go.ps1 test -count=1 -v ./internal/launcher/system -run '^TestPlayTimeBackendSoftDeleteUndo'", "pwsh -File scripts/go.ps1 test -count=1 -v ./internal/playtime -run '^TestStoreSoftDeleteUndoExpirySurvivesRestart$'"]) +
        '<p>第一组还会检查删除后 CSV 只剩一条记录，以及重建后端后能否撤销。第二组用临时数据库验证重开后的到期行为。若只有第二组失败，从存储层的时间比较和删除标记查起。</p>'],
    ],
  },
  {
    id: 'testing', title: '测试与界面预览',
    intro: '先用一个小用例重现问题，再把验证范围扩大到相邻模块。这里用外观设置和时长面板举例，所有命令都从仓库根目录运行。',
    sections: [
      ['target', '选第一个测试',
        table(['遇到的问题', '先验证什么'], [
          ['按钮何时可点', '在 <code>internal/launcher/state</code> 中构造事件，断言模型和请求数量。参见<a href="#docs/playtime-dev">撤销练习</a>。'],
          ['开关被遮挡', '在 <code>internal/launcher</code> 用测试窗口重放点击，检查元素位置与无障碍角色。参见<a href="#docs/testing/ui">外观设置</a>。'],
          ['数据和导出不一致', '在 <code>internal/launcher/system</code> 让同一份数据经过加载与导出。参见<a href="#docs/playtime-dev/verify">时长统计</a>。'],
          ['升级后退回旧版', '在 <code>cmd/launcher</code> 通过临时安装目录验证选版和旧版写入。参见<a href="#docs/storage/rollback">回退用例</a>。'],
        ]) +
        '<p>修复前记下哪条行为断言失败。用 <code>-count=1</code> 重新执行测试，用 <code>-v</code> 检查目标用例确实运行。若输出停在依赖下载或编译错误，先<a href="#docs/debug">排查环境</a>，再复现行为。</p>'],
      ['ui', '在窗口里找到外观开关',
        '<p>打开 ' + file('internal/launcher/station_test.go#L36', 'TestStationSettings') + '。这个测试只需要一份合成角色数据和一个 1280 × 720 的 MyGo 测试窗口。</p>' +
        commands(["pwsh -File scripts/go.ps1 test -count=1 -v ./internal/launcher -run '^TestStationSettings$'"]) +
        '<ol><li><code>ui.NewTester</code> 载入真实视图。按名称依次点击「启动器设置」和「外观」。若报「外观选项不可用」，先检查入口能否点击。</li>' +
        '<li><code>tt.Advance(time.Second)</code> 推进测试时钟，等页面切换完成。</li>' +
        '<li><code>AccessByRole</code> 查找名为「隐藏首页公告」的开关。若文本可见却报「缺少公告开关」，检查控件角色是否为 <code>ui.RoleSwitch</code>，再核对无障碍名称。</li></ol>' +
        '<p>这个测试验证开关能被找到。若要验证开关生效，继续点它并断言模型变化。若要排查遮挡，再断言窄窗口下的边界和关键像素。</p>'],
      ['preview', '渲染海特洛电台',
        '<p>在同一个 PowerShell 窗口执行整段命令。' + file('internal/launcher/station_test.go#L94', 'TestRenderStation') + ' 直接写入指定目录，因此需要先建目录。下面的命令会在运行后恢复原来的环境变量。</p>' +
        commands([
          '$oldStation = $env:ODDWARD_STATION_OUT',
          'try {',
          "  $env:ODDWARD_STATION_OUT = Join-Path $PWD 'artifacts/preview/station'",
          '  New-Item -ItemType Directory -Force $env:ODDWARD_STATION_OUT | Out-Null',
          "  pwsh -File scripts/go.ps1 test -count=1 -v ./internal/launcher -run '^TestRenderStation$'",
          "  if ($LASTEXITCODE) { throw '渲染失败' }",
          '  Get-ChildItem $env:ODDWARD_STATION_OUT -Filter *.png',
          '} finally {',
          '  $env:ODDWARD_STATION_OUT = $oldStation',
          '}',
        ]) +
        '<p>看到 <code>PASS: TestRenderStation</code> 后，检查本次生成的八张图。先看 <code>home.png</code> 的封面与按钮，再对照 <code>notifications.png</code>、<code>notices-read.png</code> 和 <code>notices-empty.png</code> 的未读状态，最后检查签到、游戏数据、角色详情和关于页。</p>' +
        '<p>要覆盖下载和弹窗，使用' + file('internal/launcher/preview_states_test.go#L87', '模拟状态集') + '。这个入口会创建输出目录。</p>' +
        commands([
          '$oldStates = $env:ODDWARD_STATES_OUT',
          'try {',
          "  $env:ODDWARD_STATES_OUT = Join-Path $PWD 'artifacts/preview/states'",
          "  pwsh -File scripts/go.ps1 test -count=1 -v ./internal/launcher -run '^TestRenderMockStateFrames$'",
          '} finally {',
          '  $env:ODDWARD_STATES_OUT = $oldStates',
          '}',
        ]) +
        '<p>在 <code>artifacts/preview/states</code> 检查本次写出的 PNG。输出目录为空时，查看<a href="#docs/debug/preview">渲染测试被跳过</a>。</p>'],
      ['checks', '提交前检查',
        commands(['pwsh -File scripts/go.ps1 test -count=1 ./...', 'pwsh -File scripts/go.ps1 vet ./...', 'pwsh -File scripts/go.ps1 mod tidy -diff']) +
        '<p>逐条检查退出状态。所有测试包通过后，<code>vet</code> 应无诊断，<code>tidy -diff</code> 应无差异。执行 <code>gofmt -l cmd internal tools</code>，使用项目内工具链时改用 <code>.tools/go1.27.3/go/bin/gofmt.exe -l cmd internal tools</code>，正常情况下没有文件名输出。</p>' +
        '<p>涉及并发时，可用 <code>pwsh -File scripts/go.ps1 test -race ./internal/playtime</code> 检查目标包。Windows 竞态检测会启用 cgo，需要兼容的 MinGW-w64 编译器。移除代码或调整结构时，再按' + file('docs/architecture.md#静态检查', '静态检查说明') + '运行固定版本的 staticcheck 和 deadcode。</p>'],
    ],
  },
  {
    id: 'debug', title: '按症状排查问题',
    intro: '优先查看最早出现错误的那一步。构建问题先确认实际调用的工具链，运行问题则用仓库中现成的测试重放事件。',
    sections: [
      ['busy', '删除后按钮一直灰',
        '<p>假设确认删除后，统计面板又收到一次刷新，删除完成时按钮仍不可用。先在测试里重放这个顺序。用例使用会话 99，可以直接在 Go 调试器中单独运行。</p>' +
        commands(["pwsh -File scripts/go.ps1 test -count=1 -v ./internal/launcher/state -run '^TestPlayTimeConcurrentLoadDoesNotStrandBusyOrErrorBanner$'"]) +
        '<p>打开' + file('internal/launcher/state/playtime_test.go#L106', '并发刷新测试') + '，在下列事件对应的分支设断点。初次打开面板并加载完成后，<code>LoadRequest</code> 已经是 1，<code>ActionRequest</code> 仍为 0。</p>' +
        table(['断点', '单步执行后应该看到什么'], [
          [file('internal/launcher/state/playtime.go#L300', '确认删除'), '<code>Busy</code> 变为真，<code>ActionRequest</code> 增至 1。删除请求的 <code>Token</code> 为 1。'],
          [file('internal/launcher/state/playtime.go#L172', '插入刷新'), '<code>LoadRequest</code> 增至 2。加载完成时删除还在进行，<code>Busy</code> 仍为真。'],
          [file('internal/launcher/state/playtime.go#L331', '删除完成'), '事件编号 1 与 <code>ActionRequest</code> 匹配。清除 <code>Busy</code>，显示通知，再发一次加载请求，<code>LoadRequest</code> 增至 3。'],
        ]) +
        '<p>如果删除完成时拿 1 去比较加载编号 2，就会误丢有效结果，按钮会一直灰着。若状态测试通过，实际界面仍未刷新，在 ' + file('internal/launcher/playtime_shell.go#L227', 'syncPlayTime') + ' 观察结果是否到达。快照更新要匹配加载编号，删除事件则交给状态层核对操作编号。</p>'],
      ['toolchain', 'Go 版本错误或显示 386',
        '<p>如果脚本提示 <code>Install the verified Go 1.27.3</code>，或终端中 <code>go version</code> 与构建输出不一致，比较下面三个结果。</p>' +
        commands(["Test-Path '.tools/go1.27.3/go/bin/go.exe'", 'Get-Command go -All | Select-Object Source', 'pwsh -File scripts/go.ps1 version']) +
        '<p>第一条为真时，脚本优先使用仓库内工具链。否则脚本检查 PATH 中第一个 Go 的版本，并使用 <code>GOTOOLCHAIN=local</code>。将核验过的 Windows x64 压缩包解到 <code>.tools/go1.27.3</code>，或调整当前终端的 PATH，再对照<a href="#docs/build/toolchain">预期输出</a>。</p>'],
      ['filter', '出现 no tests to run',
        '<p>包编译成功，但筛选条件没有命中任何测试。先列出测试函数，再把完整名称复制到 <code>-run</code>。例如要找状态层的撤销测试，可以执行下面的命令。</p>' +
        commands(["pwsh -File scripts/go.ps1 test ./internal/launcher/state -list 'Undo'"]) +
        '<p>列表里应有 <code>TestUndoFinishedPlayTime</code>。如果只缺 <code>TestPlayTimeUndoAtDeadline</code>，检查<a href="#docs/playtime-dev/rules">练习文件</a>是否已保存到该包，且文件名以 <code>_test.go</code> 结尾。</p>'],
      ['preview', '显示 SKIP，找不到预览图',
        '<p><code>SKIP: TestRenderStation</code> 表示测试进程读到的 <code>ODDWARD_STATION_OUT</code> 为空。若提示无法创建文件，检查它指向的目录是否已存在、是否可写。运行<a href="#docs/testing/preview">完整的预览命令</a>，将设置变量和测试放在同一个终端里。</p>' +
        '<p>另一套 <code>TestRenderMockStateFrames</code> 使用 <code>ODDWARD_STATES_OUT</code>。检查目标用例名旁的 <code>PASS</code> 和文件修改时间，避免把上次输出当成本次预览。</p>'],
      ['profile', '指定数据目录后窗口没出现',
        '<p>如果只唤起了原来的窗口，先从系统托盘退出开发版，再带上 <code>-data-dir</code> 启动。' + file('cmd/launcher/main.go#L73', '单实例检查') + ' 在读取数据目录前执行，已有实例会继续使用原来的档案。</p>' +
        '<p>' + file('cmd/launcher/main.go#L706', 'nativeDataPaths') + ' 会拒绝相对路径。回到仓库根目录，在 PowerShell 里按下面的方式生成路径。</p>' +
        commands(["$previewDir = Join-Path $PWD 'artifacts/dev-profile'", '[System.IO.Path]::IsPathFullyQualified($previewDir)', 'Test-Path -LiteralPath $previewDir -PathType Container']) +
        '<p>第一项应为 <code>True</code>。若第二项为 <code>False</code>，先<a href="#docs/build/isolation">创建目录并启动开发版</a>。如果是在安装版第一次启动时退回旧版本，转到<a href="#docs/storage/schema">首帧回退流程</a>。</p>'],
    ],
  },
];

const maintenance: Article[] = [
  {
    id: 'storage', title: '数据库迁移与版本回退',
    intro: 'Windows 安装版更新时，启动桩能退回旧程序，但两个版本共用一个数据库。如果新版已经建好表、还没显示窗口就退出，旧程序还能保存修改吗？',
    sections: [
      ['database', '从一条旧版数据开始',
        '<p>以 v0.5.1 为例。它使用第 12 版数据库。测试在临时目录创建 <code>oddward.db</code>，向 <code>app_meta</code> 写入一条键为 <code>example</code>、值为 <code>before</code> 的记录。稍后由旧程序把值改为 <code>fallback</code>，这样就能检查回退期间的写入是否保留。</p>' +
        '<p>' + file('cmd/launcher/rollback_test.go#L30', 'openPreviousDatabase') + ' 用旧版本所需的迁移脚本构建数据库，并在重新打开时检查旧版能识别的结构。测试用临时版本目录和回调模拟进程切换，SQL 在真实的 SQLite 数据库中执行。</p>'],
      ['schema', '为什么有两个版本号',
        '<p><code>schema_migrations</code> 记录已执行的迁移和校验和，<code>PRAGMA user_version</code> 保存已确认的版本。升级到 1.0 时，新增表可以先投入使用，版本确认要等窗口成功显示。</p>' +
        table(['启动阶段', '迁移', '<code>user_version</code>', '示例值'], [
          ['v0.5.1 建库', '12', '12', '<code>before</code>'],
          ['首帧前退出', '14', '12', '<code>before</code>'],
          ['旧版写入', '14', '12', '<code>fallback</code>'],
          ['写标记失败', '14', '12', '<code>fallback</code>'],
          ['确认首帧', '14', '14', '<code>fallback</code>'],
        ], 'numbers') +
        '<p>' + file('cmd/launcher/main.go#L697', 'openLauncherDatabase') + ' 为可更新的安装版请求延后确认。首次升级会先备份旧库。若进程中断，重试时会检查已执行的迁移，复用通过校验的记录和第一次备份。</p>' +
        '<p>表里的修复版是测试构造的 1.0.1。' + file('cmd/launcher/update.go#L102', '首帧回调') + ' 先调用 <code>MarkHealthy</code> 写入健康标记，成功后由 ' + file('internal/database/migration.go#L200', 'ConfirmSchema') + ' 确认版本，再执行 <code>Prune</code> 清理旧目录。写标记失败时，数据库仍保留旧的版本号。</p>' +
        '<p class="notice"><strong>适用范围</strong>　' + file('internal/database/migration.go#L94', 'compatibleUpgrade') + ' 只覆盖从第 8 至 13 版升到第 14 版的确认前阶段。这批迁移仅新增表、索引和带默认值的列。版本确认后，旧程序可能因数据库版本过高而拒绝打开。</p>'],
      ['rollback', '重放三条升级路径',
        commands(["pwsh -File scripts/go.ps1 test -count=1 -v ./cmd/launcher -run '^TestRollbackAcrossSQLiteVersions$'"]) +
        '<p>' + file('cmd/launcher/rollback_test.go#L74', 'TestRollbackAcrossSQLiteVersions') + ' 依次从 v0.4.2（8）、v0.5.0（9）和 v0.5.1（12）开始。检查输出中三个子用例各有一行 <code>PASS</code>。</p>' +
        '<p><strong>为什么会出现 could not mark version healthy？</strong> 用例故意创建名为 <code>.healthy</code> 的目录，阻止同名文件写入，检查版本号是否仍停在旧值。解除阻塞后再次触发首帧回调，此时已确认版本必须是 14，且只有一份能通过校验的迁移前备份。</p>' +
        '<p>要单独重放表中的 v0.5.1 场景，按子用例名称筛选。</p>' +
        commands(["pwsh -File scripts/go.ps1 test -count=1 -v ./cmd/launcher -run '^TestRollbackAcrossSQLiteVersions$/^0[.]5[.]1$'"]) +
        '<p>更早的版本使用 JSON 文件。' + file('cmd/launcher/rollback_test.go#L181', 'TestRollbackKeepsBothBuildsData') + ' 专门检查旧版改写设置后，新版能否再次导入这些变更。</p>'],
      ['errors', '定位校验失败的原因',
        '<p>打开已有库时，' + file('internal/database/migration.go#L104', 'verifiedMigrations') + ' 依次检查每条迁移，包括版本尚未确认的部分。保留原始库和备份，在临时库里运行下面的异常用例。</p>' +
        commands(["pwsh -File scripts/go.ps1 test -count=1 -v ./internal/database -run '^(TestUnconfirmedSchemaChecksAllMigrations|TestOpenRefusesFutureSchema)$'"]) +
        table(['错误', '检查顺序'], [
          ['<code>ErrFutureSchema</code>', '核对构建版本和最大迁移号。未知迁移或高于当前程序的版本号需要用相应的新版程序读取。'],
          ['<code>ErrCorrupt</code>', '检查迁移是否连续、校验和是否匹配、实际执行数和已确认版本是否符合允许的组合。'],
        ]) +
        '<p>添加结构变更时，保留已发布的迁移内容并追加新脚本。为新的目标版本分别验证旧版读写、首帧失败和重试，再决定可以延后确认的范围。' + file('internal/database/migration_test.go#L127', '查看异常夹具') + '</p>'],
    ],
  },
  {
    id: 'packaging', title: '打包与发布',
    intro: '要检查安装后的文件结构，可以在本地生成临时目录。要验证启动器能否接受更新，则需要使用签名构件，核对清单和包内文件。',
    sections: [
      ['stage', '检查 Windows 安装布局',
        '<p>在仓库根目录运行。' + file('scripts/build-release.ps1#L27', 'build-release.ps1') + ' 会先清空指定输出目录下的同名版本，所以示例给本地演练单独分配了目录。</p>' +
        commands([
          '$out = "artifacts/package-check"',
          'pwsh -File scripts/build-release.ps1 -Version 0.0.0-local -OutDir $out -Unsigned -NoInstaller',
          'Get-ChildItem "$out/0.0.0-local/stage" -Recurse -Depth 1',
        ]) +
        table(['位置', '应该看到什么'], [
          ['<code>stage/</code>', '启动桩 <code>Oddward.exe</code> 和版本目录 <code>app-0.0.0-local/</code>。'],
          ['版本目录', '主程序 <code>oddward-launcher.exe</code> 和 <code>licenses/</code>。安装器完成安装时才创建 <code>.ready</code>。'],
          ['<code>publish/</code>', '这次跳过签名和安装器，使用示例版本号时该目录为空。'],
        ]) +
        '<p>暂存目录缺少启动桩识别版本所需的标记。要打开窗口，使用<a href="#docs/build/launcher">独立开发版</a>。完整 Windows 安装器需要 Inno Setup 6。</p>'],
      ['linux', '制作 Linux 软件包',
        '<p>在 Ubuntu 24.04 x86_64 准备 Go 1.27.3、curl、jq、dpkg、rpm、binutils、patchelf、squashfs-tools 和常用 GNU 工具。脚本在一次构建中产出 DEB、RPM、AppImage 与 tar.gz。</p>' +
        commands(['version=0.0.0-local', 'bash scripts/build-linux.sh "$version"', 'cd "artifacts/linux/$version"', 'sha256sum -c SHA256SUMS.txt'], 'Bash') +
        '<p>确认每个文件都显示 <code>OK</code>。需要检查实际窗口时，回到仓库根目录，按' + file('docs/building.md#便携包', 'Linux 验证说明') + '准备 Xvfb 等依赖，运行 <code>scripts/verify-linux.sh</code>。</p>'],
      ['release', '版本号、公告与遥测',
        '<p>维护者为版本准备 <code>docs/releases/vX.Y.Z.md</code>。附注标签的正文用作签名清单中的纯文本摘要。发行页和随包公告优先使用 Markdown 文件，缺少时回退到摘要。' + file('docs/releases/v1.0.0.md', '查看 1.0 公告') + '</p>' +
        '<p>两个平台的正式构建都会写入版本号与 <code>https://api.oddward.org</code>。Windows 发行脚本默认带上该地址，独立开发脚本默认关闭接入。Linux 发行配置由 <code>ODDWARD_RELEASE</code> 与公告路径控制。运行时由用户设置决定<a href="#docs/privacy/telemetry">是否参加匿名统计</a>。</p>' +
        '<p>在 Actions 中手动运行 ' + file('.github/workflows/release.yml', 'Release') + '，可以拿到签名演练构件。新建发行标签会创建 GitHub 草稿，带预发行后缀的标签会标为预发布，维护者核对后发布。</p>' +
        '<p>发布正式版后，<a href="' + repo + '/actions/workflows/website.yml">Website</a> 从主分支重建官网和文档站。同步脚本先镜像 Windows 自更新 ZIP，再镜像五个安装包，逐包校验 Cloudflare 与腾讯云 EdgeOne 的文件长度和 SHA-256。补齐安装包或恢复镜像后，从 <code>main</code> 手动重跑 Website。</p>' +
        '<p>验收自更新时，检查 <code>dl.oddward.org/updates/latest.json</code> 返回的清单和签名是否与 GitHub Latest 一致。两份原文一起缓存 120 秒。Windows 和 Linux 都会验签，Windows 还会按清单中的版本号和摘要下载 ZIP。线路或校验异常时，启动器会尝试全球线路，再回退到 GitHub。</p>'],
      ['verify', '验证签名演练构件',
        '<p>以演练版本 <code>0.0.0-rc.1</code> 为例。将 <code>oddward-0.0.0-rc.1-signed</code> 解压到 <code>artifacts/signed</code>，将同一次运行的 <code>release-inputs</code> 解压到 <code>artifacts/release-inputs</code>。</p>' +
        '<p>签名构件共十项。Windows 包括安装器、应用 ZIP、<code>update.json</code> 和 <code>update.json.sig</code>。Linux 包括四种软件包。另有 <code>release-notes.md</code> 和覆盖其他九项的 <code>SHA256SUMS.txt</code>。</p>' +
        commands(['cd artifacts/signed', 'sha256sum -c SHA256SUMS.txt'], 'Bash') +
        '<p>九个文件应分别显示 <code>OK</code>。接着在仓库根目录的 PowerShell 中运行签名校验工具，版本号要与这次演练一致。</p>' +
        commands(['pwsh -File scripts/go.ps1 run ./tools/updatesign verify -version 0.0.0-rc.1 -notes artifacts/release-inputs/summary.txt -out artifacts/signed']) +
        '<p>工具使用仓库内置公钥检查签名，再核对版本、摘要、ZIP 内文件和随包公告。若摘要不一致，先检查 <code>summary.txt</code> 与签名包是否来自同一次构建。' + file('docs/building.md#全平台发版与演练', '发行校验说明') + '</p>'],
    ],
  },
  {
    id: 'contribute', title: '参与贡献',
    intro: '可以从补充一个复现用例、修正一条构建命令或解决一个具体问题开始。Oddward 的原创代码使用 GPL-3.0-or-later 许可。',
    sections: [
      ['issue', '写一份别人能复现的报告',
        '<p>先在 <a href="' + repo + '/issues">Issues</a> 搜索相同现象。写清操作系统、Oddward 版本和发生问题前的状态。界面问题还需给出窗口尺寸、缩放比例和主题。下面用<a href="#docs/debug/busy">已有回归用例</a>演示如何描述一次事件交错。</p>' +
        table(['报告内容', '示例'], [
          ['标题', '删除游玩记录时恰逢刷新，操作按钮一直不可用'],
          ['起点', '打开时长面板，等首次加载完成。列表里有一条已结束的会话。'],
          ['操作顺序', '确认删除，让一次列表刷新先完成，再送达删除成功事件。'],
          ['观察结果', '删除已经完成，面板仍处于忙碌状态。'],
          ['预期结果', '按钮恢复可用，出现删除提示，并重新请求一次统计数据。'],
        ]) +
        '<p>公开描述中用合成数据替代账号信息和本机路径。需要附上诊断信息时，使用启动器的<a href="#docs/privacy/feedback">上报问题</a>入口。</p>'],
      ['changes', '从主分支开始修改',
        '<p>先读' + file('AGENTS.md', '开发约定') + '和' + file('docs/architecture.md', '架构说明') + '。小修正可以直接提 PR，较大的行为变更先开 Issue 讨论。若做过<a href="#docs/playtime-dev">边界测试练习</a>，先检查新建的文件是否属于这次改动。</p>' +
        commands(['git status --short', 'git remote -v']) +
        '<p>如果按<a href="#docs/build/setup">构建指南</a>克隆，<code>origin</code> 指向 <code>nerv-base/Oddward</code>。确认手头改动已妥善保存后，从最新主线创建分支。把示例分支名换成本次修改的主题。</p>' +
        commands(['git fetch origin main', 'git switch -c fix/playtime-refresh origin/main']) +
        '<p>使用个人 Fork 时，可以保留官方仓库为 <code>origin</code>，把个人仓库添加为 <code>fork</code>。若最初克隆的就是个人仓库，则先将官方仓库添加为 <code>upstream</code>，将上面两行的 <code>origin</code> 换成 <code>upstream</code>。</p>' +
        '<p>先写最小回归测试，观察目标断言失败，再改实现并重跑。共享合成数据放在包内的 <code>fixtures_test.go</code>，用 <code>t.TempDir()</code> 隔离文件写入。</p>'],
      ['pr', '在 PR 中说明验证范围',
        '<p>一个 PR 聚焦一个行为。以上面的删除问题为例，正文可以这样写。</p>' +
        '<blockquote><p>确认删除后，如果列表先刷新，加载编号会前进，删除完成事件仍带着原来的操作编号。现在按操作编号处理删除结果，更新快照时继续核对加载编号。</p><p>用会话 99 重放了先刷新、后删除完成的顺序。测试检查忙碌状态已清除，通知可见，且只发出一次重新加载请求。验证范围为状态层的合成事件。</p></blockquote>' +
        '<p>附上关联 Issue、实际运行的命令和结果。界面改动要检查键盘、缩放、无障碍与减少动态效果。数据迁移要说明<a href="#docs/storage/rollback">回退期间的写入是否保留</a>。</p>' +
        '<p>运行<a href="#docs/testing/checks">提交前检查</a>。新增依赖要固定版本、核对许可并更新声明。行为、构建或目录发生变化时同步修改 README 和架构说明。最后按' + file('CONTRIBUTING.md', '贡献指南') + '核对提交的文件。</p>'],
    ],
  },
];

export const developerSections: ArticleGroup[] = [
  { name: '开发入门', pages: introduction },
  { name: '测试与调试', pages: testing },
  { name: '维护与贡献', pages: maintenance },
];

export const developerPages = developerSections.flatMap(section => section.pages);
