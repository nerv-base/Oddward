// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"strconv"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

type dirtyMask uint32

const (
	dirtyStage dirtyMask = 1 << iota
	dirtyChrome
	dirtyHomeHero
	dirtyNews
	dirtyHomeDock
	dirtyWish
	dirtyCheckIn
	dirtyGameData
	dirtyGallery
	dirtyGalleryCanvas
	dirtyGalleryViewer
	dirtySettings
	dirtyOverlay
	dirtyMediaBar
	dirtyAll dirtyMask = (dirtyMediaBar << 1) - 1
)

// shellSignals holds all MyGo 1.0 reactive signals and active timer handles for
// a mounted Shell view. All signals are touched strictly on the UI thread;
// cross-thread wakes pass through Shell.wake() -> Context.Post.
type shellSignals struct {
	coverTurn      coverTurn
	gearSelectedAt time.Time
	page           *ui.Signal[state.Page]
	pageDir        *ui.Signal[int8]
	settingsSecDir *ui.Signal[int8]
	overlay        *ui.Signal[state.Overlay]
	wishLinking    *ui.Signal[bool]
	tone           *ui.Signal[style.Color]
	stage          *ui.Signal[uint64]
	chrome         *ui.Signal[uint64]
	homeHero       *ui.Signal[uint64]
	news           *ui.Signal[uint64]
	homeDock       *ui.Signal[uint64]
	wish           *ui.Signal[uint64]
	checkin        *ui.Signal[uint64]
	gameData       *ui.Signal[uint64]
	gallery        *ui.Signal[uint64]
	galleryCanvas  *ui.Signal[uint64]
	galleryViewer  *ui.Signal[uint64]
	settings       *ui.Signal[uint64]
	overlayContent *ui.Signal[uint64]
	mediaBar       *ui.Signal[uint64]

	staminaOpen         *ui.Signal[bool]
	playtimeOpen        *ui.Signal[bool]
	playtimeHoverBar    *ui.Signal[int]
	playtimeHoverCal    *ui.Signal[string]
	playtimeTab         *ui.Signal[state.PlayTimeTab]
	playtimeTabDir      *ui.Signal[int8]
	playtimeChartRange  *ui.Signal[state.PlayTimeChartRange]
	playtimeCalKey      *ui.Signal[string]
	playtimeCalDir      *ui.Signal[int8]
	playtimeConfirmDel  *ui.Signal[bool]
	playtimeNoticeShown *ui.Signal[bool]
	newsCollapsed       *ui.Signal[bool]
	transferPeek        *ui.Signal[bool]
	locateShown         *ui.Signal[bool]
	mediaBarShown       *ui.Signal[bool]
	updateDialogMode    *ui.Signal[state.UpdateDialogMode]
	updateNotesMD       *ui.Signal[string]

	// Input form signals synchronized with Shell's plain form fields.
	managedPath  *ui.Signal[string]
	downloadRate *ui.Signal[string]
	netProxy     *ui.Signal[uint8]
	netProxyURL  *ui.Signal[string]
	netMirror    *ui.Signal[bool]
	netMirrorURL *ui.Signal[string]

	protonPath, protonPrefix, protonWindowsRoot, protonHelper *ui.Signal[string]
	protonGamescopeMode, protonGamescopeUpscaler              *ui.Signal[string]
	protonRenderRes, protonOutputRes, protonFPSLimit          *ui.Signal[string]
	protonExtraArgs, protonGameModeCommand, protonEnvVars     *ui.Signal[string]
	protonGamescope, protonHDR, protonGameMode, protonMango   *ui.Signal[bool]
	protonWayland, protonSDL, protonDXVKAsync, protonFSync    *ui.Signal[bool]
	protonESync, protonPrime, protonDLSSUpgrade, protonDLSS   *ui.Signal[bool]
	protonReflex, protonCanonical                             *ui.Signal[bool]

	wishLinkPhone *ui.Signal[string]
	wishLinkCode  *ui.Signal[string]
	gallerySearch *ui.Signal[string]
	galleryAlbum  *ui.Signal[string]
	galleryRename *ui.Signal[string]
	galleryTag    *ui.Signal[string]

	// Cancellable window timers & frame loops.
	demoLoop            *ui.FrameLoop
	canvasLoop          *ui.FrameLoop
	visibilityCancel    func()
	videoReleaseCancel  func()
	videoReplayCancel   func()
	secondCancel        func()
	mediaReadyCancel    func()
	brandingRetryCancel func()
	mediaBarCancel      func()
	bannerRotateCancel  func()
	bannerWheelCancel   func()
	transferCancel      func()
	downloadProcCancel  func()
	downloadOfferCancel func()
	galleryVideoCancel  func()

	// Root pointer tracking for bottom media-bar reveal.
	rootPtrInside bool
	rootPtrX      float32
	rootPtrY      float32
	rootBounds    ui.Rect

	// Home dock pointer tracking for hover transfer summary card.
	dockPtrInside bool
	dockPtrY      float32
	dockEl        ui.Element

	// Banner module hover tracking for rotation pause.
	bannerHovered bool

	// Demo pause clock tracking.
	demoPauseAt time.Time

	// Deferred focus requests when media bar or nav tab mounts after state change.
	pendingMediaFocus bool
	pendingNavFocus   bool
}

