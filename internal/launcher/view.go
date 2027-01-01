// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// 电台主题与公用控件的基础色。
var (
	stationDisabled = style.Hex("#161D29")
	stationSwitch   = style.Hex("#354153")
	stationDusk     = style.Hex("#8597D1")
	stationApricot  = style.Hex("#FFB381")
	stationRail     = style.Hex("#0D121B")
	albumBlue       = style.Hex("#515F84")
	albumGlow       = style.Hex("#9DA9D5")
	albumBase       = style.Hex("#1B2431")
	radioAccent     = style.Hex("#78E8C5")
	ink             = style.Hex("#0B0C10")
	pureWhite       = style.Hex("#FFFFFF")
	paper           = style.Hex("#F0EFE5")
	muted           = style.Hex("#9EA6B6")
	warning         = style.Hex("#FFC857")
	// The farther candidate stays distinguishable from any artwork tone;
	// their RGB separation also bounds the worst-case midpoint distance.
	wishWarningWarm = style.Hex("#FF9966")
	wishWarningCool = style.Hex("#66DDFF")
	// Pity bar stops: emerald while early, crimson past the pool's threshold.
	wishPityGreen = style.Hex("#1CE38A")
	wishPityRed   = style.Hex("#E04B3E")
	wishUpAccent  = style.Hex("#FF9B4A")
	hairline      = style.RGBA(255, 255, 255, .12)
	bezel         = style.Hex("#0F141E")

	homeTransferCancelFill  = style.RGBA(255, 255, 255, .08)
	homeTransferCancelHover = style.RGBA(255, 107, 107, .22)
	homeTransferCancelPress = style.RGBA(255, 107, 107, .32)
	homeTransferCancelText  = style.Hex("#FF9494")
	homeTransferNoteFill    = style.RGBA(255, 200, 87, .12)
	voicePackCardFill       = style.RGBA(255, 255, 255, .04)
	voicePackCardBorder     = style.RGBA(255, 255, 255, .09)

	// 单行标题按字框排版，避免系统字体的额外行距挤占正文。
	headingTrim = style.Of(style.TextBoxTrim(style.TrimBoth), style.TextBoxEdge(style.EdgeIdeographic))
)

