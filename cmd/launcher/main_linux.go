// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux

// Launcher Linux entry point. It wires the MyGo main window to the Proton
// helper-backed native CN login session.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"github.com/nerv-base/Oddward/internal/brandingcache"
	"github.com/nerv-base/Oddward/internal/buildinfo"
	"github.com/nerv-base/Oddward/internal/bwiki"
	"github.com/nerv-base/Oddward/internal/checkin"
	"github.com/nerv-base/Oddward/internal/cnlogin/accounts"
	"github.com/nerv-base/Oddward/internal/cnlogin/broker"
	"github.com/nerv-base/Oddward/internal/cnlogin/launch"
	"github.com/nerv-base/Oddward/internal/cnlogin/loginui"
	loginuinative "github.com/nerv-base/Oddward/internal/cnlogin/loginui/native"
	"github.com/nerv-base/Oddward/internal/cnlogin/passwordui"
	"github.com/nerv-base/Oddward/internal/cnlogin/runner"
	"github.com/nerv-base/Oddward/internal/cnlogin/session"
	"github.com/nerv-base/Oddward/internal/database"
	"github.com/nerv-base/Oddward/internal/desktopactivation"
	"github.com/nerv-base/Oddward/internal/launcher"
	"github.com/nerv-base/Oddward/internal/launcher/state"
	"github.com/nerv-base/Oddward/internal/launcher/system"
	"github.com/nerv-base/Oddward/internal/launchlog"
	"github.com/nerv-base/Oddward/internal/launchsettings"
	"github.com/nerv-base/Oddward/internal/netcfg"
	"github.com/nerv-base/Oddward/internal/news"
	"github.com/nerv-base/Oddward/internal/tajiduo"
	"github.com/nerv-base/Oddward/internal/uitext"
)

type envList []string

func (e *envList) String() string { return strings.Join(*e, ",") }
func (e *envList) Set(v string) error {
	if !strings.Contains(v, "=") {
		return fmt.Errorf("environment entry must be KEY=VALUE")
	}
	*e = append(*e, v)
	return nil
}

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, " ") }
func (s *stringList) Set(v string) error {
	if v == "" {
		return errors.New("argument must not be empty")
	}
	*s = append(*s, v)
	return nil
}

type linuxLaunchConfig struct {
	gameRoot       string
	loginUI        string
	accountBackend string
}

type linuxStore struct {
	mu   sync.Mutex
	pref launcher.ManagedPreferences
}

func (s *linuxStore) Load(context.Context) (launcher.ManagedPreferences, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pref, nil
}

func (s *linuxStore) Save(_ context.Context, p launcher.ManagedPreferences) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pref = p
	return nil
}

// linuxNetworkBackend applies network changes in memory when persistent
// settings storage is unavailable.
type linuxNetworkBackend struct{ network *netcfg.Network }

func (b linuxNetworkBackend) Apply(_ context.Context, v state.NetworkState) error {
	s := system.NetcfgSettings(v)
	if err := s.Validate(); err != nil {
		return err
	}
	return b.network.Set(s)
}

// linuxAccountStore is the common surface of the persistent accounts.Store and
// the process-lifetime memory fallback.
type linuxAccountStore interface {
	session.Accounts
	ListBasic(context.Context) ([]accounts.Account, string, error)
	StorageKind() string
}

type linuxManagedBackend struct {
	cfg         linuxLaunchConfig
	accounts    linuxAccountStore
	opener      string
	client      *http.Client
	downloads   *system.GameDownloadBackend
	launchGuard *system.LaunchGuard
	playTime    *system.PlayTimeBackend
	proton      *linuxProtonRuntime
}

func (b *linuxManagedBackend) Locate(ctx context.Context, path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", errors.New("请选择游戏安装目录")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", errors.New("游戏目录无效")
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	root, err := launch.ResolveInstallRoot(abs)
	if err != nil {
		return "", linuxPrepareError(err)
	}
	prefix := ""
	if b.proton != nil {
		prefix = b.proton.currentPrefix(root)
	}
	info, err := launch.InspectLocalWithPrefix(ctx, root, prefix)
	if err != nil {
		return "", linuxPrepareError(err)
	}
	return info.Root, nil
}

func (b *linuxManagedBackend) Prepare(ctx context.Context, root string, progress func(launcher.ManagedTransfer)) (launcher.GamePlan, error) {
	if progress != nil {
		progress(launcher.ManagedTransfer{Stage: "checking"})
	}
	var launchErr error
	if b.downloads != nil {
		launchErr = b.downloads.CheckLaunch(ctx, root)
	} else {
		launchErr = b.launchGuard.CheckLaunch(ctx, root)
	}
	if launchErr != nil {
		if errors.Is(launchErr, context.Canceled) {
			return nil, launchErr
		}
		return nil, errors.New(system.DownloadErrorMessage(launchErr))
	}
	if b.proton == nil {
		return nil, errors.New("Proton 设置不可用")
	}
	launchCfg, err := b.proton.launchConfig(root)
	if err != nil {
		return nil, linuxPrepareError(err)
	}
	if strings.TrimSpace(launchCfg.helper) == "" {
		return nil, errors.New("缺少 cnhelper.exe 路径（使用 --helper 或在 Proton 设置中指定）")
	}
	info, err := os.Stat(launchCfg.helper)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("找不到 cnhelper.exe，请检查 --helper 或 Proton 设置")
	}
	if strings.TrimSpace(launchCfg.protonPath) == "" {
		return nil, errors.New("未找到 Proton，请在 Proton 设置中选择或使用 --proton 指定 proton 入口")
	}
	if strings.TrimSpace(launchCfg.prefix) == "" {
		return nil, errors.New("缺少 Proton 前缀路径（使用 --prefix 或在 Proton 设置中指定）")
	}
	login := b.opener
	if login == "" {
		exe, err := os.Executable()
		if err != nil {
			return nil, errors.New("无法定位启动器可执行文件")
		}
		login = exe
	}
	if progress != nil {
		progress(launcher.ManagedTransfer{Stage: "preparing"})
	}
	client := b.client
	if client == nil {
		client = &http.Client{}
	}
	loginActivation := desktopactivation.NewGrant()
	plan, err := session.Prepare(ctx, session.Config{
		Root:            root,
		LoginUI:         login,
		LoginUIArgs:     []string{loginui.Mode},
		LoginUIEnv:      loginActivation.Env,
		Accounts:        b.accounts,
		HTTPClient:      client,
		LauncherVersion: buildinfo.Version,
		OpenURL:         openExternal,
		Proton: &session.ProtonConfig{
			Path:        launchCfg.protonPath,
			CompatData:  launchCfg.prefix,
			HelperPath:  launchCfg.helper,
			WindowsRoot: launchCfg.windowsRoot,
			Env:         launchCfg.env,
			Wrapper:     launchCfg.wrapper,
		},
	})
	if err != nil {
		return nil, linuxPrepareError(err)
	}
	if progress != nil {
		progress(launcher.ManagedTransfer{Stage: "ready"})
	}
	return linuxGamePlan{plan: plan, downloads: b.downloads, launchGuard: b.launchGuard, playTime: b.playTime, root: root, loginActivation: loginActivation}, nil
}