type shellReactive struct {
	uiCtx        atomic.Pointer[ui.Context]
	pumpQueued   atomic.Bool
	pumping      bool
	suspended    bool
	pendingDirty dirtyMask
	sig          *shellSignals
}

func (s *Shell) ensureSignals() *shellSignals {
	if s.rx.sig != nil {
		return s.rx.sig
	}
	if s.DownloadForm.Rate == "" {
		s.DownloadForm.Rate = strconv.Itoa(s.Model.Download.Settings.RateLimitKiB)
	}
	sig := &shellSignals{
		page:           ui.NewSignal(s.Model.Page),
		pageDir:        ui.NewSignal[int8](0),
		settingsSecDir: ui.NewSignal[int8](0),
		overlay:        ui.NewSignal(s.Model.Overlay),
		wishLinking:    ui.NewSignal(s.Model.Wish.Link.Phase == state.WishLinking),
		tone:           ui.NewSignal(s.tone()),
		stage:          ui.NewSignal[uint64](0),
		chrome:         ui.NewSignal[uint64](0),
		homeHero:       ui.NewSignal[uint64](0),
		news:           ui.NewSignal[uint64](0),
		homeDock:       ui.NewSignal[uint64](0),
		wish:           ui.NewSignal[uint64](0),
		checkin:        ui.NewSignal[uint64](0),
		gameData:       ui.NewSignal[uint64](0),
		gallery:        ui.NewSignal[uint64](0),
		galleryCanvas:  ui.NewSignal[uint64](0),
		galleryViewer:  ui.NewSignal[uint64](0),
		settings:       ui.NewSignal[uint64](0),
		overlayContent: ui.NewSignal[uint64](0),
		mediaBar:       ui.NewSignal[uint64](0),

		staminaOpen:         ui.NewSignal(s.staminaOpen),
		playtimeOpen:        ui.NewSignal(s.playtimeOpen),
		playtimeHoverBar:    ui.NewSignal(-1),
		playtimeHoverCal:    ui.NewSignal(""),
		playtimeTab:         ui.NewSignal(s.Model.PlayTime.Tab),
		playtimeTabDir:      ui.NewSignal[int8](0),
		playtimeChartRange:  ui.NewSignal(s.Model.PlayTime.ChartRange),
		playtimeCalKey:      ui.NewSignal(playTimeCalendarKey(s.Model.PlayTime)),
		playtimeCalDir:      ui.NewSignal[int8](0),
		playtimeConfirmDel:  ui.NewSignal(s.Model.PlayTime.ConfirmDeleteID != 0),
		playtimeNoticeShown: ui.NewSignal(s.Model.PlayTime.Notice != "" || s.Model.PlayTime.Error != ""),
		newsCollapsed:       ui.NewSignal(s.newsCollapsed),
		transferPeek:        ui.NewSignal(s.transferPeek),
		locateShown:         ui.NewSignal(s.locateShown),
		mediaBarShown:       ui.NewSignal(s.mediaBarShown()),
		updateDialogMode:    ui.NewSignal(s.Model.Update.DialogMode),
		updateNotesMD:       ui.NewSignal(s.updateNotesDisplayMarkdown()),

		managedPath:  ui.NewSignal(s.ManagedPathInput),
		downloadRate: ui.NewSignal(s.DownloadForm.Rate),
		netProxy:     ui.NewSignal(s.NetworkForm.Proxy),
		netProxyURL:  ui.NewSignal(s.NetworkForm.ProxyURL),
		netMirror:    ui.NewSignal(s.NetworkForm.Mirror),
		netMirrorURL: ui.NewSignal(s.NetworkForm.MirrorPrefix),

		protonPath:              ui.NewSignal(s.ProtonForm.ProtonPath),
		protonPrefix:            ui.NewSignal(s.ProtonForm.PrefixPath),
		protonWindowsRoot:       ui.NewSignal(s.ProtonForm.WindowsRoot),
		protonHelper:            ui.NewSignal(s.ProtonForm.HelperPath),
		protonGamescopeMode:     ui.NewSignal(s.ProtonForm.GamescopeMode),
		protonGamescopeUpscaler: ui.NewSignal(s.ProtonForm.GamescopeUpscaler),
		protonRenderRes:         ui.NewSignal(s.ProtonForm.GamescopeRenderRes),
		protonOutputRes:         ui.NewSignal(s.ProtonForm.GamescopeOutputRes),
		protonFPSLimit:          ui.NewSignal(s.ProtonForm.GamescopeFPSLimit),
		protonExtraArgs:         ui.NewSignal(s.ProtonForm.GamescopeExtraArgs),
		protonGameModeCommand:   ui.NewSignal(s.ProtonForm.GameModeCommand),
		protonEnvVars:           ui.NewSignal(s.ProtonForm.CustomEnvVars),
		protonGamescope:         ui.NewSignal(s.ProtonForm.UseGamescope),
		protonHDR:               ui.NewSignal(s.ProtonForm.GamescopeHDR),
		protonGameMode:          ui.NewSignal(s.ProtonForm.UseGameMode),
		protonMango:             ui.NewSignal(s.ProtonForm.UseMangoHud),
		protonWayland:           ui.NewSignal(s.ProtonForm.UseWayland),
		protonSDL:               ui.NewSignal(s.ProtonForm.UseSDLInput),
		protonDXVKAsync:         ui.NewSignal(s.ProtonForm.UseDXVKAsync),
		protonFSync:             ui.NewSignal(s.ProtonForm.UseFSync),
		protonESync:             ui.NewSignal(s.ProtonForm.UseESync),
		protonPrime:             ui.NewSignal(s.ProtonForm.UsePrimeOffload),
		protonDLSSUpgrade:       ui.NewSignal(s.ProtonForm.DLSSUpgrade),
		protonDLSS:              ui.NewSignal(s.ProtonForm.DLSSIndicator),
		protonReflex:            ui.NewSignal(s.ProtonForm.UseVKReflex),
		protonCanonical:         ui.NewSignal(s.ProtonForm.UseCanonicalHole),

		wishLinkPhone: ui.NewSignal(s.wishLink.phone),
		wishLinkCode:  ui.NewSignal(s.wishLink.code),
		gallerySearch: ui.NewSignal(s.gallery.searchInput),
		galleryAlbum:  ui.NewSignal(s.gallery.albumNameInput),
		galleryRename: ui.NewSignal(s.gallery.renameAlbumInput),
		galleryTag:    ui.NewSignal(s.gallery.tagNameInput),
	}
	s.rx.sig = sig
	return sig
}