const (
	cardHoverScale         float32 = 1.04
	railPageTravel         float32 = 20
	railPageRetreat        float32 = 8
	dialogLift             float32 = 14
	dialogSettle           float32 = 8
	dialogScale            float32 = .974
	dialogExitScale        float32 = .985
	submenuTravel          float32 = 18
	actionPressScale       float32 = .976
	iconPressScale         float32 = .90
	iconHoverScale         float32 = 1.06
	knobPressScale         float32 = .81
	sleeveTravel           float32 = 14
	sleeveTurn             float32 = 23
	launchPressScale       float32 = .98
	coverArtOpacity        float32 = .73
	coverArrivalDistance   float32 = 22
	tuningAngle                    = .21
	stationButtonRadius    float32 = 11
	stationPoolTabHeight   float32 = 44
	stationPoolTabWidth    float32 = 149
	stationPoolTabGap      float32 = 9
	stationCompactPath     float32 = 384
	stationCoverHeight     float32 = 168
	stationGameWidth       float32 = 944
	stationGameHeight      float32 = 604
	stationModalWidth      float32 = 510
	stationCoverDisc       float32 = 336
	stationCompactDisc     float32 = 228
	stationCompactWidth    float32 = 1190
	stationSettingGap      float32 = 24
	stationHeatmapHeight   float32 = 122
	stationActionWidth     float32 = 150
	albumDiscSize          float32 = 302
	stationInset           float32 = 42
	stationLeft            float32 = railWidth + stationInset
	stationTitleSize       float32 = 31
	stationHeaderRule      float32 = 104
	featureHeaderTop               = skyBarTop + captionPillHeight + 6
	featureHeaderHeight    float32 = 42
	featureHeaderRule              = featureHeaderTop + featureHeaderHeight + 8
	stationDialSize        float32 = 54
	stationHeroHeight      float32 = 252
	stationThumbHeight     float32 = 218
	stationTabHeight       float32 = 51
	stationLaunchWidth     float32 = 292
	stationDockBottom      float32 = 56
	stationHeadingTop      float32 = 31
	stationHeadingHeight   float32 = 58
	stationLaunchHeight    float32 = 76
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
	homeTransferTimeSize       float32 = 28
	homeTransferChartWidth     float32 = 76
	homeTransferChartHeight    float32 = 24
	homeDockPopupInset         float32 = 16
	homeDockPopupRadius        float32 = 20
	homeTransferWidth                  = stationLaunchWidth + stationLaunchHeight + homeDockCompanionGap
	homeTransferPaddingY       float32 = 14
	homeTransferRadius         float32 = 16
	homeTransferGap            float32 = 6
	homeTransferBarHeight      float32 = 4
	homeTransferCancelHeight   float32 = 24
	homeTransferCancelRadius   float32 = 12
	homeTransferSpeedSize      float32 = 17
	homeTransferTitleSize      float32 = 16
	homeTransferMetaSize       float32 = 13
	locateActionGap            float32 = 6
	locateActionTextSize       float32 = 12
	bezelWidth                 float32 = 0
	canvasRadius               float32 = 0
	cardRadius                 float32 = 18
	skyBarTop                  float32 = 14
	railWidth                  float32 = 76
	railTileHeight             float32 = 64
	brandMarkSize              float32 = 32
	contentLeft                float32 = railWidth + 32
	homeLeft                           = contentLeft
	newsWidth                  float32 = 480
	newsHeight                 float32 = 128
	coverWidth                 float32 = 200
	coverHeight                        = newsHeight
	homeBottom                 float32 = 72
	openingRadius              float32 = 158
	openingLabelRadius         float32 = 82
	openingMarkSize            float32 = 122
	openingTickCount                   = 96
	openingBarCount                    = 49
	noticeWidth                float32 = 410
	noticeTop                  float32 = 60
	noticeInset                float32 = 22
	noticePadding              float32 = 18
	noticeIconSize             float32 = 40
	noticeHeaderHeight         float32 = 80
	noticeRowHeight            float32 = 114
	noticeDiscSize             float32 = 160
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
	closeGameDialogWidth       float32 = 464
	closeGameDialogHeight      float32 = 284
	closeGameLabelSize         float32 = 17
	closeGameTimeSize          float32 = 12
	stationCloseGameLabelSize  float32 = 23
	stationCloseGameTimeSize   float32 = 14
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
	launcherSettingsTop        float32 = 120
	launcherSettingsInset      float32 = 32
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
	portraitDecodeEdge                 = 256
	wishIconDecodeEdge                 = 96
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
	checkinBodyTop             float32 = 144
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
	homePlayTimeHeight        float32 = 320
	homePlayTimeInset         float32 = 16
	homePlayTimePillHeight    float32 = 36
	homePlayTimeChartH        float32 = 46
	playTimeDialogWidth       float32 = 960
	playTimeDialogHeight      float32 = 638
	playTimeDialogRadius      float32 = 24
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
	if s.accentCache.valid && s.accentCache.accent == s.Accent && s.accentCache.follow == s.Model.AccentFollow && s.accentCache.classic == s.Model.Station.Classic {
		return
	}
	tone := radioAccent
	if s.Model.AccentFollow || s.Model.Station.Classic {
		tone = defaultAccent
	}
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
	s.accentCache.classic = s.Model.Station.Classic
	s.accentCache.tone = tone
	s.accentCache.onTone = accentForeground(tone)
	s.accentCache.toneText = toneText
	s.accentCache.companion = accentCompanion(tone)
	s.accentCache.warning = warning
}

// 强调色来自电台主题、经典黄色或版本主视觉。
func (s *Shell) tone() style.Color {
	s.ensureAccentCache()
	return s.accentCache.tone
}

// onTone returns crisp dark ink or pure white over a tone-filled control.
func (s *Shell) onTone() style.Color {
	s.ensureAccentCache()
	return s.accentCache.onTone
}

