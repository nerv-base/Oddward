// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"bytes"
	"context"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"

	"github.com/nerv-base/Oddward/internal/launcher/state"
	"github.com/nerv-base/Oddward/internal/news"
	"github.com/nerv-base/Oddward/internal/uitext"
)

// Source reads the official public announcements. The launcher only draws
// what it returns: a nil Source leaves the board in its reading state and
// touches no network at all, which is what the unit tests use.
type Source interface {
	Feed(ctx context.Context) (news.Feed, error)
	Detail(ctx context.Context, url string) (news.Detail, error)
}

type cachedNewsSource interface {
	CachedFeed(context.Context) (news.Feed, error)
}

// BrandingSource reads the official CN logo, slogan and named version without
// coupling the announcement board to the home artwork refresh.
type BrandingSource interface {
	LogoAsset(context.Context) ([]byte, error)
	SloganAsset(context.Context, news.Slogan) ([]byte, news.Slogan, error)
	VersionName(context.Context) (number, name, articleURL string, err error)
}

// BrandingRecord is the verified cache entry exchanged with the launcher.
type BrandingRecord struct {
	Logo        []byte
	Image       []byte
	Slogan      news.Slogan
	VersionName news.VersionName
}

// BrandingCache persists one verified CN branding record independently of
// settings, accounts, game resources, and announcement artwork.
type BrandingCache interface {
	Load(context.Context) (BrandingRecord, error)
	Save(context.Context, BrandingRecord) error
}

// A finished background read, handed to the UI thread through a buffered
// channel of capacity one so that no goroutine ever touches the Model.
type newsResult struct {
	token   uint64
	rows    state.NewsRow
	banners state.BannerRow
	err     error
	cached  bool
}

type detailResult struct {
	token uint64
	body  string
	err   error
}

const brandingRetryDelay = 30 * time.Second

type brandingResult struct {
	logo        []byte
	logoImg     image.Image
	image       []byte
	sloganImg   image.Image
	slogan      news.Slogan
	versionName news.VersionName
	logoOnly    bool
	retry       bool
	err         error
}

func decodeImageRGBA(data []byte) image.Image {
	if len(data) == 0 {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba
	}
	b := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	xdraw.Copy(dst, image.Point{}, img, b, xdraw.Src, nil)
	return dst
}