func bumpCounter(sig *ui.Signal[uint64]) {
	sig.Set(sig.Peek() + 1)
}

func syncStringSignal(sig *ui.Signal[string], val string) {
	if sig != nil && sig.Peek() != val {
		sig.Set(val)
	}
}

func syncBoolSignal(sig *ui.Signal[bool], val bool) {
	if sig != nil && sig.Peek() != val {
		sig.Set(val)
	}
}

func syncUint8Signal(sig *ui.Signal[uint8], val uint8) {
	if sig != nil && sig.Peek() != val {
		sig.Set(val)
	}
}

// schedulePump coalesces a UI-thread pump via Context.Post without invoking
// RequestFrame. Use it when UI rendering queues follow-up work (such as icon or
// thumbnail decode batches).
func (s *Shell) schedulePump() {
	if c := s.rx.uiCtx.Load(); c != nil {
		if s.rx.pumpQueued.CompareAndSwap(false, true) {
			c.Post(func() {
				s.rx.pumpQueued.Store(false)
				s.pump()
			})
		}
	}
}

// wake is safe to call from any worker goroutine. It posts one coalesced pump
// onto the UI thread and also invokes RequestFrame if the host installed one.
func (s *Shell) wake() {
	s.schedulePump()
	if s.RequestFrame != nil {
		s.RequestFrame()
	}
}

// pump drains background channels and advances reactive timers on the UI thread.
func (s *Shell) pump() {
	c := s.rx.uiCtx.Load()
	if c == nil || s.ctx.Err() != nil {
		return
	}
	s.rx.pumping = true
	defer func() { s.rx.pumping = false }()
	s.syncBackground()
	s.tick(c)
}