// 用于深色背景上的强调文字、链接和指示器。
func (s *Shell) toneText() style.Color {
	s.ensureAccentCache()
	return s.accentCache.toneText
}

// 复用当前强调色的辅助色。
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
	// 首次进入电台主页时，封面和侧栏已完全覆盖舞台。保留视频挂载，
	// 从第一次离开主页起正常绘制底层，使后续进退场仍可透出背景。
	initialHome := true
	canvas("stage").PassThrough(true).Style(style.Opacity(func() float32 {
		_ = sig.stage.Get()
		if sig.page.Get() != state.Home {
			initialHome = false
		}
		if initialHome && s.radioHome() {
			return 0
		}
		return 1
	})).Children(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), ui.GradientFill(ui.LinearGradient{From: style.Hex("#1B202C"), To: style.Hex("#0F141E"), Angle: 145}))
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
			s.mountBackgroundLoop(player)
			ui.Video(player).Fit(ui.Cover).Label(Localize("背景视频")).Style(
				style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
				style.Opacity(func() float32 {
					_ = sig.stage.Get()
					if !s.backgroundVisible() || !s.Model.AnimateBackground() {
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
			ui.Video(next).Fit(ui.Cover).Label(Localize("背景视频（预载）")).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Opacity(0))
		})
		ui.Dynamic(func() {
			_ = sig.stage.Get()
			if b := s.Model.Station.Brightness; b >= 20 && b < 100 {
				canvas("brightness").Style(style.Background(ink.Alpha(1 - float32(b)/100))).PassThrough(true)
			}
		})
		// 压暗边缘以保证控件和标识的可读性。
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
		if s.radioHome() {
			s.stationCover()
		} else {
			s.hero()
		}
	})
	ui.Dynamic(func() {
		_ = sig.news.Get()
		_ = sig.newsCollapsed.Get()
		_ = c.Size().Get()
		if !s.Model.Station.HideNews {
			s.newsCard()
		}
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
func (s *Shell) iconButton(key, label, icon string, size float32, fn func()) ui.Element {
	hoverAttr := style.Of(style.Background(style.RGBA(255, 255, 255, .12)), style.TextColor(paper))
	pressAttr := style.Of(style.Background(style.RGBA(255, 255, 255, .20)), style.TextColor(paper))
	b := ui.ButtonBase().Key(key).Label(label).Tooltip(label).Style(
		style.Width(size), style.Height(size), style.Radius(size/2),
		style.Justify(style.Center), style.Align(style.Center),
		style.Background(style.Transparent), style.TextColor(muted),
		style.Hover(hoverAttr), style.FocusVisible(hoverAttr), style.Pressed(pressAttr),
	)
	b.Style(s.colorTransition())
	s.buttonGlyph(b, icon, 15)
	b.OnClick(fn)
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
			ui.Box().Style(style.Width(36), style.Height(36), style.Radius(18), style.Background(bezel.Alpha(.82))).Children(func() {
				s.iconButton("notices", Localize("通知中心"), "\uEA8F", 36, func() {
					s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.NotificationCenter})
				})
				if s.Model.Station.Unread() {
					ui.Box().Style(style.Position(style.Absolute), style.Right(3), style.Top(3), style.Width(7), style.Height(7), style.Radius(4), style.Background(s.tone())).PassThrough(true)
				}
			})
		})
		// 窗口控制区。
		ui.Row().Key("window-controls-pill").Style(style.Height(captionPillHeight), style.Padding(4, 5), style.Gap(3), style.Align(style.Center), style.Radius(stationButtonRadius), style.Background(albumBase)).
			Children(func() {
				for _, item := range []struct {
					key, label, icon string
					fn               func()
				}{
					{"minimize", Localize("最小化"), "\uE921", s.Minimize},
					{"maximize", Localize("最大化或还原"), "\uE922", s.Maximize},
					{"close", Localize("关闭窗口"), "\uE8BB", func() {
						if s.RequestClose != nil {
							s.RequestClose()
							return
						}
						s.Dispatch(state.Event{Kind: state.RequestQuit})
					}},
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
					b.Style(s.colorTransition()).Children(func() { glyph(item.icon, 12) }).OnClick(func() {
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
		containedArtwork("official-logo", Localize("异环官方标志"), s.Logo, ui.Rect{X: homeLeft, Y: 74, W: 120, H: 78})
	} else {
		ui.Text(Localize("异环")).Style(style.Position(style.Absolute), style.Left(homeLeft), style.Top(80), style.FontSize(22), style.FontWeight(700), headingTrim, style.TextColor(paper), ui.TextShadow(0, 2, 12, style.RGBA(0, 0, 0, .48))).PassThrough(true)
	}
	if s.Slogan != nil {
		available := min(sloganHeight, dockTop(height)-32-sloganTop)
		containedArtwork("campaign", Localize("异环官网活动标语"), s.Slogan, ui.Rect{X: homeLeft, Y: sloganTop, W: sloganWidth, H: available})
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
func (s *Shell) locateActionBounds(width, height float32) ui.Rect {
	if s.radioHome() {
		return ui.Rect{X: width - dockRight - stationLaunchHeight - homeDockCompanionGap - stationLaunchWidth, Y: height - stationDockBottom + locateActionGap, W: stationLaunchWidth, H: downloadStatusHeight}
	}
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
	r := s.locateActionBounds(sz.Width, sz.Height)
	toneText := s.toneText()
	ui.Row().Key("locate-existing-row").Style(style.Position(style.Absolute), style.Left(r.X), style.Top(r.Y), style.Width(r.W), style.Height(r.H), style.Justify(style.End), style.Align(style.Center)).Children(func() {
		ui.Text(Localize("已下载游戏？点击")).Style(style.FontSize(locateActionTextSize), style.TextColor(paper), ui.TextShadow(0, 1, 6, style.RGBA(0, 0, 0, .65)), style.SingleLine(true)).PassThrough(true)
		label := Localize("定位游戏")
		b := ui.ButtonBase().Style(s.buttonMotion()).Key("locate-existing").Label(label).Style(style.Height(downloadStatusHeight), style.Justify(style.Center), style.Align(style.Center))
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
	if s.radioHome() {
		return min(680, width-homeLeft-dockRight-stationLaunchWidth-stationLaunchHeight-50)
	}
	return max(min(newsWidth, width-homeLeft-dockRight-dockWidth-44), 360)
}

var (
	newsDiscTransition      = &ui.Transition{Pose: true, Animation: ui.Animation{Duration: pageEnterDuration, Ease: pageEaseOut}}
	primaryShadowTransition = &ui.Transition{Shadow: true, Animation: ui.Animation{Duration: 200 * time.Millisecond}}
)

// 左下角的公告卡可折叠。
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
		pill := ui.Row().Key("news-module").Label(Localize("官方公告")).Style(style.Position(style.Absolute), style.Left(homeLeft), style.Bottom(homeBottom), style.Height(48), style.Width(256), style.Padding(0, 8, 0, 12), style.Gap(10), style.Align(style.Center), style.Radius(24), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 14, Blur: 34, Spread: -2, Color: style.RGBA(0, 0, 0, .34)})).Style(style.Background(albumBase))

		pill.Children(func() {
			ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(toneText), style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 8, Spread: 0, Color: toneText.Alpha(.80)})).PassThrough(true)
			openBtn := ui.ButtonBase().Key("official-news").Label(Localize("查看官方公告")).Tooltip(headline).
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
			s.iconButton("news-expand", Localize("展开公告"), "\uE70E", 30, func() {
				s.newsCollapsed = false
				sig.newsCollapsed.Set(false)
			}).Style(style.TextColor(paper))
		})
		return
	}
	width := s.dispatchWidth()
	module := ui.Box().Key("news-module").Label(Localize("官方公告"))
	if s.radioHome() {
		module.Style(style.Position(style.Absolute), style.Left(homeLeft+10), style.Bottom(stationDockBottom), style.Width(width-10), style.Height(newsHeight))
	} else {
		module.Style(style.Position(style.Absolute), style.Left(homeLeft), style.Bottom(homeBottom), style.Width(width), style.Height(newsHeight), style.Radius(22), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 40, Spread: -2, Color: style.RGBA(0, 0, 0, .36)})).Style(style.Background(albumBase))
	}
	module.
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
		if s.radioHome() {
			disc := cityDisc(123, -3, 135, toneText)
			if s.motion() {
				disc.Style(style.Dynamic(func() style.Attr {
					if coverHovered.Get() {
						return style.Of(style.X(sleeveTravel), style.Rotate(sleeveTurn))
					}
					return style.Attr{}
				}), ui.Animate(newsDiscTransition))
			}
		}
		cover := ui.ButtonBase().Key("official-news").Label(Localize("查看官方公告")).Tooltip(s.newsTooltip()).
			Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0), style.Width(coverWidth), style.TextColor(paper), style.Overflow(style.Clip)).
			OnHover(func(in bool) { coverHovered.Set(in) })
		if s.radioHome() {

			cover.Style(style.Rotate(-5), style.Background(s.tone()), style.Radius(4))
		}
		cover.Children(func() {
			if s.radioHome() {
				ui.Box().Style(style.Position(style.Absolute), style.Left(6), style.Top(6), style.Right(6), style.Bottom(28), style.Overflow(style.Clip)).Children(s.bannerArtwork)
				mono("ODDWARD", 12).Style(style.Position(style.Absolute), style.Left(10), style.Bottom(6), style.TextColor(s.onTone()), style.FontWeight(800))
				ui.Row().Style(style.Position(style.Absolute), style.Right(10), style.Bottom(6), style.Gap(10), style.TextColor(s.onTone())).PassThrough(true).Children(func() {
					glyph("\uE8A5", 16)
					glyph("disc", 15)
				})
				return
			}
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
		if s.radioHome() && width < 600 && s.Model.NewsBanners.Count > 1 {
			ui.Row().Style(style.Position(style.Absolute), style.Left(coverWidth-65), style.Bottom(4), style.Background(bezel), style.Radius(14)).Children(s.newsArrows)
		}
		if s.radioHome() {
			s.newsReading(tab)
			return
		}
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

func (s *Shell) newsArrows() {
	count := min(s.Model.NewsBanners.Count, uint8(8))
	if count < 2 {
		return
	}
	selectBanner := func(step uint8) {
		s.Dispatch(state.Event{Kind: state.SelectNewsStory, Index: (s.Model.NewsIndex + step) % count})
	}
	s.iconButton("news-previous", Localize("上一张公告"), "\uE72B", 26, func() { selectBanner(count - 1) })
	s.iconButton("news-next", Localize("下一张公告"), "\uE76C", 26, func() { selectBanner(1) })
}

func (s *Shell) newsReading(tab uint8) {
	compact := s.dispatchWidth() < 600
	sig := s.ensureSignals()
	toneText := s.toneText()
	offset := coverWidth
	if s.radioHome() {
		offset += 60
		if compact {
			offset -= 14
		}
	}
	reading := ui.Column().Key("news-reading").Label(Localize("公告分类")).Style(style.Position(style.Absolute), style.Left(offset), style.Right(0), style.Top(0), style.Bottom(0), style.Padding(10, 14, 10, 14), style.Gap(3))
	if s.radioHome() {
		reading.Style(style.Padding(4, 6, 0, 16), style.Gap(4))
	} else {
		reading.Style(ui.GradientFill(ui.LinearGradient{
			Angle: 90,
			Stops: []ui.GradientStop{
				{Color: style.RGBA(8, 11, 20, .30), At: 0},
				{Color: style.RGBA(8, 11, 20, .14), At: 1},
			},
		}))
	}
	reading.Children(func() {
		ui.Row().Style(style.Height(28), style.Gap(6), style.Align(style.Center)).Children(func() {
			if s.radioHome() && !compact {
				ui.Box().Style(style.TextColor(toneText)).Children(func() { glyph("radio", 21) })
			}
			tabs := ui.Row().Style(style.Height(26), style.Align(style.Center))
			if s.radioHome() {
				tabs.Style(style.Gap(12))
			} else {
				tabs.Style(style.Padding(2), style.Gap(2), style.Radius(13), style.Background(style.RGBA(255, 255, 255, .07)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .10)))
			}
			tabs.Children(func() {
				for index, label := range state.NewsCategories {
					index, label := uint8(index), Localize(label)
					selected := s.Model.NewsTab == index
					attrs := []style.Attr{
						style.Height(22), style.Padding(0, 10), style.Radius(11),
						style.Justify(style.Center), style.Align(style.Center),
					}
					if compact {
						attrs = append(attrs, style.Padding(0, 4))
					}
					if s.radioHome() && selected {
						attrs = append(attrs, style.Background(style.Transparent), style.Radius(0), style.TextColor(toneText), style.FocusVisible(style.Background(hairline)))
					} else if selected {
						attrs = append(attrs, style.Background(style.RGBA(255, 255, 255, .18)), style.BorderWidth(1), style.BorderColor(pureWhite.Alpha(.20)), style.TextColor(paper))
					} else {
						hoverAttr := style.Of(style.Background(style.RGBA(255, 255, 255, .09)), style.TextColor(paper))
						attrs = append(attrs, style.Background(style.Transparent), style.TextColor(muted), style.Hover(hoverAttr), style.FocusVisible(hoverAttr))
					}
					b := ui.ButtonBase().Key(label).Label(label).Tooltip(Localize("切换公告分类")).Style(attrs...).Role(ui.RoleTab).Checked(selected)
					b.Children(func() {
						size := float32(11.5)
						if s.radioHome() {
							size = 15
							if compact {
								size = 12
							}
						}
						ui.Text(label).Style(style.FontSize(size), style.FontWeight(600), style.SingleLine(true))
						if selected && s.radioHome() {
							ui.Box().PassThrough(true).Style(style.Position(style.Absolute), style.Left(8), style.Right(8), style.Bottom(-3), style.Height(2), style.Background(toneText))
						}
					}).OnClick(func() { s.Dispatch(state.Event{Kind: state.SelectNewsTab, Index: index}) })
				}
			})
			ui.Box().Style(style.Grow(1))
			if s.radioHome() && !compact {
				s.newsArrows()
			}
			if s.Model.NewsFromCache && !s.Model.NewsRefreshing {
				hoverAttr := style.Of(style.Background(style.RGBA(255, 255, 255, .13)), style.TextColor(paper))
				b := ui.ButtonBase().Style(s.buttonMotion()).Key("news-cache-retry").Label(Localize("重新获取公告")).Tooltip(Localize("当前显示离线缓存，点击重新获取公告")).
					Style(style.Height(22), style.Padding(0, 7), style.Radius(11), style.TextColor(muted), style.Background(style.RGBA(255, 255, 255, .06)), style.Hover(hoverAttr))
				b.Children(func() { ui.Text(Localize("离线缓存")).Style(style.FontSize(10.5), style.SingleLine(true)) }).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.NewsRequested})
				})
			} else if s.Model.NewsFromCache && s.Model.NewsRefreshing {
				ui.Text(Localize("刷新中…")).Style(style.FontSize(10.5), style.TextColor(muted))
			} else {
				s.iconButton("news-collapse", Localize("收起公告"), "\uE70D", 24, func() {
					s.newsCollapsed = true
					sig.newsCollapsed.Set(true)
				})
			}
		})
		ui.Box().Style(style.Height(1))
		switch s.Model.News {
		case state.NewsUnavailable:
			b := ui.ButtonBase().Style(s.buttonMotion()).Key("news-retry").Label(Localize("重新获取公告")).Tooltip(Localize("再次读取官网公开公告")).
				Style(
					style.Width(style.Fill), style.Height(28), style.Radius(9), style.Padding(0, 8), style.Gap(8),
					style.Align(style.Center), style.TextColor(paper), style.Background(style.Transparent),
					style.Hover(style.Background(style.RGBA(255, 255, 255, .09))),
				)
			b.Children(func() {
				ui.Box().Style(style.TextColor(warning)).Children(func() { glyph("\uE72C", 13) })
				ui.Text(Localize("重新获取公告")).Style(style.Grow(1), style.FontSize(12))
			}).OnClick(func() { s.Dispatch(state.Event{Kind: state.NewsRequested}) })
		case state.NewsPending:
			ui.Row().Style(style.Height(28), style.Gap(8), style.Padding(0, 6), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(toneText))
				ui.Text(Localize(state.NewsLoadingDetail)).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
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
				b := ui.ButtonBase().Style(s.colorTransition()).Key(fmt.Sprintf("news-%d", item)).Label(title).Tooltip(Localize("打开官方公告详情")).
					Style(
						style.Width(style.Fill), style.Height(24), style.Radius(7), style.Padding(0, 6), style.Gap(8),
						style.Align(style.Center), style.TextColor(style.RGBA(245, 247, 250, .90)), style.Background(style.Transparent),
						style.Hover(hoverAttr), style.FocusVisible(hoverAttr),
					).OnHover(func(in bool) { rowHovered.Set(in) })
				titleSize, dateSize := float32(13.5), float32(10.5)
				if s.radioHome() && !compact {
					b.Style(style.Height(28))
					titleSize, dateSize = 15, 13
				}
				b.Children(func() {
					if !s.radioHome() {
						ui.Box().Style(
							style.Width(4), style.Height(4), style.Radius(2),
							style.Background(func() style.Color {
								if item == 0 || rowHovered.Get() {
									return toneText
								}
								return style.RGBA(255, 255, 255, .24)
							}),
						).PassThrough(true)
					}
					ui.Text(title).Style(style.Grow(1), style.MinWidth(0), style.FontSize(titleSize), style.FontWeight(550), style.SingleLine(true))
					mono(date, dateSize).Style(style.TextColor(style.RGBA(210, 218, 232, .72)))
				}).OnClick(func() { s.Dispatch(state.Event{Kind: state.OpenOfficial, Index: item}) })
			}
			if rows == 0 {
				ui.Text(Localize("暂无内容")).Style(style.FontSize(12), style.TextColor(style.RGBA(164, 168, 177, .72)), style.Padding(0, 8), style.Height(24), style.SingleLine(true))
			}
		}
	})
}

