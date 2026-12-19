// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// "Liquid Spatial": the version's key art and video fill the window edge-to-edge
// without a solid black bezel. Controls float as translucent Liquid Glass islands
// whose edges refract the living artwork underneath, while one art-derived tone
// lights the primary launch action and quiet micro-accents.
var (
	ink       = style.Hex("#0B0C10")
	pureWhite = style.Hex("#FFFFFF")
	paper     = style.Hex("#F5F7FA")
	muted     = style.Hex("#9EA6B6")
	warning   = style.Hex("#FFC857")
	// The farther candidate stays distinguishable from any artwork tone;
	// their RGB separation also bounds the worst-case midpoint distance.
	wishWarningWarm = style.Hex("#FF9966")
	wishWarningCool = style.Hex("#66DDFF")
	// Pity bar stops: emerald while early, crimson past the pool's threshold.
	wishPityGreen           = style.Hex("#1CE38A")
	wishPityRed             = style.Hex("#E04B3E")
	wishUpAccent            = style.Hex("#FF9B4A")
	hairline                = style.RGBA(255, 255, 255, .12)
	bezel                   = style.Hex("#0B0D13")
	homeTransferTint        = style.RGBA(12, 14, 22, .56)
	homeTransferCancelFill  = style.RGBA(255, 255, 255, .08)
	homeTransferCancelHover = style.RGBA(255, 107, 107, .22)
	homeTransferCancelPress = style.RGBA(255, 107, 107, .32)
	homeTransferCancelText  = style.Hex("#FF9494")
	homeTransferNoteFill    = style.RGBA(255, 200, 87, .12)
	voicePackCardFill       = style.RGBA(255, 255, 255, .04)
	voicePackCardBorder     = style.RGBA(255, 255, 255, .09)
)

const (
	editionButtonWidth     float32 = 124
	editionButtonRadius    float32 = 12
	installDialogWidth     float32 = 524
	installDialogHeight    float32 = 396
	installDialogEmpty     float32 = 318
	installDialogInset     float32 = 24
	installDialogGap       float32 = 14
	installPathHeight      float32 = 40
	installCloseSize       float32 = 32
	installDialogTitleSize float32 = 22
)