func (s *Shell) markDirty(mask dirtyMask) {
	sig := s.rx.sig
	if sig == nil {
		return
	}
	// 隐藏窗口没有渲染帧回收旧节点。只合并脏域，后台状态和副作用照常推进。
	if s.rx.suspended {
		s.rx.pendingDirty |= mask
		return
	}
	sig.page.Set(s.Model.Page)
	sig.overlay.Set(s.Model.Overlay)
	sig.wishLinking.Set(s.Model.Wish.Link.Phase == state.WishLinking)
	sig.tone.Set(s.tone())
	syncBoolSignal(sig.staminaOpen, s.staminaOpen)
	syncBoolSignal(sig.playtimeOpen, s.playtimeOpen)
	if sig.playtimeTab.Peek() != s.Model.PlayTime.Tab {
		sig.playtimeTab.Set(s.Model.PlayTime.Tab)
	}
	if sig.playtimeChartRange.Peek() != s.Model.PlayTime.ChartRange {
		sig.playtimeChartRange.Set(s.Model.PlayTime.ChartRange)
	}
	syncStringSignal(sig.playtimeCalKey, playTimeCalendarKey(s.Model.PlayTime))
	syncBoolSignal(sig.playtimeConfirmDel, s.Model.PlayTime.ConfirmDeleteID != 0)
	syncBoolSignal(sig.playtimeNoticeShown, s.Model.PlayTime.Notice != "" || s.Model.PlayTime.Error != "")
	syncBoolSignal(sig.newsCollapsed, s.newsCollapsed)
	syncBoolSignal(sig.transferPeek, s.transferPeek)
	syncBoolSignal(sig.mediaBarShown, s.mediaBarShown())
	if sig.updateDialogMode.Peek() != s.Model.Update.DialogMode {
		sig.updateDialogMode.Set(s.Model.Update.DialogMode)
	}
	syncStringSignal(sig.updateNotesMD, s.updateNotesDisplayMarkdown())

	if mask&dirtyStage != 0 {
		bumpCounter(sig.stage)
	}
	if mask&dirtyChrome != 0 {
		bumpCounter(sig.chrome)
	}
	if mask&dirtyHomeHero != 0 {
		bumpCounter(sig.homeHero)
	}
	if mask&dirtyNews != 0 {
		bumpCounter(sig.news)
	}
	if mask&dirtyHomeDock != 0 {
		p := state.Present(s.Model)
		s.locateShown = s.Model.Page == state.Home && p.LocateExisting
		syncBoolSignal(sig.locateShown, s.locateShown)
		bumpCounter(sig.homeDock)
	}
	if mask&dirtyWish != 0 {
		bumpCounter(sig.wish)
	}
	if mask&dirtyCheckIn != 0 {
		bumpCounter(sig.checkin)
	}
	if mask&dirtyGameData != 0 {
		bumpCounter(sig.gameData)
	}
	if mask&dirtyGallery != 0 {
		bumpCounter(sig.gallery)
	}
	if mask&dirtyGalleryCanvas != 0 {
		bumpCounter(sig.galleryCanvas)
	}
	if mask&dirtyGalleryViewer != 0 {
		bumpCounter(sig.galleryViewer)
	}
	if mask&dirtySettings != 0 {
		bumpCounter(sig.settings)
	}
	if mask&dirtyOverlay != 0 {
		bumpCounter(sig.overlayContent)
	}
	if mask&dirtyMediaBar != 0 {
		bumpCounter(sig.mediaBar)
	}
}