type linuxGamePlan struct {
	plan            *session.Plan
	downloads       *system.GameDownloadBackend
	launchGuard     *system.LaunchGuard
	playTime        *system.PlayTimeBackend
	root            string
	loginActivation *desktopactivation.Grant
}

func (p linuxGamePlan) Summary() string { return p.plan.Summary() }
func (p linuxGamePlan) Close() error    { return p.plan.Close() }
func (p linuxGamePlan) Start(ctx context.Context) (launcher.GameSession, error) {
	// Capture a compositor activation grant while the launcher still has focus;
	// the first login window may be opened later while a fullscreen game holds
	// focus and the launcher is hidden.
	if p.loginActivation != nil {
		p.loginActivation.Reserve()
	}
	var release func()
	var launchErr error
	if p.downloads != nil {
		release, launchErr = p.downloads.BeginLaunch(ctx, p.root)
	} else {
		release, launchErr = p.launchGuard.BeginLaunch(ctx, p.root)
	}
	if launchErr != nil {
		if errors.Is(launchErr, context.Canceled) {
			return nil, launchErr
		}
		return nil, errors.New(system.DownloadErrorMessage(launchErr))
	}
	defer release()
	started, err := p.plan.Start(ctx)
	if err != nil {
		return nil, linuxPrepareError(err)
	}
	if started == nil {
		return nil, launcher.ErrGameUnobserved
	}
	var tracked system.PlayTimeTrackedSession = started
	if p.playTime != nil {
		tracked = p.playTime.TrackSession(ctx, started)
	}
	return linuxGameSession{session: tracked}, nil
}

type linuxGameSession struct{ session system.PlayTimeTrackedSession }

func (s linuxGameSession) SendCode(context.Context, string) error { return errLinuxNativeLogin }
func (s linuxGameSession) LoginPhone(context.Context, string, string, bool) error {
	return errLinuxNativeLogin
}
func (s linuxGameSession) LoginSaved(context.Context, string) error { return errLinuxNativeLogin }
func (s linuxGameSession) Forget(context.Context, string) error     { return errLinuxNativeLogin }
func (s linuxGameSession) Notices() <-chan launcher.GameNotice      { return nil }
func (s linuxGameSession) Wait(ctx context.Context) error {
	code, err := s.session.Wait(ctx)
	if err != nil {
		return err
	}
	if code != 0 {
		return &launcher.GameExitError{Code: code}
	}
	return nil
}
func (s linuxGameSession) Close() error { return s.session.Close() }

var errLinuxNativeLogin = errors.New("登录由原生登录窗口处理")

func linuxPrepareError(err error) error {
	switch {
	case errors.Is(err, broker.ErrUnobserved):
		return launcher.ErrGameUnobserved
	case errors.Is(err, launch.ErrWindowsRootMismatch):
		return errors.New("游戏目录与当前 Proton 前缀或 Windows 路径设置不一致，请检查前缀和 Windows 游戏路径")
	case errors.Is(err, launch.ErrFilesMissing):
		return errors.New("游戏文件不完整，请先确认选择的是含 fhd 与 NTELauncher 的游戏根目录")
	case errors.Is(err, launch.ErrPatcherConfig):
		return errors.New("游戏安装缺少或损坏 Patcher 配置，无法安全启动，请检查游戏目录完整性")
	case errors.Is(err, launch.ErrPatcherRuntime):
		return errors.New("无法创建游戏 Patcher 运行目录，请检查游戏目录写入权限")
	case errors.Is(err, launch.ErrUnsupportedSDK):
		return errors.New("当前游戏版本暂不支持原生登录，请使用官方启动器")
	case errors.Is(err, runner.ErrProton):
		return errors.New("Proton 不可用，请检查 Proton 设置或 --proton 路径")
	case errors.Is(err, runner.ErrInvalidConfig), errors.Is(err, runner.ErrInvalidPath):
		return errors.New("Proton 启动配置无效，请检查 Proton 设置或 --proton、--prefix 与 --helper")
	default:
		return err
	}
}

func openExternal(raw string) {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return
	}
	if err := mygo.Shell.OpenExternal(parsed.String()); err != nil {
		log.Print("open external url failed")
	}
}