const (
	downloadInputHeight        float32 = 36
	downloadGap                float32 = 10
	downloadTitleSize          float32 = 20
	downloadBodySize           float32 = 14
	downloadCaptionSize        float32 = 12
	downloadButtonHeight       float32 = 36
	downloadMeterHeight        float32 = 4
	downloadStatusHeight       float32 = 24
	homeDownloadGap            float32 = 8
	homeDockHeight             float32 = 56
	homeDockPrimaryWidth       float32 = 198
	homeDockCompanionGap       float32 = 10
	homeDockWidth                      = homeDockPrimaryWidth + homeDockCompanionGap + homeDockHeight
	homePreloadChipWidth       float32 = 126
	homePreloadChipGap         float32 = 8
	homeDockBadgeSize          float32 = 36
	homeDockPopupInset         float32 = 16
	homeDockPopupRadius        float32 = 20
	homeTransferWidth          float32 = 264
	homeTransferPaddingY       float32 = 14
	homeTransferGap            float32 = 10
	homeTransferDotSize        float32 = 7
	homeTransferBarHeight      float32 = 4
	homeTransferCancelHeight   float32 = 24
	homeTransferCancelRadius   float32 = 12
	homeTransferSpeedSize      float32 = 17
	homeTransferTitleSize      float32 = 13
	homeTransferMetaSize       float32 = 11
	locateActionGap            float32 = 6
	locateActionTextSize       float32 = 12
	bezelWidth                 float32 = 0
	canvasRadius               float32 = 0
	cardRadius                 float32 = 18
	contentLeft                float32 = 32
	homeLeft                           = contentLeft
	newsWidth                  float32 = 480
	newsHeight                 float32 = 128
	coverWidth                 float32 = 200
	coverHeight                        = newsHeight
	homeBottom                 float32 = 72
	sheetInset                 float32 = 16
	sheetEnterDistance         float32 = 24
	sheetExitDistance          float32 = 16
	pageSlideDistance          float32 = 28
	pageExitDistance           float32 = 20
	pageDepthDistance          float32 = 16
	settingsSectionEnterY      float32 = 10
	popupEnterDistance         float32 = 8
	popupExitDistance          float32 = 6
	sheetRadius                float32 = 24
	sheetGap                   float32 = 14
	sheetWidth                 float32 = 420
	updateOfferDialogWidth     float32 = 960
	updateChangelogDialogWidth float32 = 960
	updateHistoryDialogWidth   float32 = 740
	updateDialogMaxHeight      float32 = 604
	updateDialogLeftWidth      float32 = 284
	updateDialogRadius         float32 = 16
	updatePosterMaxHeight      float32 = 310
	updatePosterCompactHeight  float32 = 256
	updateCoverOfferMaxHeight  float32 = 280
	updateCoverReadMaxHeight   float32 = 300
	locateGameDialogWidth      float32 = 548
	locateGameDialogHeight     float32 = 520
	gameSettingsWidthRatio     float32 = 2.0 / 3.0
	gameSettingsHeightRatio    float32 = .72
	gameSettingsNavWidth       float32 = 148
	gameSettingsTabHeight      float32 = 40
	gameSettingsTabRadius      float32 = 10
	gameSettingsTabGap         float32 = 6
	gameSettingsTabInset       float32 = 12
	gameSettingsTabMark        float32 = 3
	gameSettingsPaneGap        float32 = 18
	gameSettingsHeadingSize    float32 = 16
	voicePackCardPadY          float32 = 16
	voicePackCardPadX          float32 = 18
	voicePackCardRadius        float32 = 16
	voicePackCardGap           float32 = 12
	voicePackRowInnerGap       float32 = 8
	voicePackActionGap         float32 = 8
	voicePackButtonHeight      float32 = 30
	voicePackButtonRadius      float32 = 15
	voicePackButtonPadX        float32 = 13
	voicePackBadgeHeight       float32 = 20
	voicePackBadgePadX         float32 = 8
	voicePackBadgeFontSize     float32 = 11
	voicePackFootSize          float32 = 11
	voicePackProgressHeight    float32 = 4
	launcherSettingsTop        float32 = 74
	launcherSettingsInset      float32 = 32
	launcherSettingsTitleSize  float32 = 26
	launcherSettingsNavWidth   float32 = 216
	launcherSettingsTabHeight  float32 = 40
	launcherSettingsGap        float32 = 18
	launcherSettingsBodyWidth  float32 = 700
	launcherSettingsColumnGap  float32 = 32
	dockRight                  float32 = 32
	actionWidth                float32 = 244
	actionHeight               float32 = 58
	menuGap                    float32 = 10
	gameSettingsIconSize       float32 = 17
	gameSettingsLabelSize      float32 = 10
	gameSettingsLabelGap       float32 = 3
	dockWidth                          = actionWidth + menuGap + actionHeight
	deckHeight                 float32 = 96
	deckGap                    float32 = 10
	captionSize                float32 = 32
	captionPillHeight          float32 = 42
	sloganTop                  float32 = 166
	sloganWidth                float32 = 440
	sloganHeight               float32 = 196
	wishInset                  float32 = 32
	wishHeaderTop              float32 = 72
	wishCardsTop               float32 = 148
	wishImportReportHeight     float32 = 24
	wishLinkNoteHeight         float32 = 26
	wishCardMinWidth           float32 = 290
	wishCardGap                float32 = 16
	wishCardRadius             float32 = 18
	wishCardPaddingY           float32 = 16
	wishRowHeight              float32 = 30
	wishRowGap                 float32 = 3
	wishIconSize               float32 = 26
	wishNarrowCardH            float32 = 440
	wishBottomInset            float32 = 28
	wishRecordBarInsetTop      float32 = 2
	wishRecordBarInsetBottom   float32 = 2
	wishRecordBarRadius        float32 = 6
	wishRecordBarOpacity       float32 = .30
	wishOpaqueBarMix           float32 = .72
	wishRecordPityWidth        float32 = 64
	wishPoolHeaderHeight       float32 = 24
	wishPoolMetaHeight         float32 = 16
	wishPoolStatRowHeight      float32 = 18
	wishPoolSectionHeight      float32 = 24
	wishMonospace                      = "Consolas"
	wishIconCacheSize                  = 128
	wishIconDecodeEdge                 = 96
	wishDetailDecodeEdge               = 512
	wishTextFootnote           float32 = 11
	wishTextIndex              float32 = 11
	wishTextCaption            float32 = 12
	wishTextBody               float32 = 13
	wishTextNumber             float32 = 13
	wishTextHelp               float32 = 14
	wishTextPool               float32 = 16
	wishTextIcon               float32 = 14
	wishTextDialog             float32 = 22
	wishTextTitle              float32 = 28
	wishSpaceXXS               float32 = 4
	wishSpaceXS                float32 = 5
	wishSpaceSM                float32 = 6
	wishSpaceMD                float32 = 8
	wishSpaceLG                float32 = 10
	wishSpaceXL                float32 = 12
	wishSpaceXXL               float32 = 16
	wishSpaceHero              float32 = 18
	wishHairlineWidth          float32 = 1
	wishHeaderHeight           float32 = 42
	wishActionsHeight          float32 = 38
	wishNarrowHeaderExtra      float32 = 46
	wishSourceDotSize          float32 = 6
	wishEmptyPadding           float32 = 28
	wishRecordsMinHeight       float32 = 80
	wishIconRadius             float32 = 6
	wishIconInitialLeft        float32 = 8
	wishIconInitialTop         float32 = 3
	wishIconCornerRight        float32 = 3
	wishIconCornerBottom       float32 = 2
	wishConfirmWidth           float32 = 440
	wishConfirmOffsetY         float32 = 130
	wishConfirmPadding         float32 = 26
	wishBloomSize              float32 = 720
	wishBloomRight             float32 = -200
	wishBloomBottom            float32 = -260
	wishHighlightOpacity       float32 = .14
	wishBackdropOpacity        float32 = .68
	wishOpaqueHighlightMix     float32 = .82
	wishBodyLineHeight         float32 = 1.6
	checkinInset               float32 = 32
	checkinBottomInset         float32 = 28
	checkinHeaderTop           float32 = 72
	checkinBodyTop             float32 = 136
	checkinBodyGap             float32 = 16
	checkinCardPadding         float32 = 20
	checkinCardRadius          float32 = 20
	checkinCardGap             float32 = 16
	checkinStatusMin           float32 = 230
	checkinRowHeight           float32 = 26
	checkinSourceDotSize       float32 = 6
	checkinTextIndex           float32 = 12
	checkinTextCaption         float32 = 12
	checkinTextBody            float32 = 13
	checkinTextHelp            float32 = 15
	checkinTextValue           float32 = 22
	checkinTextTitle           float32 = 28
	checkinSpaceXXS            float32 = 4
	checkinSpaceXS             float32 = 6
	checkinSpaceSM             float32 = 8
	checkinSpaceMD             float32 = 12
	checkinSpaceLG             float32 = 18
	checkinSpaceXL             float32 = 24
	checkinHairlineWidth       float32 = 1
	checkinStatusOpacity       float32 = .24
	gameDataAvatarSize         float32 = 38
	gameDataAvatarRadius       float32 = 10
	// Hethereau Gallery page layout constants.
	galleryInset                float32 = 24
	galleryHeaderTop            float32 = 68
	galleryCanvasBarTop         float32 = 66
	galleryToolbarHeight        float32 = 38
	galleryTabsHeight           float32 = 34
	galleryGridTop              float32 = 152
	galleryGridTopNotice        float32 = 178
	galleryStatusBarHeight      float32 = 34
	galleryBottomInset          float32 = 16
	galleryDateHeaderHeight     float32 = 32
	galleryTileMinWidth         float32 = 228
	galleryTileGap              float32 = 14
	galleryTileFooterHeight     float32 = 34
	galleryTileRadius           float32 = 12
	galleryControlHeight        float32 = 32
	galleryViewerBarHeight      float32 = 54
	galleryViewerFootHeight     float32 = 66
	gallerySettingsDialogWidth  float32 = 740
	gallerySettingsDialogHeight float32 = 490
	gallerySettingsNavWidth     float32 = 176
	gallerySearchWidth          float32 = 176
	galleryOrganizeDialogWidth  float32 = 490
	galleryOrganizeDialogHeight float32 = 450
	galleryVideoBarHeight       float32 = 48
	galleryCanvasUnitW          float32 = 224
	galleryCanvasUnitH          float32 = 126
	galleryCanvasZoomMin        float32 = 0.45
	galleryCanvasZoomMax        float32 = 1.85
	// PlayTime pill, popover and statistics dialog layout constants.
	homePlayTimeWidth         float32 = 344
	homePlayTimeHeight        float32 = 304
	homePlayTimeInset         float32 = 16
	homePlayTimePillHeight    float32 = 36
	homePlayTimeChartH        float32 = 46
	playTimeDialogWidth       float32 = 960
	playTimeDialogHeight      float32 = 638
	playTimeDialogRadius      float32 = 24
	charDetailLeftWidth       float32 = 396
	charDetailBannerHeight    float32 = 224
	charDetailForkArtSize     float32 = 44
	charDetailPieceArtSize    float32 = 36
	playTimeBarPlotHeight     float32 = 86
	playTimeHeatmapGridHeight float32 = 105
	monoFont                          = "Bahnschrift"
)