func (s *Shell) syncFormSignals() {
	sig := s.rx.sig
	if sig == nil {
		return
	}
	syncStringSignal(sig.managedPath, s.ManagedPathInput)
	syncStringSignal(sig.downloadRate, s.DownloadForm.Rate)
	syncUint8Signal(sig.netProxy, s.NetworkForm.Proxy)
	syncStringSignal(sig.netProxyURL, s.NetworkForm.ProxyURL)
	syncBoolSignal(sig.netMirror, s.NetworkForm.Mirror)
	syncStringSignal(sig.netMirrorURL, s.NetworkForm.MirrorPrefix)
	syncStringSignal(sig.protonPath, s.ProtonForm.ProtonPath)
	syncStringSignal(sig.protonPrefix, s.ProtonForm.PrefixPath)
	syncStringSignal(sig.protonWindowsRoot, s.ProtonForm.WindowsRoot)
	syncStringSignal(sig.protonHelper, s.ProtonForm.HelperPath)
	syncStringSignal(sig.protonGamescopeMode, s.ProtonForm.GamescopeMode)
	syncStringSignal(sig.protonGamescopeUpscaler, s.ProtonForm.GamescopeUpscaler)
	syncStringSignal(sig.protonRenderRes, s.ProtonForm.GamescopeRenderRes)
	syncStringSignal(sig.protonOutputRes, s.ProtonForm.GamescopeOutputRes)
	syncStringSignal(sig.protonFPSLimit, s.ProtonForm.GamescopeFPSLimit)
	syncStringSignal(sig.protonExtraArgs, s.ProtonForm.GamescopeExtraArgs)
	syncStringSignal(sig.protonGameModeCommand, s.ProtonForm.GameModeCommand)
	syncStringSignal(sig.protonEnvVars, s.ProtonForm.CustomEnvVars)
	syncBoolSignal(sig.protonGamescope, s.ProtonForm.UseGamescope)
	syncBoolSignal(sig.protonHDR, s.ProtonForm.GamescopeHDR)
	syncBoolSignal(sig.protonGameMode, s.ProtonForm.UseGameMode)
	syncBoolSignal(sig.protonMango, s.ProtonForm.UseMangoHud)
	syncBoolSignal(sig.protonWayland, s.ProtonForm.UseWayland)
	syncBoolSignal(sig.protonSDL, s.ProtonForm.UseSDLInput)
	syncBoolSignal(sig.protonDXVKAsync, s.ProtonForm.UseDXVKAsync)
	syncBoolSignal(sig.protonFSync, s.ProtonForm.UseFSync)
	syncBoolSignal(sig.protonESync, s.ProtonForm.UseESync)
	syncBoolSignal(sig.protonPrime, s.ProtonForm.UsePrimeOffload)
	syncBoolSignal(sig.protonDLSSUpgrade, s.ProtonForm.DLSSUpgrade)
	syncBoolSignal(sig.protonDLSS, s.ProtonForm.DLSSIndicator)
	syncBoolSignal(sig.protonReflex, s.ProtonForm.UseVKReflex)
	syncBoolSignal(sig.protonCanonical, s.ProtonForm.UseCanonicalHole)
	syncStringSignal(sig.wishLinkPhone, s.wishLink.phone)
	syncStringSignal(sig.wishLinkCode, s.wishLink.code)
	syncStringSignal(sig.gallerySearch, s.gallery.searchInput)
	syncStringSignal(sig.galleryAlbum, s.gallery.albumNameInput)
	syncStringSignal(sig.galleryRename, s.gallery.renameAlbumInput)
	syncStringSignal(sig.galleryTag, s.gallery.tagNameInput)
}