// Shell owns UI-thread state. No element or build context escapes a frame.
// The mock clock is advanced by the UI, not goroutines or wall-clock tests.
type Shell struct {
	WindowOccluded func() bool
	PlayOpening    bool
	SetLanguage    func(string)
	StationServices
	LibraryServices
	library               libraryRuntime
	station               stationTasks
	Model                 state.Model
	WishLinkBackend       WishLinkBackend
	TajiduoSessionBackend TajiduoSessionBackend
	CloseTajiduo          func()
	wishLink              wishLinkMedia
	WishBackend           WishArchiveBackend
	WishImages            wishImageSource
	wishIcons             wishIconMedia
	WishLocation          *time.Location
	PickWishImport        func(context.Context) (string, error)
	PickWishExport        func(context.Context, string, state.WishFormat) (string, error)
	wish                  wishArchives
	GalleryBackend        GalleryBackend
	OpenGalleryVideo      func(string) (*ui.VideoPlayer, error)
	PickGalleryDirectory  func(context.Context, string) (string, error)
	PickGalleryExportFile func(context.Context, string) (string, error)
	WriteClipboardImage   func([]byte) error
	RevealFile            func(string)
	gallery               galleryRuntime
	PlayTimeBackend       PlayTimeBackend
	PickPlayTimeExport    func(context.Context, string, state.PlayTimeExportFormat) (string, error)
	playtime              playtimeRuntime
	FixedWindow           bool
	ManagedBackend        ManagedBackend
	ManagedStore          ManagedStore
	PickGameDirectory     func(context.Context) (string, error)
	ManagedPathInput      string
	InitialManagedRoot    string
	managedOut            chan managedResult
	managedProgress       chan state.Event
	managedCancel         context.CancelFunc
	managedPlan           GamePlan
	gameSession           GameSession
	managedPlanRoot       string
	managedSave           chan ManagedPreferences
	managedSaveStarted    bool
	Player                *ui.VideoPlayer
	nextPlayer            *ui.VideoPlayer
	BackgroundSource      BackgroundSource
	NewBackgroundSource   func() BackgroundSource
	backgroundOut         chan backgroundResult
	backgroundCancel      context.CancelFunc
	activeBackground      BackgroundSource
	localVideoPath        string
	deferredVideo         videoLoad
	Slogan                *ui.Bitmap
	Logo                  *ui.Bitmap
	News                  *ui.Bitmap
	Poster                *ui.Bitmap
	// StaminaIcon and CityStaminaIcon are the embedded official resource
	// icons used by the home stamina card.
	StaminaIcon     *ui.Bitmap
	CityStaminaIcon *ui.Bitmap
	// RoleAvatar is decoded from the role-home portrait once per status read.
	RoleAvatar *ui.Bitmap
	// staminaOpen keeps the home daily-note popover open across frames.
	staminaOpen bool
	// playtimeOpen keeps the home playtime popover open across frames.
	playtimeOpen bool
	// newsCollapsed lets the user collapse the home broadcast deck into a
	// compact ticker pill to maximize unobstructed wallpaper.
	newsCollapsed bool
	// transferPeek keeps the hover transfer card open while the pointer moves
	// from the bottom capsule up into the summary card.
	transferPeek    bool
	transferHistory transferHistory
	// locateShown is the first-run link this frame's home built. It hangs in
	// the strip the media lane reveals over, so View paints it after the lane
	// and the lane ignores pointer moves over it.
	locateShown bool
	// Accent is the launch tone derived from the poster (PosterAccent); the
	// zero value keeps the default tone.
	Accent      style.Color
	accentCache struct {
		classic   bool
		valid     bool
		accent    style.Color
		follow    bool
		tone      style.Color
		onTone    style.Color
		toneText  style.Color
		companion style.Color
		warning   style.Color
	}
	auraCache struct {
		canvas   *ui.Canvas
		w, h     int
		scale    float32
		tone     style.Color
		toneText style.Color
	}
	bannerMedia     bannerMedia
	bannerRotation  bannerRotation
	bannerSlide     bannerSlide
	mediaFocus      ui.Element
	navigationFocus ui.Element
	rx              shellReactive
	Minimize        func()
	Maximize        func()
	CloseWindow     func()
	// RequestClose handles the in-window close button; nil dispatches RequestQuit.
	RequestClose func()
	// HideWindow keeps Oddward running in the tray; OpenFolder reveals a
	// folder in Explorer. Both are nil in tests and headless builds.
	HideWindow func()
	// TrayAvailable reports whether a tray host can restore a hidden window.
	// Nil means no extra platform condition beyond HideWindow/ShowWindow.
	TrayAvailable func() bool
	OpenFolder    func(string)
	// OpenURL sends a link to the system browser.
	OpenURL func(string)
	// SaveUIChoices persists the two launcher window and theming choices.
	SaveUIChoices func(closeToTray, accentFollow, checkUpdates bool)
	// HomeAccounts lists remembered accounts; HomeAccountUse makes one the next
	// account the game login window proposes. Both stay nil in tests.
	HomeAccounts   func(ctx context.Context, request uint64) ([]state.SavedAccount, string, error)
	HomeAccountUse func(ctx context.Context, id string) error
	DataDir        string
	// LocalDataDir is the local application cache/database root (%LOCALAPPDATA%\Oddward)
	// when distinct from DataDir (%APPDATA%\Oddward).
	LocalDataDir    string
	LogsDir         string
	StorageBackend  StorageBackend
	storageOut      chan state.Event
	theme           *ui.Theme
	clockPaused     bool
	now             time.Time
	pending         *demoOperation
	ctx             context.Context
	cancel          context.CancelFunc
	Source          Source
	BrandingCache   BrandingCache
	BrandingSlogan  news.Slogan
	BrandingVersion news.VersionName
	SloganLocal     bool
	LogoLocal       bool
	// RequestFrame must be safe to call from a worker. Set it before Source
	// begins work; production binds the native window's Invalidate method.
	RequestFrame    func()
	newsOut         chan newsResult
	detailOut       chan detailResult
	brandingOut     chan brandingResult
	newsPending     bool
	detailPending   bool
	brandingPending bool
	brandingStarted bool
	brandingRetryAt time.Time
	// GameDownloads performs native work through the injected system boundary.
	GameDownloads GameDownloads
	download      downloadWork
	DownloadForm  DownloadForm
	// VoicePackBackend manages voice pack reconciliation, downloads, and safe AudioCulture switching.
	VoicePackBackend        VoicePackBackend
	voicepack               voicePackWork
	UpdateBackend           UpdateBackend
	UpdateNotesBackend      UpdateNotesBackend
	PostUpdatePromptFrom    string
	PostUpdatePromptPending bool
	postUpdatePrompted      bool
	updateNotesMedia        updateNotesMedia
	NetworkBackend          NetworkBackend
	NetworkForm             NetworkForm
	ProtonBackend           ProtonSettingsBackend
	AccountStorageBackend   AccountStorageBackend
	ProtonForm              ProtonForm
	PickProtonExecutable    func(context.Context) (string, error)
	PickProtonPrefix        func(context.Context) (string, error)
	PickProtonHelper        func(context.Context) (string, error)
	workOut                 chan state.Event
	accountDetectMu         sync.Mutex
	accountDetectCancel     context.CancelFunc
	updateProgress          chan state.Event
	updateAutoChecked       bool
	// CheckInBackend signs and reads the saved Tajiduo link. A nil backend
	// leaves the page in its unlinked state and touches no network.
	CheckInBackend CheckInBackend
	checkinOut     chan state.Event
	checkinStarted bool
	// The home account row reads the saved list once, off the UI thread.
	accountOut       chan state.Event
	accountsPending  bool
	accountsStarted  bool
	homeAccountsRead uint64
	checkinVisit     bool
	checkinVisitPage state.Page
	// checkinAutoBusy serializes automatic-switch writes; checkinLaunch asks
	// for one automatic attempt after the user starts the game.
	checkinAutoBusy bool
	checkinLaunch   bool
	// Shown runs once, off the UI thread, after the first frame is built; the
	// installed build marks its version healthy there.
	Shown     func()
	shownDone bool
	// LoginBackend logs in for the game that is waiting; nil when none is.
	LoginBackend LoginBackend
	LoginForm    LoginForm
	// ShowLogin shows or hides the separate login window.
	ShowLogin  func(open bool)
	loginShown bool

	// viewportW and viewportH are the window size from the last frame, taken in
	// View before tick so the icon prefetch can size the first screen.
	viewportW, viewportH float32
}