func wrapperPrefix(wrapper string, args []string) []string {
	wrapper = strings.TrimSpace(wrapper)
	if wrapper == "" {
		return nil
	}
	out := make([]string, 0, 1+len(args))
	out = append(out, wrapper)
	out = append(out, args...)
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func openLinuxAccounts(ctx context.Context, dataDir string, protector accounts.KeyProtector) (*accounts.Store, func(), error) {
	db, err := database.Open(ctx, database.Options{Path: filepath.Join(dataDir, database.FileName)})
	if err != nil {
		return nil, nil, err
	}
	store, err := accounts.Open(db, filepath.Join(dataDir, "accounts"), protector)
	if err != nil {
		_ = db.Close()
		return nil, nil, err
	}
	if err := store.ImportLegacy(ctx); err != nil {
		_ = db.Close()
		return nil, nil, err
	}
	return store, func() { _ = db.Close() }, nil
}

func passwordPromptFor(executable string) accounts.PasswordPrompt {
	if strings.TrimSpace(executable) == "" {
		return nil
	}
	return func(ctx context.Context) (string, error) {
		return passwordui.Request(ctx, executable, "请输入 Bitwarden 主密码以解锁 Oddward 账户密钥。\n密码只用于本机解锁，不会写入磁盘。", desktopactivation.Env())
	}
}

func main() {
	if portableGTK != "" {
		if err := preparePortableGTK(); err != nil {
			log.Fatalf("cannot load portable GTK: %v", err)
		}
	}
	if handled, code := passwordui.Run(os.Args[1:]); handled {
		os.Exit(code)
	}
	if handled, code := loginuinative.Run(os.Args[1:]); handled {
		os.Exit(code)
	}
	log.SetFlags(log.Ltime | log.Lmicroseconds)
	// Warm the off-thread tray host probe early so the first window close does
	// not see an unknown host and skip auto-hide. This never blocks startup.
	go trayHostAvailable()

	var cfg linuxLaunchConfig
	var protonFlag, prefixFlag, windowsRootFlag, helperFlag, wrapperFlag string
	var extraEnv envList
	var wrapperArgs stringList
	background := flag.String("background", os.Getenv("ODDWARD_BACKGROUND"), "read-only local background video; never bundled")
	poster := flag.String("background-still", os.Getenv("ODDWARD_BACKGROUND_STILL"), "read-only static fallback; defaults to video's bg_0.png sibling")
	slogan := flag.String("slogan", os.Getenv("ODDWARD_SLOGAN"), "read-only local campaign artwork; never bundled")
	logo := flag.String("logo", os.Getenv("ODDWARD_LOGO"), "read-only official game logo; never bundled")
	newsArt := flag.String("news-art", os.Getenv("ODDWARD_NEWS_ART"), "optional read-only story fallback; never bundled")
	flag.StringVar(&cfg.gameRoot, "game-root", os.Getenv("ODDWARD_GAME_ROOT"), "local game root (contains fhd and NTELauncher)")
	flag.StringVar(&protonFlag, "proton", os.Getenv("ODDWARD_PROTON"), "absolute path to the Proton entry point")
	flag.StringVar(&prefixFlag, "prefix", firstNonEmpty(os.Getenv("ODDWARD_PREFIX"), os.Getenv("STEAM_COMPAT_DATA_PATH")), "STEAM_COMPAT_DATA_PATH (Proton prefix root)")
	flag.StringVar(&windowsRootFlag, "windows-root", os.Getenv("ODDWARD_WINDOWS_ROOT"), "game root inside the prefix, e.g. C:\\Neverness To Everness")
	flag.StringVar(&helperFlag, "helper", os.Getenv("ODDWARD_HELPER"), "absolute path to cnhelper.exe")
	flag.StringVar(&cfg.loginUI, "login-ui", os.Getenv("ODDWARD_LOGIN_UI"), "login window helper executable (defaults to this executable)")
	flag.StringVar(&cfg.accountBackend, "account-backend", "", "account key backend: auto, secret-service, bitwarden or memory (overrides ODDWARD_ACCOUNT_BACKEND and stored preference)")
	flag.Var(&extraEnv, "proton-env", "additional KEY=VALUE environment for the Proton helper (repeatable)")
	flag.StringVar(&wrapperFlag, "wrapper", firstNonEmpty(os.Getenv("ODDWARD_WRAPPER")), "optional wrapper executable before Proton, e.g. gamescope or mangohud")
	flag.Var(&wrapperArgs, "wrapper-arg", "one argument token for the wrapper executable (repeatable)")
	flag.Parse()

	if cfg.gameRoot != "" {
		if abs, err := filepath.Abs(cfg.gameRoot); err == nil {
			cfg.gameRoot = abs
		}
	}
	exe, _ := os.Executable()
	loginUIExe := exe
	if strings.TrimSpace(cfg.loginUI) != "" {
		if abs, err := filepath.Abs(cfg.loginUI); err == nil {
			loginUIExe = abs
		} else {
			loginUIExe = cfg.loginUI
		}
	}

	accountBackendFlag := cfg.accountBackend
	accountBackendEnv := os.Getenv("ODDWARD_ACCOUNT_BACKEND")
	homeDir, homeErr := os.UserHomeDir()
	hasHome := homeErr == nil && homeDir != ""
	persist := false
	var paths linuxPaths
	if hasHome {
		paths = resolveLinuxPaths(os.Getenv, homeDir)
		dataDirOK := true
		for _, dir := range []string{
			paths.Data, filepath.Join(paths.Data, "local"), filepath.Join(paths.Data, "logs"),
			paths.Config, paths.Cache,
		} {
			if err := ensurePrivateDir(dir); err != nil {
				log.Printf("private directory unavailable (%s): %v", dir, err)
				dataDirOK = false
			}
		}
		persist = dataDirOK
	} else {
		log.Printf("home directory unavailable: %v", homeErr)
	}
	if !persist {
		if !hasHome {
			log.Printf("persistent storage disabled without a home directory; using memory session")
		} else {
			log.Printf("persistent storage disabled because a private directory is unsafe; using memory session")
		}
	}

	// Without trusted persistent directories, use an ephemeral 0700 session
	// directory for fetchable media caches and never touch the XDG paths.
	var dataDir, configRoot, cacheRoot string
	if persist {
		dataDir, configRoot, cacheRoot = paths.Data, paths.Config, paths.Cache
	} else {
		tempRoot, tempErr := os.MkdirTemp("", "oddward-session-")
		if tempErr != nil {
			log.Printf("temporary session directory unavailable: %v", tempErr)
			tempRoot = filepath.Join(os.TempDir(), "oddward-session")
		} else {
			defer os.RemoveAll(tempRoot)
		}
		dataDir = filepath.Join(tempRoot, "data")
		configRoot = filepath.Join(tempRoot, "config")
		cacheRoot = filepath.Join(tempRoot, "cache")
		for _, dir := range []string{dataDir, filepath.Join(dataDir, "local"), filepath.Join(dataDir, "logs"), configRoot, cacheRoot} {
			if err := ensurePrivateDir(dir); err != nil {
				log.Printf("temporary directory unavailable (%s): %v", dir, err)
			}
		}
	}
	logsDir := filepath.Join(dataDir, "logs")
	cloudSystem, cloudStack := system.CloudDiagnostics(dataDir)
	defer system.CloudPanic(dataDir)
	journal := system.NewReportJournal()
	logWriter, logErr := launchlog.Open(launchlog.Options{Dir: logsDir, Mirror: os.Stderr})
	if logErr != nil {
		log.Printf("launcher file log unavailable: %v", logErr)
	} else {
		log.SetOutput(io.MultiWriter(journal, logWriter))
		defer func() {
			log.Print("oddward exited")
			_ = logWriter.Close()
		}()
		log.Printf("oddward started version=%s", buildinfo.Version)
	}

	ctx := context.Background()
	var db *database.DB
	if persist {
		opened, openErr := database.Open(ctx, database.Options{Path: filepath.Join(dataDir, database.FileName)})
		if openErr != nil {
			log.Printf("launcher database unavailable: %v", openErr)
		} else {
			db = opened
			defer func() {
				if err := db.Close(); err != nil {
					log.Printf("launcher database close: %v", err)
				}
			}()
		}
	}

	// Settings are initialized before the shell so its managed-game and
	// appearance choices come from the shared database-backed store.
	settingsPath := filepath.Join(configRoot, "launcher-v1.json")
	priorSettingsErr := error(os.ErrNotExist)
	if _, statErr := os.Stat(settingsPath); statErr == nil {
		priorSettingsErr = nil
	} else if !errors.Is(statErr, os.ErrNotExist) {
		priorSettingsErr = statErr
	}
	saved := launchsettings.Settings{Downloads: launchsettings.DefaultDownloads(), UI: launchsettings.DefaultUI()}
	var settingsStore *launchsettings.Store
	if db != nil {
		candidate, storeErr := launchsettings.NewStore(db, settingsPath)
		if storeErr != nil {
			log.Printf("launcher settings unavailable: %v", storeErr)
		} else if _, _, importErr := candidate.ImportLegacy(ctx); importErr != nil {
			log.Printf("launcher settings not adopted, keeping defaults and stored files: %v", importErr)
		} else {
			settingsStore = candidate
			if loaded, loadErr := candidate.Load(ctx); loadErr != nil {
				log.Printf("launcher settings unreadable, using defaults: %v", loadErr)
			} else {
				saved = loaded
			}
		}
	}

	netSettings, netState := system.SavedNetwork(saved.Network)
	network := netcfg.New(netSettings, nil)
	protonSettingsPath := filepath.Join(configRoot, "proton.json")
	protonSettings, protonLoadErr := loadLinuxProtonSettings(protonSettingsPath)
	if protonLoadErr != nil {
		log.Printf("Proton settings unreadable, using defaults: %v", protonLoadErr)
	}
	protonSettings = applyLinuxProtonCLI(protonSettings, protonFlag, prefixFlag, windowsRootFlag, helperFlag)
	protonRuntime := newLinuxProtonRuntime(protonSettingsPath, persist, protonSettings, wrapperPrefix(wrapperFlag, wrapperArgs), []string(extraEnv))
	protonDetection, protonDetectErr := protonRuntime.DetectProton(ctx)
	if protonDetectErr != nil {
		log.Printf("Proton detection failed: %v", protonDetectErr)
	}
	var downloads *system.GameDownloadBackend
	var voicePacks *system.VoicePackBackend
	var launchGuardDB *database.DB
	if db != nil {
		candidate := system.NewGameDownloadBackend(db, dataDir, settingsStore, &http.Client{Transport: network}, buildinfo.Version)
		if importErr := candidate.ImportLegacy(ctx); importErr != nil {
			log.Printf("download records not adopted, download features disabled: %v", importErr)
		} else {
			downloads = candidate
			launchGuardDB = db
		}
		voicePacks = system.NewVoicePackBackend(db, dataDir, settingsStore, &http.Client{Transport: network}, buildinfo.Version)
		voicePacks.SetGamePrefixResolver(protonRuntime.currentPrefix)
	}

	// Accounts: the key backend only decides whether persistence is available;
	// the shared database still serves theme caches, gacha and the gallery when
	// accounts fall back to memory. A future UI can write the preference file;
	// CLI and environment overrides never rewrite it.
	accountPreferencePath := filepath.Join(configRoot, "account-backend.json")
	storedBackend, prefErr := loadLinuxAccountPreference(accountPreferencePath)
	if prefErr != nil {
		log.Printf("account backend preference unreadable, using auto: %v", prefErr)
		storedBackend = accounts.BackendAuto
	}
	backendChoice, backendErr := resolveLinuxAccountBackend(accountBackendFlag, accountBackendEnv, storedBackend)
	if backendErr != nil {
		log.Fatalf("invalid account backend: %v", backendErr)
	}
	// Start with the in-memory session so the window can open immediately. The
	// selected key backend, persistent store and Tajiduo wiring initialize in a
	// background worker after window creation, then upgrade this session.
	accountStore := newLinuxAccountSession(accounts.NewMemoryStore())
	windowCtx, cancelWindow := context.WithCancel(ctx)
	defer cancelWindow()
	accountBackendRuntime := newLinuxAccountBackendRuntime(accountPreferencePath, accountBackendFlag, accountBackendEnv, accountStore.StorageKind())

	feed := news.NewClient()
	feed.HTTP.Transport = network
	feedClient := feed.HTTP

	announcements := system.NewLauncherNews(db, feed, filepath.Join(cacheRoot, "cache", "news"))
	if db != nil {
		if _, importErr := db.RunImport(ctx, news.Domain, news.ImportVersion, announcements.ImportLegacy); importErr != nil {
			log.Printf("news cache not adopted, keeping stored records: %v", importErr)
		}
	}
	var brandingStore *brandingcache.Cache
	if db != nil {
		candidate, cacheErr := brandingcache.Open(db, filepath.Join(dataDir, "branding"))
		if cacheErr != nil {
			log.Printf("branding cache unavailable: %v", cacheErr)
		} else {
			brandingStore = candidate
			if _, importErr := db.RunImport(ctx, brandingcache.Domain, brandingcache.ImportVersion, candidate.ImportLegacy); importErr != nil {
				log.Printf("branding cache not adopted, keeping stored records: %v", importErr)
			}
		}
	}

	// Local gacha archives and the optional community wiki supplement.
	var wishArchives *system.WishArchives
	var bwikiStore *bwiki.Store
	if db != nil {
		candidate, wishErr := system.NewWishArchives(db, dataDir)
		if wishErr != nil {
			log.Printf("wish archive backend unavailable: %v", wishErr)
		} else {
			if wiki, wikiErr := bwiki.Open(db, filepath.Join(cacheRoot, "cache", "bwiki"), feedClient); wikiErr != nil {
				log.Printf("community wiki cache unavailable: %v", wikiErr)
			} else {
				bwikiStore = wiki
				candidate.SetBWiki(wiki)
			}
			if importErr := candidate.ImportLegacy(ctx); importErr != nil {
				log.Printf("wish archives unavailable because legacy records were not adopted: %v", importErr)
			} else {
				wishArchives = candidate
			}
		}
	}
	var wishImages *system.WishImages
	if db != nil {
		images, imageErr := system.NewWishImages(db, filepath.Join(cacheRoot, "cache", "gamemedia"), feedClient)
		if imageErr != nil {
			log.Printf("wish item images unavailable: %v", imageErr)
		} else {
			if bwikiStore != nil {
				images.SetBWiki(bwikiStore)
			}
			wishImages = images
		}
	}

	// Hethereau gallery: XDG data for custom backgrounds and XDG cache for
	// thumbnails; the selected Proton prefix contributes exported media roots.
	var galleryBackend *system.GalleryBackend
	if db != nil {
		candidate, galleryErr := system.NewGalleryBackendWithOptions(db, system.GalleryBackendOptions{
			DataRoot:      dataDir,
			ThumbCacheDir: filepath.Join(cacheRoot, "cache", "gallery", "thumbnails"),
			PrefixForRoot: protonRuntime.currentPrefix,
		})
		if galleryErr != nil {
			log.Printf("gallery backend unavailable: %v", galleryErr)
		} else {
			galleryBackend = candidate
			defer candidate.Close()
		}
	}

	var playTimeBackend *system.PlayTimeBackend
	if db != nil {
		candidate, playErr := system.NewPlayTimeBackend(ctx, db)
		if playErr != nil {
			log.Printf("playtime backend unavailable: %v", playErr)
		} else {
			playTimeBackend = candidate
			defer playTimeBackend.Close()
		}
	}

	uitext.Register()
	model := state.InitialNormal()
	if homeDir != "" {
		homeForGames := homeDir
		if resolved, err := filepath.EvalSymlinks(homeDir); err == nil && resolved != "" {
			homeForGames = resolved
		}
		gamesDir := filepath.Join(homeForGames, "Games")
		if err := ensureUserDirectory(gamesDir); err != nil {
			log.Printf("default games directory unavailable: %v", err)
		} else {
			model.Download.DefaultInstallRoot = filepath.Join(gamesDir, "NevernessToEverness")
		}
	}
	model.Proton = state.ProtonSettingsState{
		Settings: protonRuntime.currentSettings(), Capabilities: protonDetection.Capabilities,
		Candidates: protonDetection.Candidates, CandidateCount: protonDetection.CandidateCount, Loaded: true,
	}
	if status, statusErr := accountBackendRuntime.StatusAccountStorage(); statusErr != nil {
		model.Proton.Account.DetectError = statusErr.Error()
	} else {
		// Only a local file read happens before the window exists. External
		// Secret Service/Bitwarden probes run asynchronously after startup.
		model.Proton.Account.Status = status
		model.Proton.Account.Loaded = true
	}
	mainShell := launcher.NewShell(model)
	mainShell.FixedWindow = true
	mainShell.DataDir = configRoot
	mainShell.LocalDataDir = dataDir
	mainShell.LogsDir = logsDir
	if settingsStore != nil {
		mainShell.ManagedStore = system.NativeSettingsStore{Store: settingsStore}
	} else {
		mainShell.ManagedStore = &linuxStore{pref: launcher.ManagedPreferences{GameRoot: cfg.gameRoot}}
	}
	if cfg.gameRoot != "" {
		mainShell.InitialManagedRoot = cfg.gameRoot
	}
	launchGuard := system.NewLaunchGuard(launchGuardDB, dataDir)
	backend := &linuxManagedBackend{cfg: cfg, accounts: accountStore, opener: loginUIExe, client: &http.Client{Transport: network}, downloads: downloads, launchGuard: launchGuard, playTime: playTimeBackend, proton: protonRuntime}
	mainShell.ManagedBackend = backend
	mainShell.ProtonBackend = protonRuntime
	mainShell.AccountStorageBackend = accountBackendRuntime
	if downloads != nil {
		downloads.PrefixForRoot = protonRuntime.currentPrefix
		mainShell.GameDownloads = downloads
		mainShell.MigrateGame = downloads.MigrateGame
		mainShell.GameUsage = downloads.GameUsage
	}
	if voicePacks != nil {
		mainShell.VoicePackBackend = voicePacks
	}
	if playTimeBackend != nil {
		mainShell.PlayTimeBackend = playTimeBackend
	}
	mainShell.ScreenshotFolder = system.ScreenshotFolder
	mainShell.CheckConnectivity = func(ctx context.Context) [4]bool {
		return system.CheckConnectivity(ctx, &http.Client{Transport: network})
	}
	mainShell.OpenURL = openExternal
	mainShell.HomeAccounts = func(ctx context.Context, _ uint64) ([]state.SavedAccount, string, error) {
		list, last, err := accountStore.ListBasic(ctx)
		if err != nil {
			return nil, "", err
		}
		out := make([]state.SavedAccount, 0, len(list))
		for _, account := range list {
			out = append(out, state.SavedAccount{ID: account.ID, Label: account.Label, Protection: account.ProtectionBackend()})
		}
		return out, last, nil
	}
	mainShell.HomeAccountUse = func(_ context.Context, id string) error {
		return accountStore.SetLast(id)
	}
	if db != nil {
		openCtx, openCancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
		play, openErr := system.ClaimOpening(openCtx, db, buildinfo.Version)
		openCancel()
		if openErr != nil {
			log.Printf("open animation claim failed: %v", openErr)
		} else {
			mainShell.PlayOpening = play
		}
	}

	mainShell.Model, _ = state.Reduce(mainShell.Model, state.Event{
		Kind: state.UIPreferencesLoaded, CloseToTray: saved.UI.CloseToTray, AccentFollow: saved.UI.AccentFollow, CheckUpdates: saved.UI.CheckUpdates,
	})
	downloadPrefs := saved.Downloads
	if downloadPrefs == (launchsettings.Downloads{}) {
		downloadPrefs = launchsettings.DefaultDownloads()
	}
	mainShell.Model, _ = state.Reduce(mainShell.Model, state.Event{
		Kind: state.DownloadSettingsLoaded, DownloadSettings: state.DownloadPreferences{RateLimitKiB: downloadPrefs.RateLimitKiB},
	})
	mainShell.Model.Network = netState
	selfUpdate(mainShell, exe, cacheRoot, db, network, settingsStore, saved)
	if settingsStore != nil {
		mainShell.NetworkBackend = system.SystemNetwork{Network: network, Store: settingsStore}
	} else {
		mainShell.NetworkBackend = linuxNetworkBackend{network: network}
	}
	if settingsStore != nil {
		mainShell.SaveUIChoices = func(closeToTray, accentFollow, checkUpdates bool) {
			saveCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if err := settingsStore.Update(saveCtx, func(st *launchsettings.Settings) {
				st.UI = launchsettings.UI{CloseToTray: closeToTray, AccentFollow: accentFollow, CheckUpdates: checkUpdates}
			}); err != nil {
				log.Printf("save launcher window choices: %v", err)
			}
		}
	}

	// Radio and appearance preferences live in XDG config, independent of the
	// settings mirror and shared database.
	radioPath := filepath.Join(configRoot, "radio.json")
	radio, radioErr := launchsettings.LoadRadio(radioPath)
	hadRadio := radio.Theme != ""
	mainShell.Model.Station.SaveFailed = radioErr != nil
	mainShell.Model.Station.StationPreferences = state.StationPreferences{
		Privacy: radio.Privacy, HideNews: radio.HideNews, HideTime: radio.HideTime, HideEnergy: radio.HideEnergy,
		HideOnLaunch: radio.HideOnLaunch, RestoreOnExit: radio.RestoreOnExit, Prebuild: radio.Prebuild,
		PausePreload: radio.PausePreload, Telemetry: radio.Telemetry, WelcomeVersion: radio.WelcomeVersion,
		GameLimitKiB: radio.GameLimitKiB, Brightness: radio.Brightness,
	}
	stationState := &mainShell.Model.Station
	if radioErr == nil && radio.Theme == "" {
		radio.Theme = "radio"
		if priorSettingsErr == nil && !saved.UI.AccentFollow {
			radio.Theme = "classic"
		}
		if persist {
			stationState.SaveFailed = launchsettings.SaveRadio(radioPath, radio) != nil
		}
	}
	stationState.Classic = radio.Theme == "classic"
	stationState.Notifications, stationState.GameQuiet, stationState.NightQuiet = radio.Notifications, radio.GameQuiet, radio.NightQuiet
	if downloads != nil {
		mainShell.PreloadPolicy = downloads.SetGamePreloadPolicy
		mainShell.PrebuildPolicy = downloads.SetPrebuild
		downloads.SetPrebuild(stationState.Prebuild)
	}
	stationState.Cover, stationState.Rotation = radio.Cover, radio.Rotation
	stationState.VerifiedRoot, stationState.VerifiedUnix = radio.VerifiedRoot, radio.VerifiedUnix
	copy(stationState.Favorites[:], radio.Favorites)
	for i, a := range radio.Alerts {
		if i < len(stationState.Alerts) {
			stationState.Alerts[i] = state.EnergyAlert(a)
		}
	}
	if radioErr == nil && len(radio.Favorites) > 1 {
		switch radio.Rotation {
		case "daily":
			stationState.Cover = radio.Favorites[(time.Now().Unix()/86400)%int64(len(radio.Favorites))]
		case "start":
			current := stationState.Cover
			stationState.Cover = radio.Favorites[0]
			for i, id := range radio.Favorites {
				if id == current {
					stationState.Cover = radio.Favorites[(i+1)%len(radio.Favorites)]
					break
				}
			}
			radio.Cover = stationState.Cover
			if persist {
				if err := launchsettings.SaveRadio(radioPath, radio); err != nil {
					stationState.SaveFailed = true
				}
			}
		}
	}
	mainShell.SaveStation = func(p state.StationPreferences) error {
		radio.Theme = "radio"
		if p.Classic {
			radio.Theme = "classic"
		}
		radio.Notifications, radio.GameQuiet, radio.NightQuiet = p.Notifications, p.GameQuiet, p.NightQuiet
		radio.Cover, radio.Rotation = p.Cover, p.Rotation
		radio.VerifiedRoot, radio.VerifiedUnix = p.VerifiedRoot, p.VerifiedUnix
		radio.Favorites = nil
		radio.Alerts = nil
		for _, a := range p.Alerts {
			if a.Key != "" {
				radio.Alerts = append(radio.Alerts, launchsettings.RadioAlert(a))
			}
		}
		for _, id := range p.Favorites {
			if id != "" {
				radio.Favorites = append(radio.Favorites, id)
			}
		}
		radio.Privacy = p.Privacy
		radio.HideNews = p.HideNews
		radio.HideTime = p.HideTime
		radio.HideEnergy = p.HideEnergy
		radio.HideOnLaunch = p.HideOnLaunch
		radio.RestoreOnExit = p.RestoreOnExit
		radio.PausePreload = p.PausePreload
		radio.Prebuild = p.Prebuild
		radio.Telemetry = p.Telemetry
		radio.WelcomeVersion = p.WelcomeVersion
		radio.GameLimitKiB = p.GameLimitKiB
		radio.Brightness = p.Brightness
		if !persist {
			return nil
		}
		if err := launchsettings.SaveRadio(radioPath, radio); err != nil {
			log.Printf("save radio preferences: %v", err)
			return err
		}
		return nil
	}
	mainShell.Notify = func(ctx context.Context, body string) error {
		return mygo.NewNotification(mygo.NotificationOptions{Title: "Oddward", Body: launcher.Localize(body)}).ShowContext(ctx)
	}
	mainShell.CloudLog = journal
	mainShell.CloudSystem, mainShell.CloudStack = cloudSystem, cloudStack
	mainShell.TelemetryURL = buildinfo.TelemetryURL
	mainShell.TelemetryVersion = buildinfo.Version
	mainShell.Telemetry = system.NewTelemetry(mainShell.TelemetryURL, mainShell.TelemetryVersion, mainShell.DataDir, network)
	mainShell.PrepareWelcome(priorSettingsErr == nil || hadRadio)

	if wishArchives != nil {
		mainShell.WishBackend = wishArchives
		mainShell.WishLocation = time.Local
	}
	if wishImages != nil {
		mainShell.WishImages = wishImages
	}
	if galleryBackend != nil {
		mainShell.GalleryBackend = galleryBackend
		mainShell.OpenGalleryVideo = video.Open
	}
	var clearGalleryThumbs func(context.Context) error
	if galleryBackend != nil {
		clearGalleryThumbs = galleryBackend.ClearThumbCache
	}
	var clearLogs func(context.Context) error
	if logWriter != nil {
		clearLogs = logWriter.Clear
	}
	mainShell.StorageBackend = &system.StorageSystem{
		DataRoot:           dataDir,
		CacheRoot:          cacheRoot,
		SettingsDir:        configRoot,
		DB:                 db,
		ClearGalleryThumbs: clearGalleryThumbs,
		ClearLogs:          clearLogs,
	}

	// Official branding cache paints the cached logo/slogan immediately; the
	// live announcement source refreshes them afterwards.
	if brandingStore != nil {
		adapter := brandingCacheAdapter{cache: brandingStore}
		mainShell.BrandingCache = adapter
		if record, loadErr := adapter.Load(context.Background()); loadErr == nil {
			if len(record.Logo) > 0 {
				if art, decodeErr := ui.DecodeBitmap(record.Logo); decodeErr == nil {
					mainShell.Logo = art
				}
			}
			if len(record.Image) > 0 {
				if art, decodeErr := ui.DecodeBitmap(record.Image); decodeErr == nil {
					mainShell.Slogan = art
					mainShell.BrandingSlogan = record.Slogan
					mainShell.BrandingVersion = record.VersionName
				}
			}
		}
	}
	if *background != "" || *poster != "" {
		mainShell.BackgroundOverride = true
	}
	if art, tone, ok, loadErr := launcher.LoadPosterAndAccent(*background, *poster); loadErr == nil {
		if art != nil {
			mainShell.Poster = art
			if ok {
				mainShell.Accent = tone
			}
		}
	} else {
		log.Printf("static background unavailable: %v", loadErr)
	}
	if art, loadErr := launcher.LoadArtwork(*logo); loadErr == nil {
		if art != nil {
			mainShell.Logo = art
			mainShell.LogoLocal = true
		}
	} else {
		log.Printf("logo unavailable: %v", loadErr)
	}
	if art, loadErr := launcher.LoadArtwork(*slogan); loadErr == nil {
		if art != nil {
			mainShell.Slogan = art
			mainShell.SloganLocal = true
		}
	} else {
		log.Printf("slogan unavailable: %v", loadErr)
	}
	if art, loadErr := launcher.LoadArtwork(*newsArt); loadErr == nil {
		mainShell.News = art
	} else {
		log.Printf("news artwork unavailable: %v", loadErr)
	}
	if *background != "" {
		if info, statErr := os.Stat(*background); statErr == nil && !info.IsDir() {
			if player, openErr := video.Open(*background); openErr == nil {
				mainShell.Player = player.SetLoop(true).SetMuted(true)
			} else {
				log.Printf("background unavailable: %v", openErr)
			}
		} else {
			log.Print("background unavailable: local file not found")
		}
	}
	if *background == "" && *poster == "" {
		mediaCacheDir := filepath.Join(cacheRoot, "cache", "launcher-media")
		makeBgSource := func() launcher.BackgroundSource {
			return system.NewLauncherBackground(mediaCacheDir, network)
		}
		mainShell.NewBackgroundSource = makeBgSource
		usedCustomBG := false
		if galleryBackend != nil {
			bgCtx, bgCancel := context.WithTimeout(context.Background(), 2*time.Second)
			img, bgErr := galleryBackend.LoadCustomBackground(bgCtx)
			bgCancel()
			if bgErr != nil {
				log.Printf("custom static background unavailable: %v", bgErr)
			} else if img != nil {
				mainShell.Poster = ui.NewBitmap(img)
				if tone, ok := launcher.ArtAccent(img); ok {
					mainShell.Accent = tone
				}
				mainShell.Model.CustomBackground = true
				usedCustomBG = true
			}
		}
		if !usedCustomBG {
			mainShell.BackgroundSource = makeBgSource()
		}
	}

	mygo.App.WhenReady(func() {
		mainShell.SetLanguage = mygo.App.SetLocale
		mainShell.Model.Station.Language = mygo.App.ChosenLocale()
		winOpts := mygo.WindowOptions{
			Title:             "Oddward",
			Width:             1280,
			Height:            720,
			MinWidth:          1280,
			MinHeight:         720,
			MaxWidth:          1280,
			MaxHeight:         720,
			DisableResize:     true,
			DisableMaximize:   true,
			DisableFullScreen: true,
			TitleBarStyle:     mygo.TitleBarHidden,
			HideWindowButtons: true,
			BackgroundColor:   "#0D1218",
		}
		winOpts.Content = ui.View(mainShell.View)
		w := mygo.NewWindow(winOpts)
		if w == nil {
			log.Print("failed to create launcher window")
			mygo.App.Quit()
			return
		}
		pickDirectory := func(ctx context.Context, title, label string) (string, error) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: w, Title: title, ButtonLabel: label, Directory: true, CreateDirectories: true})
			if err != nil {
				return "", err
			}
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if len(paths) == 0 {
				return "", nil
			}
			selected := paths[0]
			if resolved, err := filepath.EvalSymlinks(selected); err == nil {
				selected = resolved
			}
			return selected, nil
		}
		pickFile := func(ctx context.Context, title, label string) (string, error) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: w, Title: title, ButtonLabel: label})
			if err != nil {
				return "", err
			}
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if len(paths) == 0 {
				return "", nil
			}
			return paths[0], nil
		}
		mainShell.PickGameDirectory = func(ctx context.Context) (string, error) {
			return pickDirectory(ctx, launcher.Localize("定位已有的异环游戏"), launcher.Localize("选择游戏目录"))
		}
		mainShell.PickProtonExecutable = func(ctx context.Context) (string, error) {
			return pickFile(ctx, launcher.Localize("选择 Proton 可执行文件"), launcher.Localize("选择"))
		}
		mainShell.PickProtonPrefix = func(ctx context.Context) (string, error) {
			return pickDirectory(ctx, launcher.Localize("选择 Proton 前缀目录"), launcher.Localize("选择目录"))
		}
		mainShell.PickProtonHelper = func(ctx context.Context) (string, error) {
			return pickFile(ctx, launcher.Localize("选择 cnhelper.exe"), launcher.Localize("选择"))
		}
		mainShell.PickLibraryTarget = func(ctx context.Context) (string, error) {
			return pickDirectory(ctx, launcher.Localize("选择独立空目录或上次任务的目标目录"), launcher.Localize("选择目标目录"))
		}
		mainShell.PickWishImport = func(ctx context.Context) (string, error) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: w, Title: launcher.Localize("导入抽卡档案"), Filters: []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}}})
			if ctxErr := ctx.Err(); ctxErr != nil {
				return "", ctxErr
			}
			if err != nil || len(paths) == 0 {
				return "", err
			}
			return paths[0], nil
		}
		mainShell.PickWishExport = func(ctx context.Context, suggested string, format state.WishFormat) (string, error) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			title := launcher.Localize("导出 Oddward 完整档案")
			if format == state.WishNTEUID {
				title = launcher.Localize("导出 NTEUID 互通档案")
			}
			path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: w, Title: title, DefaultPath: suggested, Filters: []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}}})
			if ctxErr := ctx.Err(); ctxErr != nil {
				return "", ctxErr
			}
			if err != nil {
				return "", err
			}
			if path != "" && !strings.EqualFold(filepath.Ext(path), ".json") {
				path += ".json"
			}
			return path, nil
		}
		mainShell.PickGalleryDirectory = func(ctx context.Context, title string) (string, error) {
			return pickDirectory(ctx, title, launcher.Localize("选择文件夹"))
		}
		mainShell.PickGalleryExportFile = func(ctx context.Context, suggested string) (string, error) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: w, Title: launcher.Localize("导出摄影作品"), DefaultPath: suggested})
			if ctxErr := ctx.Err(); ctxErr != nil {
				return "", ctxErr
			}
			return path, err
		}
		mainShell.PickPlayTimeExport = func(ctx context.Context, suggested string, format state.PlayTimeExportFormat) (string, error) {
			ext := "json"
			if format == state.PlayTimeExportCSV {
				ext = "csv"
			}
			path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: w, Title: launcher.Localize("导出游戏时长记录"), DefaultPath: suggested, Filters: []mygo.FileFilter{{Name: "导出", Extensions: []string{ext}}}})
			if err != nil {
				return "", err
			}
			if path != "" && !strings.EqualFold(filepath.Ext(path), "."+ext) {
				path += "." + ext
			}
			return path, nil
		}
		mainShell.WriteClipboardImage = func(data []byte) error { return mygo.Clipboard.WriteImage(data) }
		mainShell.OpenFolder = func(path string) {
			if path == "" {
				return
			}
			go func() {
				if err := mygo.Shell.OpenPath(path); err != nil {
					log.Printf("open folder failed: %v", err)
				}
			}()
		}
		mainShell.RevealFile = func(path string) {
			if path != "" {
				go mygo.Shell.ShowItemInFolder(path)
			}
		}
		installLinuxWindowControls(w, mainShell)
		mainShell.TrayAvailable = trayHostAvailable
		installTray(w, mainShell)
		go trayHostProbeState.watch(windowCtx, func() {
			if windowCtx.Err() != nil {
				return
			}
			mygo.RunOnMain(func() {
				if windowCtx.Err() == nil {
					restoreAfterTrayLoss(w, mainShell)
				}
			})
		})
		mainShell.RequestFrame = w.Invalidate
		// Source starts async reads only after RequestFrame is bound so results
		// always wake the UI thread.
		mainShell.Source = announcements
		w.Invalidate()
		installLinuxWindowClose(w, mainShell, func() {
			cancelWindow()
			mainShell.Dispose()
		})
		// Probe availability off the UI thread after the window is created;
		// a hanging Bitwarden CLI or D-Bus service must not delay first paint.
		mainShell.Dispatch(state.Event{Kind: state.AccountBackendDetect})
		// Persistent account initialization also runs after the window exists:
		// opening the key backend can wait on an unlock prompt or a slow CLI.
		if persist && db != nil {
			startLinuxPersistentAccounts(windowCtx, func(callCtx context.Context) (*accounts.Store, error) {
				return openLinuxPersistentAccounts(callCtx, db, dataDir, backendChoice, passwordPromptFor(exe), log.Printf)
			}, func(store *accounts.Store) {
				if err := accountStore.upgrade(windowCtx, store); err != nil {
					if windowCtx.Err() == nil && !errors.Is(err, errMemorySessionSelected) {
						log.Printf("account store upgrade failed, keeping memory session: %v", err)
					}
					return
				}
				var tajiduoBackend *system.TajiduoBackend
				if wishArchives != nil {
					if checkInRecords, checkErr := checkin.Open(db, filepath.Join(dataDir, "checkin")); checkErr != nil {
						log.Printf("check-in ledger unavailable: %v", checkErr)
					} else if client, clientErr := tajiduo.NewClient(tajiduo.Config{HTTPClient: &http.Client{Transport: network}}); clientErr != nil {
						log.Printf("Tajiduo client unavailable: %v", clientErr)
					} else {
						tajiduoBackend = system.NewTajiduoBackend(db, store, client, wishArchives, checkInRecords)
						tajiduoBackend.SetCurtainWeights(&http.Client{Transport: network}, "")
					}
				}
				mygo.RunOnMain(func() {
					if windowCtx.Err() != nil {
						if tajiduoBackend != nil {
							tajiduoBackend.Close()
						}
						return
					}
					accountBackendRuntime.setActiveKind(store.StorageKind())
					if tajiduoBackend != nil {
						mainShell.CloseTajiduo = tajiduoBackend.Close
						mainShell.WishLinkBackend = tajiduoBackend
						mainShell.TajiduoSessionBackend = tajiduoBackend
						mainShell.CheckInBackend = tajiduoBackend
					}
					mainShell.Dispatch(state.Event{Kind: state.HomeAccountsLoad})
					mainShell.Dispatch(state.Event{Kind: state.AccountBackendDetect})
				})
			}, log.Printf)
		}
	})
	mygo.App.OnWindowAllClosed(func() {
		cancelWindow()
		mygo.App.Quit()
	})
	if err := mygo.App.Run(); err != nil {
		log.Printf("launcher stopped with error: %v", err)
		os.Exit(1)
	}
}