func (s *Shell) notifyModelChange(prev, next state.Model) {
	if s.rx.sig == nil {
		return
	}
	var mask dirtyMask
	if prev.Library != next.Library {
		mask |= dirtyOverlay | dirtySettings
	}
	if prev.Station.Classic != next.Station.Classic {
		mask |= dirtyAll
	}
	if prev.Station.Notices != next.Station.Notices {
		mask |= dirtyChrome | dirtyOverlay
	}
	if prev.Station.Welcome != next.Station.Welcome {
		mask |= dirtyOverlay
	}
	if prev.Station != next.Station {
		mask |= dirtySettings
		if prev.Station.Record != next.Station.Record {
			mask |= dirtyGameData
		}
		if prev.Station.StationPreferences != next.Station.StationPreferences {
			mask |= dirtyStage | dirtyHomeHero | dirtyNews | dirtyHomeDock
		}
	}
	if prev.Page != next.Page {
		s.rx.sig.pageDir.Set(pageTransitionDir(prev.Page, next.Page))
		mask |= dirtyStage | dirtyChrome | dirtyHomeHero | dirtyNews | dirtyHomeDock
		switch next.Page {
		case state.WishAnalysis:
			mask |= dirtyWish
		case state.CheckIn:
			mask |= dirtyCheckIn
		case state.GameData:
			mask |= dirtyGameData
		case state.Gallery:
			mask |= dirtyGallery | dirtyGalleryCanvas
		case state.LauncherSettings:
			mask |= dirtySettings
		}
		if next.Page != state.Home {
			s.bannerRotation.deadline = time.Time{}
			s.resetBannerSlide()
			s.staminaOpen = false
			s.playtimeOpen = false
		}
	}
	if prev.Overlay != next.Overlay {
		if next.Overlay != state.NoOverlay {
			s.staminaOpen = false
			s.playtimeOpen = false
		}
		mask |= dirtyOverlay | dirtyChrome | dirtyHomeDock | dirtyHomeHero | dirtyNews
	}
	if prev.AccentFollow != next.AccentFollow || prev.ReducedMotion != next.ReducedMotion ||
		prev.SystemReducedMotion != next.SystemReducedMotion || prev.Motion != next.Motion ||
		prev.Media != next.Media || prev.MediaPreview != next.MediaPreview ||
		prev.CustomBackground != next.CustomBackground || prev.NormalMode != next.NormalMode ||
		prev.DemoPaused != next.DemoPaused {
		mask |= dirtyAll
	}
	if prev.Bar != next.Bar || prev.BarDeadline != next.BarDeadline {
		mask |= dirtyMediaBar
	}
	if next.HomeAccounts.Open && !prev.HomeAccounts.Open {
		s.staminaOpen = false
		s.playtimeOpen = false
	}
	if prev.Station.PausePreload != next.Station.PausePreload || prev.Flow != next.Flow || prev.Progress != next.Progress || prev.Transfer != next.Transfer ||
		prev.Download != next.Download || prev.VoicePack != next.VoicePack || prev.Managed != next.Managed || prev.Login != next.Login ||
		prev.HomeAccounts != next.HomeAccounts {
		mask |= dirtyHomeDock | dirtyOverlay | dirtySettings
	}
	if prev.News != next.News || prev.NewsTab != next.NewsTab || prev.NewsIndex != next.NewsIndex ||
		prev.NewsRequest != next.NewsRequest || prev.NewsRows != next.NewsRows || prev.NewsBanners != next.NewsBanners ||
		prev.NewsFromCache != next.NewsFromCache || prev.NewsRefreshing != next.NewsRefreshing {
		mask |= dirtyNews
		if next.Overlay == state.NewsDetails {
			mask |= dirtyOverlay
		}
	}
	if prev.Detail != next.Detail || prev.DetailURL != next.DetailURL || prev.DetailTitle != next.DetailTitle || prev.DetailDate != next.DetailDate ||
		prev.DetailBody != next.DetailBody || prev.DetailError != next.DetailError || prev.DetailItem != next.DetailItem {
		mask |= dirtyOverlay
	}
	if prev.CheckIn != next.CheckIn {
		mask |= dirtyCheckIn | dirtyGameData | dirtyHomeDock | dirtyHomeHero
	}
	if prev.Wish != next.Wish {
		mask |= dirtyWish | dirtyOverlay
		if prev.Wish.Link != next.Wish.Link {
			mask |= dirtySettings
		}
	}
	if prev.Gallery != next.Gallery {
		mask |= dirtyGallery | dirtyGalleryCanvas | dirtyGalleryViewer | dirtyStage | dirtySettings
	}
	if prev.PlayTime != next.PlayTime {
		if prev.PlayTime.Tab != next.PlayTime.Tab {
			dir := int8(1)
			if next.PlayTime.Tab < prev.PlayTime.Tab {
				dir = -1
			}
			s.rx.sig.playtimeTabDir.Set(dir)
		}
		if prev.PlayTime.CalendarMode != next.PlayTime.CalendarMode {
			s.rx.sig.playtimeCalDir.Set(0)
		} else if prev.PlayTime.SelectedYear != next.PlayTime.SelectedYear || prev.PlayTime.SelectedMonth != next.PlayTime.SelectedMonth {
			prevOrd := prev.PlayTime.SelectedYear*12 + prev.PlayTime.SelectedMonth
			nextOrd := next.PlayTime.SelectedYear*12 + next.PlayTime.SelectedMonth
			dir := int8(0)
			if nextOrd > prevOrd {
				dir = 1
			} else if nextOrd < prevOrd {
				dir = -1
			}
			s.rx.sig.playtimeCalDir.Set(dir)
		}
		mask |= dirtyHomeDock | dirtyOverlay
	}
	if prev.SettingsSection != next.SettingsSection {
		s.rx.sig.settingsSecDir.Set(settingsSectionDir(prev.SettingsSection, next.SettingsSection))
	}
	if prev.SettingsSection != next.SettingsSection || prev.ShowMaintenance != next.ShowMaintenance || prev.CloseToTray != next.CloseToTray ||
		prev.CheckUpdates != next.CheckUpdates || prev.Network != next.Network || prev.Proton != next.Proton ||
		prev.Update != next.Update || prev.Storage != next.Storage {
		mask |= dirtySettings | dirtyChrome | dirtyOverlay
	}
	if (prev.Page != next.Page || prev.SettingsSection != next.SettingsSection) &&
		next.Page == state.LauncherSettings && next.SettingsSection == state.SettingsNetwork {
		s.resetDownloadForm()
	}
	s.syncFormSignals()
	s.markDirty(mask)
	s.rescheduleTimers()
	s.syncMediaPlayState()
	if !s.rx.pumping {
		s.schedulePump()
	}
}