type demoOperation struct {
	effect   state.Effect
	start    time.Time
	base     float64
	duration time.Duration
}

func NewShell(m state.Model) *Shell {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Shell{
		Model: m, ctx: ctx, cancel: cancel, theme: launcherTheme(), clockPaused: m.DemoPaused, FixedWindow: m.NormalMode,
		wishLink: wishLinkMedia{out: make(chan wishLinkResult, 4), prefOut: make(chan state.Event, 4)},
		wish:     wishArchives{out: make(chan wishArchiveResult, 4)},
		newsOut:  make(chan newsResult, 1), detailOut: make(chan detailResult, 1), brandingOut: make(chan brandingResult, 1),
		managedOut: make(chan managedResult, 8), managedProgress: make(chan state.Event, 1),
		managedSave: make(chan ManagedPreferences, 1),
		workOut:     make(chan state.Event, 8), updateProgress: make(chan state.Event, 1),
		checkinOut: make(chan state.Event, 8),
		accountOut: make(chan state.Event, 1),
		storageOut: make(chan state.Event, 8),
	}
	s.StaminaIcon = decodeBundledIcon(staminaIconData)
	s.CityStaminaIcon = decodeBundledIcon(cityStaminaIconData)
	s.NetworkForm = networkForm(m.Network)
	s.ProtonForm = protonFormFromSettings(m.Proton.Settings)
	s.initGallery()
	s.library.out = make(chan state.Event, 8)
	s.initPlayTime()
	if state.Active(m.Flow) {
		s.apply([]state.Effect{{Kind: state.Simulate, Flow: m.Flow, Token: m.Token}})
	}
	return s
}

func (s *Shell) Dispatch(e state.Event) {
	if c := s.rx.uiCtx.Load(); c != nil {
		s.now = c.Now()
	}
	if downloadProgressEvent(e.Kind) {
		e.Now = s.now
	}
	previous := s.Model
	var fx []state.Effect
	s.Model, fx = state.Reduce(s.Model, e)
	if previous.Overlay == state.OverlayInstallPath && previous.Managed.Root != "" && previous.Managed.Root != s.Model.Managed.Root {
		s.forgetInstallDraft(previous.Managed.Root)
	}
	if previous.Overlay == state.UpdateDetails && s.Model.Overlay != state.UpdateDetails {
		s.updateNotesMedia.dispose()
	}
	s.trackStationMotion(&e, &previous)
	if previous.Download != s.Model.Download || previous.Station.PausePreload != s.Model.Station.PausePreload {
		s.transferHistory.observe(&previous.Download, &s.Model.Download, s.Model.Station.PausePreload)
	}
	if e.Kind == state.StorageCleared && previous.Storage.Phase == state.StorageClearing && s.Model.Storage.Phase == state.StorageReady && (previous.Storage.ClearingKind == state.StorageCacheLogs || previous.Storage.ClearingKind == state.StorageCacheAll) {
		if s.CloudLog != nil {
			s.CloudLog.Clear()
		}
		s.station.feedback.events = nil
	}
	s.recordCloudEvents(&previous)
	if previous.Download.Phase != s.Model.Download.Phase || previous.Managed.Phase != s.Model.Managed.Phase {
		s.station.feedback.remember(s.Model.Download.Phase, s.Model.Managed.Phase)
	}
	if effect, show := s.Model.CollectNotice(&previous, s.now); show {
		fx = append(fx, effect)
	}
	if s.Model.Page == state.LauncherSettings && previous.Page != state.LauncherSettings {
		s.NetworkForm = networkForm(s.Model.Network)
		s.ProtonForm = protonFormFromSettings(s.Model.Proton.Settings)
	}
	if s.Model.Page == state.LauncherSettings && s.Model.SettingsSection == state.SettingsProton &&
		(previous.SettingsSection != state.SettingsProton || e.Kind == state.ProtonSettingsSaved) && !s.Model.Proton.Saving {
		s.ProtonForm = protonFormFromSettings(s.Model.Proton.Settings)
	}
	if s.Model.DemoPaused != previous.DemoPaused {
		if s.Model.DemoPaused {
			if s.rx.sig != nil {
				s.rx.sig.demoPauseAt = s.now
			}
		} else if s.pending != nil && s.rx.sig != nil && !s.rx.sig.demoPauseAt.IsZero() {
			now := s.now
			if c := s.rx.uiCtx.Load(); c != nil {
				now = c.Now()
				s.now = now
			}
			if !s.pending.start.IsZero() && now.After(s.rx.sig.demoPauseAt) {
				s.pending.start = s.pending.start.Add(now.Sub(s.rx.sig.demoPauseAt))
			}
			s.rx.sig.demoPauseAt = time.Time{}
		}
		s.clockPaused = s.Model.DemoPaused
	}
	if e.Kind == state.StationReport || e.Kind == state.StationCancel {
		if !previous.Station.Sending {
			s.station.reportID = ""
			s.station.feedback.reset()
			if s.Model.Station.ReportCode != "" {
				if s.CloudLog != nil {
					s.station.feedback.log = s.CloudLog.Snapshot(uint8(s.Model.Download.Phase), uint8(s.Model.Managed.Phase))
				}
				s.station.feedback.snapshot(s.CloudSystem, s.CloudStack, s.Model.Download.Phase, s.Model.Managed.Phase)
				s.station.reportID = newReportID()
			}
		}
	}
	s.stationWindow(previous)
	s.apply(fx)
	s.syncLoginWindow()
	s.notifyModelChange(previous, s.Model)
}