// The first-screen prefetch estimate is kept out of the layout block above so
// adding it never realigns every constant; see wishFirstScreenRows.
const (
	wishIconFirstScreenMaxRows         = 24
	wishIconFootnoteLine       float32 = 20
)

func launcherTheme() *ui.Theme {
	t := *ui.DarkTheme()
	t.Background, t.Text, t.TextMuted = ink, paper, muted
	t.Accent, t.AccentText, t.Focus = defaultAccent, ink, defaultAccent
	t.InactiveAccent = defaultAccent
	t.Surface, t.SurfaceHover = style.Hex("#161922"), style.Hex("#202432")
	t.Border, t.Radius, t.FontSize = hairline, 10, 14
	t.Font = "Microsoft YaHei UI"
	return &t
}

func (s *Shell) ensureAccentCache() {
	if s.accentCache.valid && s.accentCache.accent == s.Accent && s.accentCache.follow == s.Model.AccentFollow {
		return
	}
	tone := defaultAccent
	if s.Accent.A != 0 && s.Model.AccentFollow {
		tone = s.Accent
	}
	toneText := accentReadable(tone)
	dist := func(candidate style.Color) int {
		r, g, b := int(candidate.R)-int(toneText.R), int(candidate.G)-int(toneText.G), int(candidate.B)-int(toneText.B)
		return r*r + g*g + b*b
	}
	warning := wishWarningCool
	if dist(wishWarningWarm) >= dist(wishWarningCool) {
		warning = wishWarningWarm
	}
	s.accentCache.valid = true
	s.accentCache.accent = s.Accent
	s.accentCache.follow = s.Model.AccentFollow
	s.accentCache.tone = tone
	s.accentCache.onTone = accentForeground(tone)
	s.accentCache.toneText = toneText
	s.accentCache.companion = accentCompanion(tone)
	s.accentCache.warning = warning
}

// tone is the launch colour: the key art's own vivid hue when one was derived,
// the default signal gold otherwise.
func (s *Shell) tone() style.Color {
	s.ensureAccentCache()
	return s.accentCache.tone
}

// onTone returns crisp dark ink or pure white over a tone-filled control.
func (s *Shell) onTone() style.Color {
	s.ensureAccentCache()
	return s.accentCache.onTone
}

// toneText returns a high-legibility foreground accent for text, links and fine
// indicators painted over dark glass surfaces.
func (s *Shell) toneText() style.Color {
	s.ensureAccentCache()
	return s.accentCache.toneText
}

// toneCompanion returns the cached prismatic hue-shifted companion of s.tone().
func (s *Shell) toneCompanion() style.Color {
	s.ensureAccentCache()
	return s.accentCache.companion
}

func (s *Shell) motion() bool { return !s.Model.ReducedMotion && !s.Model.SystemReducedMotion }

// mono is the Latin index type: Bahnschrift's DIN-like figures, tracked out.
func mono(s string, size float32) ui.Element {
	return ui.Text(s).Style(style.Font(monoFont), style.FontSize(size), style.LetterSpacing(size*.08), style.SingleLine(true))
}

// canvas is the full-bleed viewport covering the entire window edge-to-edge.
func canvas(key string) ui.Element {
	return ui.Box().Key(key).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Overflow(style.Clip))
}

func (s *Shell) stageMount() {
	sig := s.ensureSignals()
	canvas("stage").PassThrough(true).Children(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), ui.GradientFill(ui.LinearGradient{From: style.Hex("#1B202C"), To: style.Hex("#0B0D13"), Angle: 145}))
		ui.Dynamic(func() {
			_ = sig.stage.Get()
			if s.Poster != nil {
				ui.Image(s.Poster).Fit(ui.Cover).Key("background-still").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0))
			} else {
				// Native, asset-free ambient backdrop; official artwork is never bundled.
				tone := s.tone()
				ui.Box().Style(style.Position(style.Absolute), style.Right(-220), style.Top(-260), style.Width(860), style.Height(860), ui.GradientFill(ui.RadialGradient{
					Radius: 430,
					Stops: []ui.GradientStop{
						{Color: tone.Alpha(.14), At: 0},
						{Color: tone.Alpha(.04), At: .52},
						{Color: style.Transparent, At: 1},
					},
				})).PassThrough(true)
				ui.Box().Style(style.Position(style.Absolute), style.Right(-140), style.Top(-180), style.Width(680), style.Height(680), style.Radius(340), style.BorderWidth(1), style.BorderColor(tone.Alpha(.12)))
				ui.Box().Style(style.Position(style.Absolute), style.Right(-20), style.Top(-60), style.Width(440), style.Height(440), style.Radius(220), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .07)))
			}
		})
		// Mount while loading: construction advances the native decoder. Hiding
		// an unready/paused surface must not stop its initialization. Keying on
		// the player pointer keeps ui.Video stably mounted across state changes.
		ui.DynamicOn(func() *ui.VideoPlayer {
			_ = sig.stage.Get()
			if s.Player == nil || s.Model.MediaPreview || s.Model.Media == state.MediaUnavailable {
				return nil
			}
			return s.Player
		}, func(player *ui.VideoPlayer) {
			if player == nil {
				return
			}
			ui.Video(player).Fit(ui.Cover).Label("背景视频").Style(
				style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
				style.Opacity(func() float32 {
					_ = sig.stage.Get()
					occluded := s.Model.Page == state.LauncherSettings ||
						(s.Model.Page == state.Gallery && (s.Model.Gallery.ViewerOpen || (s.Model.Gallery.ViewMode == state.GalleryViewCanvas && len(s.gallery.assets) > 0)))
					if occluded || s.Model.Media == state.MediaLoading || !s.Model.AnimateBackground() {
						return 0
					}
					return 1
				}),
			)
		})
		// A replacement decodes behind the visible frame. It must be mounted to
		// start, but stays invisible until tick swaps it in on Ready.
		ui.DynamicOn(func() *ui.VideoPlayer {
			_ = sig.stage.Get()
			if s.nextPlayer == nil || s.Model.MediaPreview {
				return nil
			}
			return s.nextPlayer
		}, func(next *ui.VideoPlayer) {
			if next == nil {
				return
			}
			ui.Video(next).Fit(ui.Cover).Label("背景视频（预载）").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Opacity(0))
		})
		// Whisper atmospheric vignette only — preserves any version's colours
		// while giving floating glass and logo/slogan effortless legibility.
		ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0), style.Width(460), ui.GradientFill(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: style.RGBA(6, 8, 13, .28), At: 0}, {Color: style.RGBA(6, 8, 13, .08), At: .62}, {Color: style.Transparent, At: 1},
		}}))
		ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Height(96), ui.GradientFill(ui.LinearGradient{From: style.RGBA(6, 8, 13, .24), To: style.Transparent, Angle: 180}))
		ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Bottom(0), style.Right(0), style.Height(240), ui.GradientFill(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: style.Transparent, At: 0}, {Color: style.RGBA(6, 8, 13, .16), At: .5}, {Color: style.RGBA(6, 8, 13, .54), At: 1},
		}}))
	})
}