// newsHeadline is the cover's one story, or why there is none to show.
func (s *Shell) newsHeadline() (headline, meta string) {
	switch s.Model.News {
	case state.NewsUnavailable:
		return Localize(state.NewsFailedHeadline), Localize(state.NewsFailedDetail)
	case state.NewsPending:
		return Localize(state.NewsLoadingHeadline), Localize(state.NewsLoadingDetail)
	}
	title, _, _, ok := s.Model.NewsBanners.At(s.Model.NewsIndex)
	if !ok {
		if s.Model.NewsRows.Empty() {
			return Localize(state.NewsEmptyHeadline), Localize(state.NewsEmptyDetail)
		}
		return Localize("官方公告"), ""
	}
	return title, ""
}

func (s *Shell) newsTooltip() string {
	switch s.Model.News {
	case state.NewsUnavailable:
		return Localize("获取失败，点击重新获取官方公告")
	case state.NewsPending:
		return Localize("正在读取官网公开公告")
	}
	return Localize("查看官方公告")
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

// 演示模式的主操作使用当前强调色。
func (s *Shell) primary(p state.Presentation) {
	c := ui.Current()
	tone := s.tone()
	fg := s.onTone()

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
			attrs = append(attrs, ui.Animate(primaryShadowTransition))
		}
	}
	b := ui.ButtonBase().Key("primary").Label(Localize(p.Primary)).Style(attrs...).Disabled(!p.Enabled).DimDisabled(false)
	if p.Detail != "" {
		b.Tooltip(versionDetail(p.Detail, p.DetailVersion))
	} else if p.Status != "" {
		b.Tooltip(Localize(p.Status))
	}
	b.Draw(func(pt *ui.Painter, r ui.Rect) {
		fill := tone
		switch {
		case !p.Enabled:
			fill = tone.Mix(style.Hex("#5E6370"), .55)
		case pt.Pressed():
			fill = tone.Mix(ink, .14)
		case pt.Hovered():
			fill = tone.Mix(pureWhite, .14)
		}
		pt.Fill(r, fill, r.H/2)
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
				// 扫光完全处于裁剪区外时，等到它进入按钮再请求绘制。
				if x+46 < r.X-1 {
					pt.RepaintAfter(time.Duration(float64(sweep) * float64((r.X-47-x)/(r.W+180))))
					return
				}
				if x-30 > r.X+r.W+1 {
					pt.RepaintAfter(cycle - rem)
					return
				}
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
				ui.Text(Localize(p.Status)).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(status), style.SingleLine(true))
			}
			titleAttrs := []style.Attr{style.FontSize(17), style.FontWeight(700), style.LetterSpacing(0.8), style.SingleLine(true)}
			if fg == pureWhite {
				titleAttrs = append(titleAttrs, ui.TextShadow(0, 1, 6, style.RGBA(0, 0, 0, .35)))
			}
			ui.Text(Localize(p.Primary)).Style(titleAttrs...)
		})
	}).OnClick(func() { s.Dispatch(state.Event{Kind: state.Primary}) })
}