func (s *Shell) apply(fx []state.Effect) {
	for _, f := range fx {
		if s.applyProtonEffect(f) || s.applyDownloadEffect(f) || s.applyVoicePackEffect(f) || s.applyWishLinkEffect(f) || s.applyWishEffect(f) || s.applyCheckInEffect(f) || s.applyManagedEffect(f) || s.applyUpdateEffect(f) || s.applyLoginEffect(f) || s.applyGalleryEffect(f) || s.applyStorageEffect(f) || s.applyPlayTimeEffect(f) {
			continue
		}
		switch f.Kind {
		case state.ShowScreenshotFolder:
			if s.OpenFolder != nil {
				s.OpenFolder(f.Path)
			}
		case state.PickLibraryTarget, state.RunLibraryTask, state.StopLibraryTask:
			s.applyLibrary(f)
		case state.ShowStationNotification:
			if notify := s.Notify; notify != nil {
				title := s.Model.Station.Notices[0].Title
				go func() {
					ctx, cancel := context.WithTimeout(s.ctx, 5*time.Second)
					defer cancel()
					_ = notify(ctx, title)
				}()
			}
		case state.ApplyLanguage:
			if s.SetLanguage != nil {
				s.SetLanguage(s.Model.Station.Language)
			}
		case state.PersistStation:
			s.persistStation()
		case state.SubmitReport:
			s.sendReport()
		case state.FocusMediaConsole:
			if s.mediaFocus.Valid() {
				s.mediaFocus.Focus()
			} else if s.rx.sig != nil {
				s.rx.sig.pendingMediaFocus = true
			}
		case state.CancelOperation:
			s.pending = nil
		case state.Simulate:
			d := time.Second
			switch f.Flow {
			case state.Downloading:
				d = 10 * time.Second
			case state.Verifying:
				d = 2400 * time.Millisecond
			case state.Launching:
				d = 1400 * time.Millisecond
			}
			s.pending = &demoOperation{effect: f, start: s.now, base: s.Model.Progress, duration: d}
		case state.CloseWindow:
			s.closeAfterDownloads()
		case state.FetchNews:
			s.beginNews(f.Token)
		case state.FetchDetail:
			s.beginDetail(f.Token)
		case state.PersistUIPreferences:
			if s.SaveUIChoices != nil {
				go s.SaveUIChoices(f.CloseToTray, f.AccentFollow, f.CheckUpdates)
			}
		case state.LoadHomeAccounts:
			s.beginHomeAccounts(f)
		case state.RememberHomeAccount:
			s.rememberHomeAccount(f)
		}
	}
}

// cancelAccountDetect stops any in-flight account backend probe. Saving a new
// backend or disposing the shell calls it.
func (s *Shell) cancelAccountDetect() {
	s.accountDetectMu.Lock()
	cancel := s.accountDetectCancel
	s.accountDetectCancel = nil
	s.accountDetectMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *Shell) setAccountDetectCancel(cancel context.CancelFunc) {
	s.accountDetectMu.Lock()
	previous := s.accountDetectCancel
	s.accountDetectCancel = cancel
	s.accountDetectMu.Unlock()
	if previous != nil {
		previous()
	}
}

func (s *Shell) Dispose() {
	s.stopAllTimers()
	s.cancelAccountDetect()
	s.cancel()
	s.resetBackgroundLoad()
	s.library.work.Wait()
	s.station.writes.Wait()
	if s.CloseTajiduo != nil {
		s.CloseTajiduo()
	}
	s.disposeGallery()
	s.cancelVoicePackWorker()
	s.updateNotesMedia.dispose()
	s.cancelManagedWork()
	s.pending = nil
	s.newsPending, s.detailPending, s.brandingPending = false, false, false
	s.closeBackgroundPlayers()
}