func (s *Shell) homePageMount() {
	c := ui.Current()
	sig := s.ensureSignals()
	ui.Dynamic(func() {
		_ = sig.homeHero.Get()
		_ = c.Size().Get()
		s.hero()
	})
	ui.Dynamic(func() {
		_ = sig.homeHero.Get()
		_ = sig.newsCollapsed.Get()
		_ = c.Size().Get()
		s.newsCard()
	})
	ui.DynamicOn(func() bool {
		_ = sig.homeDock.Get()
		return s.Model.NormalMode
	}, func(normal bool) {
		if normal {
			s.homeNormalDockMount()
		} else {
			ui.Dynamic(func() {
				_ = sig.homeDock.Get()
				p := state.Present(s.Model)
				s.locateShown = false
				s.homeDemoActionArea(p)
			})
		}
	})
}

// ButtonBase retains native focus, keyboard activation and accessible names.
func iconButton(key, label, icon string, size float32, fn func()) ui.Element {
	hoverAttr := style.Of(style.Background(style.RGBA(255, 255, 255, .12)), style.TextColor(paper))
	pressAttr := style.Of(style.Background(style.RGBA(255, 255, 255, .20)), style.TextColor(paper))
	b := ui.ButtonBase().Key(key).Label(label).Tooltip(label).Style(
		style.Width(size), style.Height(size), style.Radius(size/2),
		style.Justify(style.Center), style.Align(style.Center),
		style.Background(style.Transparent), style.TextColor(muted),
		style.Hover(hoverAttr), style.FocusVisible(hoverAttr), style.Pressed(pressAttr),
	)
	b.Children(func() { glyph(icon, 15) }).OnClick(fn)
	return b
}

func (s *Shell) topbarMount() {
	sig := s.ensureSignals()
	// The full top strip drags the frameless window cleanly behind the sky pills.
	ui.Box().Key("topbar").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Height(58)).DragWindow()
	ui.Row().Key("caption").Style(style.Position(style.Absolute), style.Right(20), style.Top(skyBarTop), style.Height(captionPillHeight), style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Dynamic(func() {
			_ = sig.chrome.Get()
			_ = sig.tone.Get()
			s.updatePill()
		})
		// Launcher settings + window controls unified inside one top-right Prismatic Liquid Glass capsule.
		ui.Row().Key("window-controls-pill").Style(style.Height(captionPillHeight), style.Padding(4, 5), style.Gap(3), style.Align(style.Center), style.Radius(captionPillHeight/2), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 26, Spread: -2, Color: style.RGBA(0, 0, 0, .30)})).Material(liquidGlass{Tint: style.RGBA(12, 16, 28, .26), Accent: s.toneText(), OpaqueFill: style.Hex("#161922")}).
			Children(func() {
				s.settingsSkyButtonMount()
				ui.Box().Style(style.Width(1), style.Height(16), style.Background(style.RGBA(255, 255, 255, .14)), style.Margin(0, 2)).PassThrough(true)
				for _, item := range []struct {
					key, label, icon string
					fn               func()
				}{
					{"minimize", "最小化", "\uE921", s.Minimize},
					{"maximize", "最大化或还原", "\uE922", s.Maximize},
					{"close", "关闭窗口", "\uE8BB", func() { s.Dispatch(state.Event{Kind: state.RequestQuit}) }},
				} {
					item := item
					if item.key == "maximize" && s.FixedWindow {
						continue
					}
					hoverBg := style.RGBA(255, 255, 255, .14)
					if item.key == "close" {
						hoverBg = style.Hex("#E5484D")
					}
					b := ui.ButtonBase().Key(item.key).Label(item.label).Tooltip(item.label).
						Style(
							style.Width(captionSize), style.Height(captionSize), style.Radius(captionSize/2),
							style.Justify(style.Center), style.Align(style.Center),
							style.Background(style.Transparent), style.TextColor(paper),
							style.Hover(style.Background(hoverBg)),
							style.FocusVisible(style.Background(style.RGBA(255, 255, 255, .14))),
							style.Pressed(style.Opacity(.80)),
						)
					b.Children(func() { glyph(item.icon, 12) }).OnClick(func() {
						if item.fn != nil {
							item.fn()
						}
					})
				}
			})
	})
}

// Artwork uses its complete source ratio inside a version-neutral safe area.
// No offsets refer to the transparent margins of one particular campaign.
func containedArtwork(key, label string, bitmap *ui.Bitmap, area ui.Rect) {
	w, h := ui.ImageSize(bitmap)
	if w <= 0 || h <= 0 || area.W <= 0 || area.H <= 0 {
		return
	}
	scale := min(area.W/w, area.H/h)
	ui.Image(bitmap).Fit(ui.Contain).Key(key).Style(style.Position(style.Absolute), style.Left(area.X), style.Top(area.Y), style.Width(w*scale), style.Height(h*scale)).Label(label).PassThrough(true)
}