func cancelTimer(fn *func()) {
	if *fn != nil {
		(*fn)()
		*fn = nil
	}
}

func (s *Shell) stopAllTimers() {
	sig := s.rx.sig
	if sig == nil {
		return
	}
	if sig.demoLoop != nil {
		sig.demoLoop.Stop()
	}
	if sig.canvasLoop != nil {
		sig.canvasLoop.Stop()
	}
	cancelTimer(&sig.visibilityCancel)
	cancelTimer(&sig.videoReleaseCancel)
	cancelTimer(&sig.videoReplayCancel)
	cancelTimer(&sig.secondCancel)
	cancelTimer(&sig.mediaReadyCancel)
	cancelTimer(&sig.brandingRetryCancel)
	cancelTimer(&sig.mediaBarCancel)
	cancelTimer(&sig.bannerRotateCancel)
	cancelTimer(&sig.bannerWheelCancel)
	cancelTimer(&sig.transferCancel)
	cancelTimer(&sig.downloadProcCancel)
	cancelTimer(&sig.downloadOfferCancel)
	cancelTimer(&sig.galleryVideoCancel)
}

func (s *Shell) rescheduleTimers() {
	c := s.rx.uiCtx.Load()
	sig := s.rx.sig
	if c == nil || sig == nil || s.ctx.Err() != nil {
		return
	}
	// 素材重试和进程观察照常运行，暂停范围仅限界面刷新。
	if !s.brandingRetryAt.IsZero() && !s.brandingPending && s.Source != nil {
		if sig.brandingRetryCancel == nil {
			delay := max(s.brandingRetryAt.Sub(c.Now()), time.Millisecond)
			sig.brandingRetryCancel = c.After(delay, func() {
				sig.brandingRetryCancel = nil
				s.pump()
			})
		}
	} else {
		cancelTimer(&sig.brandingRetryCancel)
	}

	// 静态窗口开始播放或计时时立即检查，后续由同一个低频计时器复查。
	if s.WindowOccluded != nil && !s.rx.suspended && sig.visibilityCancel == nil {
		s.checkVisibility(c)
	}
	if s.rx.suspended {
		cancelTimer(&sig.secondCancel)
		cancelTimer(&sig.mediaReadyCancel)
		cancelTimer(&sig.transferCancel)
		cancelTimer(&sig.mediaBarCancel)
		cancelTimer(&sig.galleryVideoCancel)
		cancelTimer(&sig.bannerWheelCancel)
		s.rescheduleBannerRotation(c)
		if sig.demoLoop != nil {
			sig.demoLoop.Stop()
		}
		if sig.canvasLoop != nil {
			sig.canvasLoop.Stop()
		}
		return
	}
	// 仅在有实测值时排一次到期检查。连续采样延后期限，无需逐秒唤醒首页。
	h := &s.transferHistory
	if h.expires.IsZero() {
		cancelTimer(&sig.transferCancel)
	} else if sig.transferCancel == nil {
		sig.transferCancel = c.After(max(0, h.expires.Sub(c.Now())), func() {
			sig.transferCancel = nil
			if !c.Now().Before(h.expires) {
				*h = transferHistory{stale: true}
				s.markDirty(dirtyHomeDock)
			}
			s.rescheduleTimers()
		})
	}

	// Demo operation frame loop.
	if s.pending != nil && !s.Model.DemoPaused {
		if sig.demoLoop != nil && !sig.demoLoop.Running() {
			sig.demoLoop.Start()
		}
	} else if sig.demoLoop != nil && sig.demoLoop.Running() {
		sig.demoLoop.Stop()
	}

	// 1-second timer for running game duration, stamina countdown, or SMS cooldown.
	if s.needsSecond() {
		if sig.secondCancel == nil {
			sig.secondCancel = c.After(time.Second, func() {
				sig.secondCancel = nil
				s.refreshClock(c)
				s.rescheduleTimers()
			})
		}
	} else {
		cancelTimer(&sig.secondCancel)
	}

	// Media player readiness polling (only while loading or swapping nextPlayer).
	needMediaReady := s.backgroundVisible() && (s.nextPlayer != nil || (s.Player != nil && s.Model.Media == state.MediaLoading))
	if needMediaReady {
		if sig.mediaReadyCancel == nil {
			sig.mediaReadyCancel = c.After(50*time.Millisecond, func() {
				sig.mediaReadyCancel = nil
				s.pump()
			})
		}
	} else {
		cancelTimer(&sig.mediaReadyCancel)
	}

	// Media bar leaving deadline timer.
	if s.Model.Bar == state.MediaBarLeaving && !s.Model.BarDeadline.IsZero() {
		cancelTimer(&sig.mediaBarCancel)
		delay := max(s.Model.BarDeadline.Sub(c.Now()), time.Millisecond)
		sig.mediaBarCancel = c.After(delay, func() {
			sig.mediaBarCancel = nil
			s.evaluateMediaBar(c)
		})
	} else {
		cancelTimer(&sig.mediaBarCancel)
	}

	// Banner rotation timer.
	s.rescheduleBannerRotation(c)

	// Gallery video playhead timer runs only while the active video plays.
	p := s.gallery.viewer.videoPlayer
	if s.Model.Page == state.Gallery && s.Model.Gallery.ViewerOpen && p != nil && p.Playing() && p.Err() == nil {
		if sig.galleryVideoCancel == nil {
			sig.galleryVideoCancel = c.After(100*time.Millisecond, func() {
				sig.galleryVideoCancel = nil
				if s.Model.Page == state.Gallery && s.Model.Gallery.ViewerOpen && s.gallery.viewer.videoPlayer != nil {
					s.markDirty(dirtyGalleryViewer)
					s.rescheduleTimers()
				}
			})
		}
	} else {
		cancelTimer(&sig.galleryVideoCancel)
	}
}