// beginNews reads the official feed off the UI thread. The result is handed
// back through a channel that only the UI thread drains, so a slow or dead
// network can never stall a frame.
func (s *Shell) beginNews(token uint64) {
	if s.Source == nil {
		return
	}
	src, ctx, wake := s.Source, s.ctx, s.wake
	s.newsPending = true
	go func() {
		publish := func(feed news.Feed, err error, cached bool) {
			result := newsResult{token: token, err: err, cached: cached}
			if err == nil {
				result.rows, result.banners = state.ProjectNews(feed), state.ProjectBanners(feed)
			}
			select {
			case s.newsOut <- result:
				if wake != nil && ctx.Err() == nil {
					wake()
				}
			case <-ctx.Done():
			}
		}
		if local, ok := src.(cachedNewsSource); ok {
			if feed, err := local.CachedFeed(ctx); err == nil {
				publish(feed, nil, true)
			}
		}
		if ctx.Err() == nil {
			feed, err := src.Feed(ctx)
			publish(feed, err, false)
		}
	}()
}

// beginDetail reads one official announcement page off the UI thread. The URL
// comes from the rows the feed returned: nothing else is ever fetched.
func (s *Shell) beginDetail(token uint64) {
	if s.Source == nil {
		return
	}
	url := s.Model.DetailURL
	if url == "" {
		s.Dispatch(state.Event{Kind: state.DetailFailed, Token: token, Message: Localize("公告地址缺失，无法读取正文")})
		return
	}
	src, ctx, wake := s.Source, s.ctx, s.wake
	s.detailPending = true
	go func() {
		detail, err := src.Detail(ctx, url)
		result := detailResult{token: token}
		if err != nil {
			result.err = err
		} else {
			result.body = strings.Join(detail.Paragraphs, "\n\n")
		}
		select {
		case s.detailOut <- result:
			if wake != nil && ctx.Err() == nil {
				wake()
			}
		case <-ctx.Done():
		}
	}()
}

func (s *Shell) beginBranding() {
	src, ok := s.Source.(BrandingSource)
	if !ok || s.brandingPending || s.brandingStarted {
		return
	}
	if !s.brandingRetryAt.IsZero() && s.now.Before(s.brandingRetryAt) {
		return
	}
	s.brandingStarted, s.brandingPending = true, true
	ctx, wake, prior, priorVersion, cache := s.ctx, s.wake, s.BrandingSlogan, s.BrandingVersion, s.BrandingCache
	needLogo := !s.LogoLocal && s.Logo == nil
	haveCachedLogo := !s.LogoLocal && s.Logo != nil
	haveSloganBitmap := s.Slogan != nil
	go func() {
		result := brandingResult{slogan: prior, versionName: priorVersion}
		var cachedRec BrandingRecord
		var cachedLoaded bool
		loadCacheOnce := func() (BrandingRecord, bool) {
			if cachedLoaded || cache == nil {
				return cachedRec, cachedLoaded && (len(cachedRec.Logo) > 0 || len(cachedRec.Image) > 0)
			}
			if rec, loadErr := cache.Load(ctx); loadErr == nil {
				cachedRec = rec
				cachedLoaded = true
				return cachedRec, true
			}
			cachedLoaded = true
			return BrandingRecord{}, false
		}
		if needLogo && cache != nil {
			if cached, ok := loadCacheOnce(); ok && len(cached.Logo) > 0 {
				result.logo = cached.Logo
				logoImg := decodeImageRGBA(result.logo)
				select {
				case s.brandingOut <- brandingResult{logo: result.logo, logoImg: logoImg, logoOnly: true}:
					if wake != nil {
						wake()
					}
				case <-ctx.Done():
					return
				}
			}
		}
		if needLogo || haveCachedLogo {
			fetchedLogo, _ := src.LogoAsset(ctx)
			if len(fetchedLogo) > 0 && ctx.Err() == nil {
				unchanged := bytes.Equal(fetchedLogo, result.logo)
				if !unchanged && haveCachedLogo {
					if cached, ok := loadCacheOnce(); ok && bytes.Equal(fetchedLogo, cached.Logo) {
						unchanged = true
					}
				}
				result.logo = fetchedLogo
				if !unchanged {
					logoImg := decodeImageRGBA(result.logo)
					select {
					case s.brandingOut <- brandingResult{logo: result.logo, logoImg: logoImg, logoOnly: true}:
						if wake != nil {
							wake()
						}
					case <-ctx.Done():
						return
					}
					if cache != nil {
						_ = cache.Save(ctx, BrandingRecord{Logo: result.logo})
					}
				}
			}
		}
		imgBytes, slogan, sloganErr := src.SloganAsset(ctx, prior)
		result.image = imgBytes
		if sloganErr == nil {
			result.slogan = slogan
		}
		number, name, articleURL, versionErr := src.VersionName(ctx)
		if versionErr == nil {
			result.versionName = news.VersionName{Number: number, Name: name, ArticleURL: articleURL}
		}
		if sloganErr != nil || versionErr != nil {
			result.retry = true
			result.image = nil
			result.slogan = prior
			result.versionName = priorVersion
			result.err = sloganErr
			if cache != nil {
				if cached, ok := loadCacheOnce(); ok {
					result.image = cached.Image
					result.slogan = cached.Slogan
					result.versionName = cached.VersionName
					result.err = nil
				}
			}
			if result.err == nil && result.image == nil && versionErr != nil {
				result.err = versionErr
			}
		}
		if result.err == nil && cache != nil && sloganErr == nil && versionErr == nil {
			notModified := len(result.image) == 0 && result.slogan == prior && result.versionName == priorVersion
			if notModified && haveSloganBitmap {
				// HTTP 304 and metadata unchanged: keep existing bitmap and skip
				// redundant cache read/write/decode.
				result.logo = nil
			} else {
				if len(result.image) == 0 {
					if cached, ok := loadCacheOnce(); ok {
						result.image = cached.Image
						if result.slogan == (news.Slogan{}) {
							result.slogan = cached.Slogan
						}
						if result.versionName == (news.VersionName{}) {
							result.versionName = cached.VersionName
						}
					}
				}
				if len(result.image) > 0 {
					_ = cache.Save(ctx, BrandingRecord{Logo: result.logo, Image: result.image, Slogan: result.slogan, VersionName: result.versionName})
				}
			}
		}
		// Pre-decode images off the UI thread so syncBranding avoids PNG decode hitches.
		if result.err == nil {
			if len(result.logo) > 0 && !haveCachedLogo {
				// Already delivered via logoOnly message above; avoid re-decoding on final message.
				result.logo = nil
			} else if len(result.logo) > 0 {
				result.logo = nil
			}
			if len(result.image) > 0 && (!haveSloganBitmap || len(imgBytes) > 0) {
				result.sloganImg = decodeImageRGBA(result.image)
			} else if haveSloganBitmap && len(imgBytes) == 0 {
				result.image = nil
			}
		}
		select {
		case s.brandingOut <- result:
			if wake != nil && ctx.Err() == nil {
				wake()
			}
		case <-ctx.Done():
		}
	}()
}