func dockTop(height float32) float32 { return height - homeBottom - newsHeight }

func (s *Shell) hero() {
	c := ui.Current()
	height := c.Size().Get().Height
	if s.Logo != nil {
		containedArtwork("official-logo", "异环官方标志", s.Logo, ui.Rect{X: homeLeft, Y: 74, W: 120, H: 78})
	} else {
		ui.Text("异环").Style(style.Position(style.Absolute), style.Left(homeLeft), style.Top(80), style.FontSize(22), style.FontWeight(700), style.TextColor(paper), ui.TextShadow(0, 2, 12, style.RGBA(0, 0, 0, .48))).PassThrough(true)
	}
	if s.Slogan != nil {
		available := min(sloganHeight, dockTop(height)-32-sloganTop)
		containedArtwork("campaign", "异环官网活动标语", s.Slogan, ui.Rect{X: homeLeft, Y: sloganTop, W: sloganWidth, H: available})
	}
}

func (s *Shell) homeDemoActionArea(p state.Presentation) {
	if _, hasStamina := s.homeStaminaAvailable(); hasStamina && !p.Progress {
		ui.Row().Key("demo-command-telemetry").Style(style.Position(style.Absolute), style.Right(dockRight), style.Bottom(homeBottom+actionHeight+10), style.Align(style.Center), style.Justify(style.End)).Children(func() {
			s.homeStaminaPillMount()
		})
	}
	s.taskDeck(p)
	ui.Box().Key("action-area").Style(style.Position(style.Absolute), style.Right(dockRight+actionHeight+menuGap), style.Bottom(homeBottom), style.Width(actionWidth), style.Height(actionHeight)).Children(func() {
		s.primary(p)
	})
	s.gameSettingsButton()
	s.footer()
}

// locateActionBounds is the first-run link's box: bottom-right, just under
// the download capsule, and touching the strip the media lane reveals over.
// evaluateMediaBar reads the same box so the lane never opens under the link.
func locateActionBounds(width, height float32) ui.Rect {
	return ui.Rect{
		X: width - dockRight - homeDockHeight - homeDockCompanionGap - homeDockPrimaryWidth,
		Y: height - homeBottom + locateActionGap,
		W: homeDockPrimaryWidth,
		H: downloadStatusHeight,
	}
}

func (s *Shell) locateExistingAction() {
	c := ui.Current()
	sz := c.Size().Get()
	r := locateActionBounds(sz.Width, sz.Height)
	toneText := s.toneText()
	ui.Row().Key("locate-existing-row").Style(style.Position(style.Absolute), style.Left(r.X), style.Top(r.Y), style.Width(r.W), style.Height(r.H), style.Justify(style.End), style.Align(style.Center)).Children(func() {
		ui.Text("已下载游戏？点击").Style(style.FontSize(locateActionTextSize), style.TextColor(paper), ui.TextShadow(0, 1, 6, style.RGBA(0, 0, 0, .65)), style.SingleLine(true)).PassThrough(true)
		const label = "定位游戏"
		b := ui.ButtonBase().Key("locate-existing").Label(label).Style(style.Height(downloadStatusHeight), style.Justify(style.Center), style.Align(style.Center))
		b.Draw(func(p *ui.Painter, rect ui.Rect) {
			if p.Hovered() {
				y := rect.Y + rect.H/2 + locateActionTextSize/2 + 2
				p.Line(rect.X, y, rect.X+rect.W, y, 1, toneText)
			}
		})
		b.Children(func() {
			ui.Text(label).Style(style.FontSize(locateActionTextSize), style.FontWeight(600), style.TextColor(toneText), ui.TextShadow(0, 1, 6, style.RGBA(0, 0, 0, .65)), style.SingleLine(true)).PassThrough(true)
		}).OnClick(func() {
			s.ManagedPathInput = ""
			s.syncFormSignals()
			s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.LocateGame})
		})
	})
}

func (s *Shell) dispatchWidth() float32 {
	c := ui.Current()
	width := c.Size().Get().Width
	return max(min(newsWidth, width-homeLeft-dockRight-dockWidth-44), 360)
}