func (s *Shell) needsSecond() bool {
	needSecond := s.Model.PlayTime.UndoID != 0 || s.Model.Download.GameRunning || s.Model.PlayTime.ActiveRunning ||
		(s.Model.Wish.Link.Phase == state.WishLinking && s.Model.Wish.Link.Step == state.WishLinkPhone && state.WishLinkCooldown(s.Model.Wish.Link.SMSUntil, s.now) > 0)
	if needSecond || s.Model.Page != state.Home || s.Model.Overlay != state.NoOverlay {
		return needSecond
	}
	f, ok := s.homeStaminaAvailable()
	return ok && !f.Full
}

func (s *Shell) refreshClock(c *ui.Context) {
	s.now = c.Now()
	if s.Model.PlayTime.UndoID != 0 && !s.now.Before(s.Model.PlayTime.UndoUntil) {
		s.Dispatch(state.Event{Kind: state.PlayTimeExpire, Now: s.now})
	}
	if s.Model.PlayTime.ActiveRunning {
		today := s.now.Local().Format("2006-01-02")
		if s.playtime.lastTickDate != "" && s.playtime.lastTickDate != today {
			s.Dispatch(state.Event{Kind: state.PlayTimeLoad, Now: s.now})
		}
		s.playtime.lastTickDate = today
	} else {
		s.playtime.lastTickDate = ""
	}
	s.markDirty(dirtyHomeDock | dirtyOverlay)
}

func (s *Shell) backgroundVisible() bool {
	// 电台的子页面和主页一样，均有不透明底层。
	return !s.Model.MediaPreview && !s.Model.CustomBackground && (s.BackgroundOverride || !s.stationTheme()) && s.Model.Page != state.LauncherSettings &&
		!(s.Model.Page == state.Gallery && (s.Model.Gallery.ViewerOpen || (s.Model.Gallery.ViewMode == state.GalleryViewCanvas && len(s.gallery.assets) > 0)))
}

func (s *Shell) syncMediaPlayState() {
	if s.Model.MediaPreview {
		return
	}
	visible := !s.rx.suspended && s.backgroundVisible()
	if p := s.Player; p != nil {
		play := visible && s.Model.AnimateBackground()
		if play && !p.Playing() && (s.rx.sig == nil || s.rx.sig.videoReplayCancel == nil) {
			p.Play()
		} else if !play && p.Playing() {
			p.Pause()
		}
	}
	if p := s.nextPlayer; p != nil {
		play := visible && s.Model.Motion && s.motion()
		if play && !p.Playing() {
			p.Play()
		} else if !play && p.Playing() {
			p.Pause()
		}
	}
}