func (s *Shell) syncBranding() {
	select {
	case result := <-s.brandingOut:
		if result.logoImg != nil {
			s.Logo = ui.NewBitmap(result.logoImg)
			s.markDirty(dirtyHomeHero)
		} else if len(result.logo) > 0 {
			if bitmap, err := ui.DecodeBitmap(result.logo); err == nil {
				s.Logo = bitmap
				s.markDirty(dirtyHomeHero)
			}
		}
		if result.logoOnly {
			return
		}
		s.brandingPending = false
		if result.retry {
			s.brandingStarted = false
			s.brandingRetryAt = s.now.Add(brandingRetryDelay)
			s.rescheduleTimers()
		} else {
			s.brandingRetryAt = time.Time{}
		}
		if result.err != nil {
			return
		}
		s.BrandingSlogan = result.slogan
		s.BrandingVersion = result.versionName
		if !s.SloganLocal {
			if result.sloganImg != nil {
				s.Slogan = ui.NewBitmap(result.sloganImg)
			} else if len(result.image) > 0 {
				if bitmap, err := ui.DecodeBitmap(result.image); err == nil {
					s.Slogan = bitmap
				}
			}
		}
		s.markDirty(dirtyHomeHero)
	default:
	}
}

// syncHomeAccounts delivers a finished account read on the UI thread.
func (s *Shell) syncHomeAccounts() {
	for {
		select {
		case e := <-s.accountOut:
			if e.Kind == state.HomeAccountRemembered {
				s.Dispatch(e)
				s.beginWishLinkStatus()
				continue
			}
			if e.Kind == state.HomeAccountsLoaded && e.Token != s.homeAccountsRead {
				continue
			}
			s.accountsPending = false
			s.Dispatch(e)
		default:
			return
		}
	}
}

// syncNews runs on the UI thread, from tick: it delivers whatever came back,
// then starts the first read of the board if nobody has started one yet.
func (s *Shell) syncNews() {
	for {
		select {
		case result := <-s.newsOut:
			if result.cached {
				s.Dispatch(state.Event{Kind: state.NewsCacheLoaded, Token: result.token, Rows: result.rows, Banners: result.banners})
				continue
			}
			s.newsPending = false
			if result.err != nil {
				s.Dispatch(state.Event{Kind: state.NewsFailed, Token: result.token, Message: state.BriefError(result.err)})
			} else {
				s.Dispatch(state.Event{Kind: state.NewsLoaded, Token: result.token, Rows: result.rows, Banners: result.banners})
			}
			continue
		case result := <-s.detailOut:
			s.detailPending = false
			if result.err != nil {
				s.Dispatch(state.Event{Kind: state.DetailFailed, Token: result.token, Message: state.BriefError(result.err)})
			} else {
				s.Dispatch(state.Event{Kind: state.DetailLoaded, Token: result.token, Body: result.body})
			}
			continue
		default:
		}
		break
	}
	if s.Source != nil && s.Model.News == state.NewsPending && !s.newsPending {
		s.Dispatch(state.Event{Kind: state.NewsRequested})
	}
}