// newsCard floats as a sleek, collapsible Prismatic Liquid Glass broadcast card
// in the lower-left corner, giving maximum room to the full-bleed artwork while
// keeping one-click access to banner stories and announcements.
func (s *Shell) newsCard() {
	c := ui.Current()
	sig := s.ensureSignals()
	tab := s.Model.NewsTab
	if tab > 2 {
		tab = 0
	}
	toneText := s.toneText()
	if s.newsCollapsed {
		headline, _ := s.newsHeadline()
		pill := ui.Row().Key("news-module").Label("官方公告").Style(style.Position(style.Absolute), style.Left(homeLeft), style.Bottom(homeBottom), style.Height(48), style.Width(256), style.Padding(0, 8, 0, 12), style.Gap(10), style.Align(style.Center), style.Radius(24), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 14, Blur: 34, Spread: -2, Color: style.RGBA(0, 0, 0, .34)})).Material(liquidGlass{Tint: style.RGBA(12, 16, 28, .32), Clarity: .36, Accent: toneText, OpaqueFill: style.Hex("#161922")})

		pill.Children(func() {
			ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(toneText), style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 8, Spread: 0, Color: toneText.Alpha(.80)})).PassThrough(true)
			openBtn := ui.ButtonBase().Key("official-news").Label("查看官方公告").Tooltip(headline).
				Style(style.Grow(1), style.MinWidth(0), style.Height(36), style.Align(style.Center), style.TextColor(paper))
			openBtn.Children(func() {
				ui.Text(headline).Style(style.FontSize(12.5), style.FontWeight(600), style.SingleLine(true), style.Grow(1), style.Shrink(1))
			}).OnClick(func() {
				if s.Model.News == state.NewsPresent && s.Model.NewsBanners.Count > 0 {
					s.Dispatch(state.Event{Kind: state.OpenNewsBanner})
					return
				}
				s.newsCollapsed = false
				sig.newsCollapsed.Set(false)
			})
			iconButton("news-expand", "展开公告", "\uE70E", 30, func() {
				s.newsCollapsed = false
				sig.newsCollapsed.Set(false)
			}).Style(style.TextColor(paper))
		})
		return
	}
	width := s.dispatchWidth()
	module := ui.Box().Key("news-module").Label("官方公告").Style(style.Position(style.Absolute), style.Left(homeLeft), style.Bottom(homeBottom), style.Width(width), style.Height(newsHeight), style.Radius(22), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 40, Spread: -2, Color: style.RGBA(0, 0, 0, .36)})).Material(liquidGlass{Tint: style.RGBA(12, 16, 28, .30), Clarity: .40, Accent: toneText, OpaqueFill: style.Hex("#161922")}).
		Ref(&s.bannerRotation.module).
		OnHover(func(in bool) {
			sig.bannerHovered = in
			s.rescheduleBannerRotation(c)
		})
	ui.Watch(module.FocusWithin, func(_, _ bool) {
		s.rescheduleBannerRotation(c)
	})
	headline, meta := s.newsHeadline()
	module.Children(func() {
		coverHovered := ui.NewSignal(false)
		cover := ui.ButtonBase().Key("official-news").Label("查看官方公告").Tooltip(s.newsTooltip()).
			Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0), style.Width(coverWidth), style.TextColor(paper), style.Overflow(style.Clip)).
			OnHover(func(in bool) { coverHovered.Set(in) })
		cover.Children(func() {
			s.bannerArtwork()
			ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0), ui.GradientFill(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: style.RGBA(8, 10, 16, .22), At: 0},
				{Color: style.Transparent, At: .28},
				{Color: style.RGBA(8, 10, 16, .34), At: .52},
				{Color: style.RGBA(8, 10, 16, .92), At: .88},
				{Color: style.RGBA(8, 10, 16, .96), At: 1},
			}})).PassThrough(true)
			ui.Box().Style(
				style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0),
				style.Background(func() style.Color {
					if coverHovered.Get() {
						return style.RGBA(255, 255, 255, .07)
					}
					return style.Transparent
				}),
			).PassThrough(true)
			ui.Row().Style(style.Position(style.Absolute), style.Left(12), style.Bottom(10), style.Right(12), style.Gap(7), style.Align(style.Center)).PassThrough(true).Children(func() {
				ui.Box().Style(style.Width(3), style.Height(14), style.Radius(1.5), style.Background(toneText), style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 8, Spread: 0, Color: toneText.Alpha(.75)})).PassThrough(true)
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).PassThrough(true).Children(func() {
					ui.Text(headline).Style(
						style.FontSize(13), style.FontWeight(600), style.SingleLine(true),
						style.TextColor(func() style.Color {
							if coverHovered.Get() {
								return toneText
							}
							return paper
						}),
					)
					if meta != "" {
						ui.Text(meta).Style(style.FontSize(10.5), style.TextColor(muted), style.SingleLine(true))
					}
				})
			})
		}).OnScroll(func(ev ui.ScrollEvent) bool {
			return s.stepNewsBanner(ev.DY)
		}).OnClick(func() {
			if s.Model.News == state.NewsPresent && s.Model.NewsBanners.Count > 0 {
				s.Dispatch(state.Event{Kind: state.OpenNewsBanner})
				return
			}
			if s.Model.News != state.NewsPresent || s.Model.NewsRows.Empty() {
				s.Dispatch(state.Event{Kind: state.NewsRequested})
			}
		})
		s.bannerSelector()
		// Luminous vertical optical seam separating the cover stage from the feed.
		ui.Box().Style(style.Position(style.Absolute), style.Left(coverWidth), style.Top(10), style.Bottom(10), style.Width(1), ui.GradientFill(ui.LinearGradient{
			Angle: 180,
			Stops: []ui.GradientStop{
				{Color: style.Transparent, At: 0},
				{Color: pureWhite.Alpha(.24), At: .26},
				{Color: toneText.Alpha(.28), At: .76},
				{Color: style.Transparent, At: 1},
			},
		})).PassThrough(true)

		s.newsReading(tab)
	})
}