// 演示模式的游戏设置入口。
func (s *Shell) gameSettingsButton() {
	label := Localize("游戏设置")
	toneText := s.toneText()
	b := ui.ButtonBase().Key("game-settings-button").Label(label).Tooltip(label).Style(
		style.Position(style.Absolute), style.Right(dockRight), style.Bottom(homeBottom),
		style.Width(actionHeight), style.Height(actionHeight), style.Radius(actionHeight/2),
		style.Justify(style.Center), style.Align(style.Center), style.TextColor(paper),
		style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 30, Spread: -2, Color: style.RGBA(0, 0, 0, .32)}),
		style.FocusVisible(style.Of(style.BorderWidth(1), style.BorderColor(toneText))),
		style.Pressed(style.Opacity(.84)),
	).Disabled(!s.Model.NormalMode).
		Style(style.Background(albumBase))
	b.Children(func() {
		ui.Column().Style(style.Gap(gameSettingsLabelGap), style.Align(style.Center)).PassThrough(true).Children(func() {
			glyph("\uE713", gameSettingsIconSize)
			ui.Text(label).Style(style.FontSize(gameSettingsLabelSize), style.SingleLine(true))
		})
	}).OnClick(func() { s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.GameSettings}) })
}

func (s *Shell) demoNote() {
	if s.ManagedBackend != nil {
		s.quietButton("back-to-normal", Localize("返回正常启动"), false).Style(style.Height(24), style.Radius(12), style.Padding(0, 10)).OnClick(func() {
			s.Dispatch(state.Event{Kind: state.ManagedResume})
		})
	}
	ui.Row().Style(style.Gap(7), style.Padding(0, 10), style.Height(22), style.Radius(11), style.Align(style.Center), style.Background(style.RGBA(10, 12, 20, .50)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .14))).Children(func() {
		ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(warning))
		ui.Text(Localize("MOCK · 交互演示")).Style(style.FontSize(10), style.TextColor(paper.Alpha(.86)))
		ui.Box().Style(style.Width(1), style.Height(8), style.Background(hairline))
		ui.Text(Localize("不操作游戏文件")).Style(style.FontSize(10), style.TextColor(muted))
	})
}

func (s *Shell) footer() {
	if !s.Model.NormalMode && s.Model.Page != state.WishAnalysis {
		ui.Row().Key("home-note").Style(style.Position(style.Absolute), style.Left(homeLeft), style.Bottom(12), style.Height(22), style.Gap(8), style.Align(style.Center)).Children(func() {
			s.demoNote()
		})
	}
}