func (s *Shell) stepDemo(now time.Time) bool {
	op := s.pending
	if op == nil || s.Model.DemoPaused {
		return false
	}
	if op.start.IsZero() {
		op.start = now
	}
	p := op.base + float64(now.Sub(op.start))/float64(op.duration)
	if p >= 1 {
		s.Dispatch(state.Event{Kind: state.Completed, Token: op.effect.Token})
	} else {
		s.Dispatch(state.Event{Kind: state.Progressed, Token: op.effect.Token, Progress: p})
	}
	return s.pending != nil && !s.Model.DemoPaused
}

func (s *Shell) tick(c *ui.Context) {
	s.now = c.Now()
	if s.ctx.Err() != nil {
		return
	}
	s.syncLibrary()
	s.syncStation()
	s.syncHomeAccounts()
	if !s.accountsStarted && s.HomeAccounts != nil {
		s.accountsStarted = true
		s.Dispatch(state.Event{Kind: state.HomeAccountsLoad})
	}
	if reduced := c.Preferences().ReduceMotion; reduced != s.Model.SystemReducedMotion {
		s.Dispatch(state.Event{Kind: state.SystemMotionChanged, Enabled: reduced})
	}
	s.clockPaused = s.Model.DemoPaused
	if !s.Model.MediaPreview {
		if s.Player == nil && s.backgroundOut == nil && s.deferredVideo == noVideo && s.Model.Media == state.MediaLoading {
			s.Dispatch(state.Event{Kind: state.MediaFailed})
		} else if s.Player != nil {
			if s.Player.Err() != nil && s.Model.Media != state.MediaUnavailable {
				s.Dispatch(state.Event{Kind: state.MediaFailed})
			}
			if s.Player.Ready() && s.Model.Media == state.MediaLoading {
				s.Dispatch(state.Event{Kind: state.MediaReady})
			}
		}
	}
	if s.nextPlayer != nil {
		if err := s.nextPlayer.Err(); err != nil {
			log.Printf("official background video replacement: %v", err)
			s.nextPlayer.Close()
			s.nextPlayer = nil
			s.markDirty(dirtyStage)
		} else if s.nextPlayer.Ready() {
			old := s.Player
			s.Player = s.nextPlayer
			s.nextPlayer = nil
			if old != nil {
				old.Close()
			}
			s.markDirty(dirtyStage)
			if !s.Model.MediaPreview && s.Model.Media == state.MediaUnavailable {
				s.Dispatch(state.Event{Kind: state.MediaRetry})
			}
		}
	}
	s.syncMediaPlayState()
	s.syncBranding()
	if s.Source != nil {
		s.beginBranding()
	}
	s.syncNews()
	s.syncWish()
	s.syncWishImages()
	s.syncBannerMedia()
	s.syncManaged()
	s.syncDownloads()
	s.syncVoicePack()
	s.syncDownloadProcesses(c)
	s.syncDownloadOffers(c)
	s.syncUpdate()
	s.syncCheckIn()
	s.syncGallery()
	s.syncStorage()
	s.syncPlayTime()
	s.rescheduleTimers()
}