func (s *Shell) newsReading(tab uint8) {
	sig := s.ensureSignals()
	toneText := s.toneText()
	ui.Column().Key("news-reading").Label("公告分类").Style(style.Position(style.Absolute), style.Left(coverWidth), style.Right(0), style.Top(0), style.Bottom(0), style.Padding(10, 14, 10, 14), style.Gap(3), ui.GradientFill(ui.LinearGradient{
		Angle: 90,
		Stops: []ui.GradientStop{
			{Color: style.RGBA(8, 11, 20, .30), At: 0},
			{Color: style.RGBA(8, 11, 20, .14), At: 1},
		},
	})).Children(func() {
		ui.Row().Style(style.Height(28), style.Gap(6), style.Align(style.Center)).Children(func() {
			// Segmented optical glass strip for announcement categories.
			ui.Row().Style(style.Height(26), style.Padding(2), style.Gap(2), style.Radius(13), style.Background(style.RGBA(255, 255, 255, .07)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .10)), style.Align(style.Center)).Children(func() {
				for index, label := range state.NewsCategories {
					index, label := uint8(index), label
					selected := s.Model.NewsTab == index
					attrs := []style.Attr{
						style.Height(22), style.Padding(0, 10), style.Radius(11),
						style.Justify(style.Center), style.Align(style.Center),
					}
					if selected {
						attrs = append(attrs, style.Background(style.RGBA(255, 255, 255, .18)), style.BorderWidth(1), style.BorderColor(pureWhite.Alpha(.20)), style.TextColor(paper))
					} else {
						hoverAttr := style.Of(style.Background(style.RGBA(255, 255, 255, .09)), style.TextColor(paper))
						attrs = append(attrs, style.Background(style.Transparent), style.TextColor(muted), style.Hover(hoverAttr), style.FocusVisible(hoverAttr))
					}
					b := ui.ButtonBase().Key(label).Label(label).Tooltip("切换公告分类").Style(attrs...).Role(ui.RoleTab).Checked(selected)
					b.Children(func() {
						ui.Text(label).Style(style.FontSize(11.5), style.FontWeight(600), style.SingleLine(true))
					}).OnClick(func() { s.Dispatch(state.Event{Kind: state.SelectNewsTab, Index: index}) })
				}
			})
			ui.Box().Style(style.Grow(1))
			if s.Model.NewsFromCache && !s.Model.NewsRefreshing {
				hoverAttr := style.Of(style.Background(style.RGBA(255, 255, 255, .13)), style.TextColor(paper))
				b := ui.ButtonBase().Key("news-cache-retry").Label("重新获取公告").Tooltip("当前显示离线缓存，点击重新获取公告").
					Style(style.Height(22), style.Padding(0, 7), style.Radius(11), style.TextColor(muted), style.Background(style.RGBA(255, 255, 255, .06)), style.Hover(hoverAttr))
				b.Children(func() { ui.Text("离线缓存").Style(style.FontSize(10.5), style.SingleLine(true)) }).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.NewsRequested})
				})
			} else if s.Model.NewsFromCache && s.Model.NewsRefreshing {
				ui.Text("刷新中…").Style(style.FontSize(10.5), style.TextColor(muted))
			} else {
				iconButton("news-collapse", "收起公告", "\uE70D", 24, func() {
					s.newsCollapsed = true
					sig.newsCollapsed.Set(true)
				})
			}
		})
		ui.Box().Style(style.Height(1))
		switch s.Model.News {
		case state.NewsUnavailable:
			b := ui.ButtonBase().Key("news-retry").Label("重新获取公告").Tooltip("再次读取官网公开公告").
				Style(
					style.Width(style.Fill), style.Height(28), style.Radius(9), style.Padding(0, 8), style.Gap(8),
					style.Align(style.Center), style.TextColor(paper), style.Background(style.Transparent),
					style.Hover(style.Background(style.RGBA(255, 255, 255, .09))),
				)
			b.Children(func() {
				ui.Box().Style(style.TextColor(warning)).Children(func() { glyph("\uE72C", 13) })
				ui.Text("重新获取公告").Style(style.Grow(1), style.FontSize(12))
			}).OnClick(func() { s.Dispatch(state.Event{Kind: state.NewsRequested}) })
		case state.NewsPending:
			ui.Row().Style(style.Height(28), style.Gap(8), style.Padding(0, 6), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(toneText))
				ui.Text(state.NewsLoadingDetail).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
			})
		default:
			rows := 0
			for item := uint8(0); item < 3; item++ {
				title, date, _, ok := s.Model.NewsRows.At(tab, item)
				if !ok {
					continue
				}
				rows++
				item := item
				rowHovered := ui.NewSignal(false)
				hoverAttr := style.Of(style.TextColor(paper), style.Background(style.RGBA(255, 255, 255, .10)))
				b := ui.ButtonBase().Key(fmt.Sprintf("news-%d", item)).Label(title).Tooltip("打开官方公告详情").
					Style(
						style.Width(style.Fill), style.Height(24), style.Radius(7), style.Padding(0, 6), style.Gap(8),
						style.Align(style.Center), style.TextColor(style.RGBA(245, 247, 250, .90)), style.Background(style.Transparent),
						style.Hover(hoverAttr), style.FocusVisible(hoverAttr),
					).OnHover(func(in bool) { rowHovered.Set(in) })
				b.Children(func() {
					ui.Box().Style(
						style.Width(4), style.Height(4), style.Radius(2),
						style.Background(func() style.Color {
							if item == 0 || rowHovered.Get() {
								return toneText
							}
							return style.RGBA(255, 255, 255, .24)
						}),
					).PassThrough(true)
					ui.Text(title).Style(style.Grow(1), style.MinWidth(0), style.FontSize(12.5), style.SingleLine(true))
					mono(date, 10.5).Style(style.TextColor(style.RGBA(210, 218, 232, .72)))
				}).OnClick(func() { s.Dispatch(state.Event{Kind: state.OpenOfficial, Index: item}) })
			}
			if rows == 0 {
				ui.Text("暂无内容").Style(style.FontSize(12), style.TextColor(style.RGBA(164, 168, 177, .72)), style.Padding(0, 8), style.Height(24), style.SingleLine(true))
			}
		}
	})
}

// newsHeadline is the cover's one story, or why there is none to show.
func (s *Shell) newsHeadline() (headline, meta string) {
	switch s.Model.News {
	case state.NewsUnavailable:
		return state.NewsFailedHeadline, state.NewsFailedDetail
	case state.NewsPending:
		return state.NewsLoadingHeadline, state.NewsLoadingDetail
	}
	title, _, _, ok := s.Model.NewsBanners.At(s.Model.NewsIndex)
	if !ok {
		if s.Model.NewsRows.Empty() {
			return state.NewsEmptyHeadline, state.NewsEmptyDetail
		}
		return "官方公告", ""
	}
	return title, ""
}

func (s *Shell) newsTooltip() string {
	switch s.Model.News {
	case state.NewsUnavailable:
		return "获取失败，点击重新获取官方公告"
	case state.NewsPending:
		return "正在读取官网公开公告"
	}
	return "查看官方公告"
}

func flowGlyph(f state.Flow) string {
	switch f {
	case state.Downloading:
		return "\uE769"
	case state.NotInstalled, state.UpdateAvailable:
		return "\uE896"
	case state.Failed:
		return "\uE72C"
	case state.Checking, state.Verifying, state.Launching:
		return "\uE895"
	case state.Running:
		return "\uE73E"
	}
	return "\uE768"
}

// primary is the demo-mode launch reactor pill: blown-glass jewel fill with
// Oddward × 《异环》's orbital medallion and curved liquid meniscus gleam.
func (s *Shell) primary(p state.Presentation) {
	c := ui.Current()
	tone := s.tone()
	fg := s.onTone()
	companion := accentCompanion(tone)
	attrs := []style.Attr{
		style.Width(actionWidth), style.Height(actionHeight), style.Radius(actionHeight / 2),
		style.TextColor(fg), style.Overflow(style.Clip), style.ZIndex(1),
	}
	if p.Enabled {
		hoverShadow := style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 40, Spread: -2, Color: tone.Alpha(.52)})
		attrs = append(attrs,
			style.Shadow(style.BoxShadow{X: 0, Y: 14, Blur: 33, Spread: -2, Color: tone.Alpha(.27)}),
			style.Hover(hoverShadow), style.FocusVisible(hoverShadow),
		)
		if s.motion() {
			attrs = append(attrs, ui.Animate(&ui.Transition{Shadow: true, Animation: ui.Animation{Duration: 200 * time.Millisecond}}))
		}
	}
	b := ui.ButtonBase().Key("primary").Label(p.Primary).Style(attrs...).Disabled(!p.Enabled).DimDisabled(false)
	if p.Detail != "" {
		b.Tooltip(p.Detail)
	} else if p.Status != "" {
		b.Tooltip(p.Status)
	}
	b.Draw(func(pt *ui.Painter, r ui.Rect) {
		fill, glow := tone, float32(.52)
		switch {
		case !p.Enabled:
			fill, glow = tone.Mix(style.Hex("#5E6370"), .55), 0
		case pt.Pressed():
			fill, glow = tone.Mix(ink, .14), .22
		case pt.Hovered():
			fill, glow = tone.Mix(pureWhite, .14), 1
		}
		paintJewelCapsule(pt, r, r.H/2, fill, companion, glow)
	})
	b.Children(func() {
		if s.motion() && p.Enabled {
			const cycle = 6 * time.Second
			const sweep = time.Duration(float64(cycle) * 0.22)
			start := c.Now()
			ui.Box().Key("sheen").Style(style.Width(style.Fill), style.Height(style.Fill)).PassThrough(true).Draw(func(pt *ui.Painter, r ui.Rect) {
				elapsed := pt.Now().Sub(start)
				if elapsed < 0 {
					elapsed = 0
				}
				rem := elapsed % cycle
				if rem >= sweep {
					pt.RepaintAfter(cycle - rem)
					return
				}
				t := float32(rem) / float32(sweep)
				x := r.X - 90 + (r.W+180)*t
				var band ui.Path
				band.MoveTo(x, r.Y).LineTo(x+46, r.Y).LineTo(x+16, r.Y+r.H).LineTo(x-30, r.Y+r.H).Close()
				pt.FillPath(&band, style.RGBA(255, 255, 255, .20))
				pt.AnimationFrame()
			})
		}
		discBg, discFg, ringCol := ink, tone, ink.Alpha(.58)
		if fg == pureWhite {
			discBg, discFg, ringCol = style.RGBA(0, 0, 0, .24), pureWhite, pureWhite.Alpha(.58)
		}
		ui.Row().Style(style.Position(style.Absolute), style.Left(9), style.Top(9), style.Width(40), style.Height(40), style.Radius(20), style.Background(discBg), style.Justify(style.Center), style.Align(style.Center), style.TextColor(discFg)).PassThrough(true).DrawOver(func(pt *ui.Painter, r ui.Rect) {
			paintAnomalyRingAccent(pt, r, ringCol, discFg)
		}).Children(func() {
			glyph(flowGlyph(s.Model.Flow), 16)
		})
		status := fg.Alpha(.76)
		if s.Model.Flow == state.Failed && fg == ink {
			status = style.Hex("#9E1030")
		}
		ui.Column().Style(style.Position(style.Absolute), style.Left(60), style.Right(20), style.Top(0), style.Bottom(0), style.Justify(style.Center)).PassThrough(true).Children(func() {
			if p.Status != "" {
				ui.Text(p.Status).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(status), style.SingleLine(true))
			}
			titleAttrs := []style.Attr{style.FontSize(17), style.FontWeight(700), style.LetterSpacing(0.8), style.SingleLine(true)}
			if fg == pureWhite {
				titleAttrs = append(titleAttrs, ui.TextShadow(0, 1, 6, style.RGBA(0, 0, 0, .35)))
			}
			ui.Text(p.Primary).Style(titleAttrs...)
		})
	}).OnClick(func() { s.Dispatch(state.Event{Kind: state.Primary}) })
}

// gameSettingsButton is the Prismatic Liquid Glass orb companion of the demo launch pill.
func (s *Shell) gameSettingsButton() {
	const label = "游戏设置"
	toneText := s.toneText()
	b := ui.ButtonBase().Key("game-settings-button").Label(label).Tooltip(label).Style(
		style.Position(style.Absolute), style.Right(dockRight), style.Bottom(homeBottom),
		style.Width(actionHeight), style.Height(actionHeight), style.Radius(actionHeight/2),
		style.Justify(style.Center), style.Align(style.Center), style.TextColor(paper),
		style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 30, Spread: -2, Color: style.RGBA(0, 0, 0, .32)}),
		style.FocusVisible(style.Of(style.BorderWidth(1), style.BorderColor(toneText))),
		style.Pressed(style.Opacity(.84)),
	).Disabled(!s.Model.NormalMode).
		Material(liquidGlass{Tint: style.RGBA(12, 16, 28, .26), Interactive: s.motion() && s.Model.NormalMode, Accent: toneText, OpaqueFill: style.Hex("#161922")})
	b.Children(func() {
		ui.Column().Style(style.Gap(gameSettingsLabelGap), style.Align(style.Center)).PassThrough(true).Children(func() {
			glyph("\uE713", gameSettingsIconSize)
			ui.Text(label).Style(style.FontSize(gameSettingsLabelSize), style.SingleLine(true))
		})
	}).OnClick(func() { s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.GameSettings}) })
}

func (s *Shell) demoNote() {
	if s.ManagedBackend != nil {
		s.quietButton("back-to-normal", "返回正常启动", false).Style(style.Height(24), style.Radius(12), style.Padding(0, 10)).OnClick(func() {
			s.Dispatch(state.Event{Kind: state.ManagedResume})
		})
	}
	ui.Row().Style(style.Gap(7), style.Padding(0, 10), style.Height(22), style.Radius(11), style.Align(style.Center), style.Background(style.RGBA(10, 12, 20, .50)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .14))).Children(func() {
		ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(warning))
		ui.Text("MOCK · 交互演示").Style(style.FontSize(10), style.TextColor(paper.Alpha(.86)))
		ui.Box().Style(style.Width(1), style.Height(8), style.Background(hairline))
		ui.Text("不操作游戏文件").Style(style.FontSize(10), style.TextColor(muted))
	})
}

func (s *Shell) footer() {
	if !s.Model.NormalMode && s.Model.Page != state.WishAnalysis {
		ui.Row().Key("home-note").Style(style.Position(style.Absolute), style.Left(homeLeft), style.Bottom(12), style.Height(22), style.Gap(8), style.Align(style.Center)).Children(func() {
			s.demoNote()
		})
	}
}