func (s *Shell) View() {
	c := ui.Current()
	sig := s.ensureSignals()
	s.rx.uiCtx.Store(c)
	ui.OnCleanup(func() {
		s.stopAllTimers()
		s.rx.uiCtx.CompareAndSwap(c, nil)
	})

	hidden, active := c.WindowHidden(), c.WindowActive()
	s.checkVisibility(c)
	ui.Watch(hidden.Get, func(bool, bool) { s.checkVisibility(c) })
	ui.Watch(active.Get, func(bool, bool) { s.checkVisibility(c) })

	winSize := c.Size()
	if sz := ui.Untrack(winSize.Get); sz.Width > 0 && sz.Height > 0 {
		s.viewportW, s.viewportH = sz.Width, sz.Height
	}
	ui.Watch(winSize.Get, func(sz, _ ui.Size) {
		s.viewportW, s.viewportH = sz.Width, sz.Height
	})

	ui.Watch(sig.tone.Get, func(tone, _ style.Color) {
		s.theme.Accent, s.theme.Focus, s.theme.InactiveAccent = tone, tone, tone
		c.SetTheme(s.theme)
	})

	ui.Watch(func() ui.Preferences {
		return c.Preferences()
	}, func(prefs, _ ui.Preferences) {
		if prefs.ReduceMotion != s.Model.SystemReducedMotion {
			s.Dispatch(state.Event{Kind: state.SystemMotionChanged, Enabled: prefs.ReduceMotion})
		}
		s.markDirty(dirtyAll)
	})

	sig.demoLoop = ui.OnFrame(func(f ui.Frame) bool {
		s.now = f.Now
		return s.stepDemo(f.Now)
	})
	if s.pending == nil || s.Model.DemoPaused {
		sig.demoLoop.Stop()
	}

	ui.Shortcut(0, ui.KeyF8, func() {
		if c.ShortcutRepeated() {
			return
		}
		if s.Model.Overlay == state.Scenarios {
			s.Dispatch(state.Event{Kind: state.Dismiss})
		} else if s.Model.Overlay == state.NoOverlay {
			s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.Scenarios})
		}
	})
	ui.Shortcut(0, ui.KeyF6, func() {
		if s.Model.Page != state.LauncherSettings && s.Model.Page != state.Gallery && s.Model.Overlay == state.NoOverlay {
			s.Dispatch(state.Event{Kind: state.RevealMediaBar})
			if s.mediaFocus.Valid() {
				s.mediaFocus.Focus()
			} else {
				sig.pendingMediaFocus = true
			}
		}
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		if s.Model.Page == state.GameData && s.Model.Station.Record.Open && s.Model.Overlay == state.NoOverlay {
			s.Dispatch(state.Event{Kind: state.Dismiss})
			return
		}
		if s.Model.Overlay != state.NoOverlay {
			return
		}
		if s.Model.Page == state.Gallery && !s.Model.Gallery.ModalOpen() && !s.gallery.searchFocused && s.Model.Gallery.SelectMode {
			if !c.ShortcutRepeated() {
				s.Dispatch(state.Event{Kind: state.Dismiss})
			}
			return
		}
		if s.Model.Page == state.LauncherSettings {
			s.Dispatch(state.Event{Kind: state.Dismiss})
			if s.Model.Bar != state.MediaBarVisible {
				sig.pendingNavFocus = true
				if s.navigationFocus.Valid() {
					s.navigationFocus.Focus()
				}
			}
			return
		}
		if s.Model.HomeAccounts.Open {
			s.Dispatch(state.Event{Kind: state.HomeAccountsClose})
			return
		}
		if s.mediaBarShown() {
			s.dismissMediaBar()
		}
	})

	s.now = c.Now()
	s.syncBackground()
	s.locateShown = s.Model.Page == state.Home && state.Present(s.Model).LocateExisting
	root := ui.Box().Key("launcher").Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Overflow(style.Clip),
		style.Background(bezel),
		style.Font(uitext.Font()),
		style.TextColor(paper),
	)
	root.OnPointerMove(func(x, y float32) {
		sig.rootPtrInside = true
		sig.rootPtrX, sig.rootPtrY = x, y
		sig.rootBounds = root.Bounds()
		s.evaluateMediaBar(c)
	}).OnHover(func(in bool) {
		sig.rootPtrInside = in
		if !in {
			sig.rootBounds = root.Bounds()
			s.evaluateMediaBar(c)
		}
	})
	root.Children(func() {
		s.stageMount()
		s.subpageBackdropMount()
		pageStage := canvas("page-stage")
		pageStage.ChildExit(style.Dynamic(func() style.Attr {
			if !s.motion() {
				return style.Attr{}
			}
			return s.pageExitAttr(sig.pageDir.Get())
		}))
		pageStage.Children(func() {
			ui.DynamicOn(sig.page.Get, func(page state.Page) {
				dir := ui.Untrack(sig.pageDir.Get)
				pageWrap := canvas(pageKey(page))
				if attrs := s.pageTransitionAttrs(dir); len(attrs) > 0 {
					pageWrap.Style(attrs...)
				}
				pageWrap.Children(func() {
					switch page {
					case state.Home:
						s.homePageMount()
					case state.WishAnalysis:
						s.wishPageMount()
					case state.CheckIn:
						ui.Dynamic(func() {
							_ = sig.checkin.Get()
							_ = sig.tone.Get()
							s.checkInPage(s.checkInProjection())
							s.footer()
						})
					case state.GameData:
						s.gameDataPageMount()
					case state.Gallery:
						s.galleryPageMount()
					case state.LauncherSettings:
						s.launcherSettingsPageMount()
					}
				})
			})
		})
		s.topbarMount()
		s.mediaBarMount()
		ui.Show(sig.locateShown, func() {
			locateWrap := ui.Box().Key("locate-existing-wrap").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0)).PassThrough(true)
			if attrs := s.fadeTransitionAttrs(locateFade); len(attrs) > 0 {
				locateWrap.Style(attrs...)
			}
			locateWrap.Children(func() {
				ui.Dynamic(func() {
					_ = sig.chrome.Get()
					_ = sig.tone.Get()
					s.locateExistingAction()
				})
			})
		})
		ui.Dynamic(func() {
			_ = sig.chrome.Get()
			_ = sig.page.Get()
			_ = sig.tone.Get()
			s.navigation()
		})
	})
	s.overlayMount()
	s.openingMount()
	c.Post(func() {
		s.pump()
		if !s.shownDone {
			s.shownDone = true
			if s.Shown != nil {
				go s.Shown()
			}
		}
	})
}
