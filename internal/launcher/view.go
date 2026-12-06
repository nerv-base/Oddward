// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// "Liquid Spatial": the version's key art and video fill the window edge-to-edge
// without a solid black bezel. Controls float as translucent Liquid Glass islands
// whose edges refract the living artwork underneath, while one art-derived tone
// lights the primary launch action and quiet micro-accents.
var (
	ink       = ui.Hex("#0B0C10")
	pureWhite = ui.Hex("#FFFFFF")
	paper     = ui.Hex("#F5F7FA")
	muted     = ui.Hex("#9EA6B6")
	warning   = ui.Hex("#FFC857")
	// The farther candidate stays distinguishable from any artwork tone;
	// their RGB separation also bounds the worst-case midpoint distance.
	wishWarningWarm = ui.Hex("#FF9966")
	wishWarningCool = ui.Hex("#66DDFF")
	// Pity bar stops: emerald while early, crimson past the pool's threshold.
	wishPityGreen           = ui.Hex("#1CE38A")
	wishPityRed             = ui.Hex("#E04B3E")
	wishUpAccent            = ui.Hex("#FF9B4A")
	hairline                = ui.RGBA(255, 255, 255, .12)
	bezel                   = ui.Hex("#0B0D13")
	homeTransferTint        = ui.RGBA(12, 14, 22, .56)
	homeTransferCancelFill  = ui.RGBA(255, 255, 255, .08)
	homeTransferCancelHover = ui.RGBA(255, 107, 107, .22)
	homeTransferCancelPress = ui.RGBA(255, 107, 107, .32)
	homeTransferCancelText  = ui.Hex("#FF9494")
	homeTransferNoteFill    = ui.RGBA(255, 200, 87, .12)
)

const (
	downloadInputHeight       float32 = 36
	downloadGap               float32 = 10
	downloadTitleSize         float32 = 20
	downloadBodySize          float32 = 14
	downloadCaptionSize       float32 = 12
	downloadButtonHeight      float32 = 36
	downloadMeterHeight       float32 = 4
	downloadStatusHeight      float32 = 24
	homeDownloadGap           float32 = 8
	homeDockHeight            float32 = 56
	homeDockPrimaryWidth      float32 = 198
	homeDockCompanionGap      float32 = 10
	homeDockWidth                     = homeDockPrimaryWidth + homeDockCompanionGap + homeDockHeight
	homePreloadChipWidth      float32 = 126
	homePreloadChipGap        float32 = 8
	homeDockBadgeSize         float32 = 36
	homeDockPopupInset        float32 = 16
	homeDockPopupRadius       float32 = 20
	homeTransferWidth         float32 = 264
	homeTransferPaddingY      float32 = 14
	homeTransferGap           float32 = 10
	homeTransferDotSize       float32 = 7
	homeTransferBarHeight     float32 = 4
	homeTransferCancelHeight  float32 = 24
	homeTransferCancelRadius  float32 = 12
	homeTransferSpeedSize     float32 = 17
	homeTransferTitleSize     float32 = 13
	homeTransferMetaSize      float32 = 11
	locateActionGap           float32 = 6
	locateActionTextSize      float32 = 12
	bezelWidth                float32 = 0
	canvasRadius              float32 = 0
	cardRadius                float32 = 18
	contentLeft               float32 = 32
	homeLeft                          = contentLeft
	newsWidth                 float32 = 480
	newsHeight                float32 = 128
	coverWidth                float32 = 200
	coverHeight                       = newsHeight
	homeBottom                float32 = 72
	sheetInset                float32 = 16
	sheetEnterDistance        float32 = 14
	sheetRadius               float32 = 24
	sheetGap                  float32 = 14
	sheetWidth                float32 = 420
	locateGameDialogWidth     float32 = 548
	locateGameDialogHeight    float32 = 520
	gameSettingsWidthRatio    float32 = 2.0 / 3.0
	gameSettingsHeightRatio   float32 = .72
	gameSettingsNavWidth      float32 = 148
	gameSettingsTabHeight     float32 = 40
	gameSettingsTabRadius     float32 = 10
	gameSettingsTabGap        float32 = 6
	gameSettingsTabInset      float32 = 12
	gameSettingsTabMark       float32 = 3
	gameSettingsPaneGap       float32 = 18
	gameSettingsHeadingSize   float32 = 16
	launcherSettingsTop       float32 = 78
	launcherSettingsInset     float32 = 32
	launcherSettingsTitleSize float32 = 26
	launcherSettingsNavWidth  float32 = 224
	launcherSettingsTabHeight float32 = 42
	launcherSettingsGap       float32 = 16
	launcherSettingsBodyWidth float32 = 700
	launcherSettingsColumnGap float32 = 28
	launcherSettingsMarkSize  float32 = 48
	dockRight                 float32 = 32
	actionWidth               float32 = 244
	actionHeight              float32 = 58
	menuGap                   float32 = 10
	gameSettingsIconSize      float32 = 17
	gameSettingsLabelSize     float32 = 10
	gameSettingsLabelGap      float32 = 3
	dockWidth                         = actionWidth + menuGap + actionHeight
	deckHeight                float32 = 96
	deckGap                   float32 = 10
	captionSize               float32 = 32
	captionPillHeight         float32 = 42
	sloganTop                 float32 = 166
	sloganWidth               float32 = 440
	sloganHeight              float32 = 196
	wishInset                 float32 = 32
	wishHeaderTop             float32 = 74
	wishCardsTop              float32 = 170
	wishImportReportHeight    float32 = 24
	wishLinkNoteHeight        float32 = 26
	wishCardMinWidth          float32 = 290
	wishCardGap               float32 = 16
	wishCardRadius            float32 = 18
	wishCardPaddingX          float32 = 16
	wishCardPaddingY          float32 = 14
	wishRowHeight             float32 = 30
	wishRowGap                float32 = 3
	wishIconSize              float32 = 26
	wishNarrowCardH           float32 = 440
	wishBottomInset           float32 = 28
	wishRecordBarInsetTop     float32 = 2
	wishRecordBarInsetBottom  float32 = 2
	wishRecordBarRadius       float32 = 6
	wishRecordBarOpacity      float32 = .30
	wishOpaqueBarMix          float32 = .72
	wishRecordPityWidth       float32 = 64
	wishPoolHeaderHeight      float32 = 24
	wishPoolMetaHeight        float32 = 16
	wishPoolStatRowHeight     float32 = 18
	wishPoolSectionHeight     float32 = 24
	wishMonospace                     = "Consolas"
	wishIconCacheSize                 = 128
	wishIconDecodeEdge                = 96
	wishTextFootnote          float32 = 11
	wishTextIndex             float32 = 11
	wishTextCaption           float32 = 12
	wishTextBody              float32 = 13
	wishTextNumber            float32 = 13
	wishTextHelp              float32 = 14
	wishTextPool              float32 = 16
	wishTextIcon              float32 = 14
	wishTextDialog            float32 = 22
	wishTextTitle             float32 = 28
	wishSpaceXXS              float32 = 4
	wishSpaceXS               float32 = 5
	wishSpaceSM               float32 = 6
	wishSpaceMD               float32 = 8
	wishSpaceLG               float32 = 10
	wishSpaceXL               float32 = 12
	wishSpaceXXL              float32 = 16
	wishSpaceHero             float32 = 18
	wishHairlineWidth         float32 = 1
	wishHeaderHeight          float32 = 42
	wishActionsHeight         float32 = 38
	wishNarrowHeaderExtra     float32 = 46
	wishSourceDotSize         float32 = 6
	wishEmptyPadding          float32 = 28
	wishRecordsMinHeight      float32 = 80
	wishIconRadius            float32 = 6
	wishIconInitialLeft       float32 = 8
	wishIconInitialTop        float32 = 3
	wishIconCornerRight       float32 = 3
	wishIconCornerBottom      float32 = 2
	wishConfirmWidth          float32 = 440
	wishConfirmOffsetY        float32 = 130
	wishConfirmPadding        float32 = 26
	wishBloomSize             float32 = 720
	wishBloomRight            float32 = -200
	wishBloomBottom           float32 = -260
	wishHighlightOpacity      float32 = .14
	wishBackdropOpacity       float32 = .68
	wishOpaqueHighlightMix    float32 = .82
	wishBodyLineHeight        float32 = 1.6
	wishSnapshotRadius        float32 = 12
	checkinInset              float32 = 32
	checkinBottomInset        float32 = 28
	checkinHeaderTop          float32 = 74
	checkinBodyTop            float32 = 154
	checkinBodyGap            float32 = 16
	checkinCardPadding        float32 = 20
	checkinCardRadius         float32 = 20
	checkinCardGap            float32 = 16
	checkinStatusGap          float32 = 10
	checkinTaskHeight         float32 = 178
	checkinStatusMin          float32 = 230
	checkinRowHeight          float32 = 26
	checkinChipHeight         float32 = 24
	checkinChipRadius         float32 = 12
	checkinChipPadding        float32 = 10
	checkinMeterHeight        float32 = 6
	checkinMeterRadius        float32 = 3
	checkinSourceDotSize      float32 = 6
	checkinStatGap            float32 = 14
	checkinTextIndex          float32 = 12
	checkinTextCaption        float32 = 12
	checkinTextBody           float32 = 13
	checkinTextHelp           float32 = 15
	checkinTextValue          float32 = 22
	checkinTextTitle          float32 = 28
	checkinSpaceXXS           float32 = 4
	checkinSpaceXS            float32 = 6
	checkinSpaceSM            float32 = 8
	checkinSpaceMD            float32 = 12
	checkinSpaceLG            float32 = 18
	checkinSpaceXL            float32 = 24
	checkinHairlineWidth      float32 = 1
	checkinStatusOpacity      float32 = .24
	// Hethereau Gallery page layout constants.
	galleryInset                float32 = 28
	galleryHeaderTop            float32 = 70
	galleryToolbarHeight        float32 = 40
	galleryTabsHeight           float32 = 34
	galleryGridTop              float32 = 168
	galleryGridTopNotice        float32 = 194
	galleryStatusBarHeight      float32 = 36
	galleryBottomInset          float32 = 44
	galleryDateHeaderHeight     float32 = 36
	galleryTileMinWidth         float32 = 228
	galleryTileGap              float32 = 14
	galleryTileFooterHeight     float32 = 36
	galleryTileRadius           float32 = 14
	galleryControlHeight        float32 = 34
	galleryViewerBarHeight      float32 = 54
	galleryViewerFootHeight     float32 = 66
	gallerySettingsDialogWidth  float32 = 740
	gallerySettingsDialogHeight float32 = 490
	gallerySettingsNavWidth     float32 = 176
	gallerySearchWidth          float32 = 216
	galleryOrganizeDialogWidth  float32 = 490
	galleryOrganizeDialogHeight float32 = 450
	galleryVideoBarHeight       float32 = 48
	galleryCanvasUnitW          float32 = 192
	galleryCanvasUnitH          float32 = 108
	galleryCanvasZoomMin        float32 = 0.45
	galleryCanvasZoomMax        float32 = 1.85
	monoFont                            = "Bahnschrift"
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
	t.Surface, t.SurfaceHover = ui.Hex("#161922"), ui.Hex("#202432")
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
	dist := func(candidate ui.Color) int {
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
func (s *Shell) tone() ui.Color {
	s.ensureAccentCache()
	return s.accentCache.tone
}

// onTone returns crisp dark ink or pure white over a tone-filled control.
func (s *Shell) onTone() ui.Color {
	s.ensureAccentCache()
	return s.accentCache.onTone
}

// toneText returns a high-legibility foreground accent for text, links and fine
// indicators painted over dark glass surfaces.
func (s *Shell) toneText() ui.Color {
	s.ensureAccentCache()
	return s.accentCache.toneText
}

// toneCompanion returns the cached prismatic hue-shifted companion of s.tone().
func (s *Shell) toneCompanion() ui.Color {
	s.ensureAccentCache()
	return s.accentCache.companion
}

func (s *Shell) motion() bool { return !s.Model.ReducedMotion && !s.Model.SystemReducedMotion }

// mono is the Latin index type: Bahnschrift's DIN-like figures, tracked out.
func mono(c *ui.Context, s string, size float32) ui.Element {
	return ui.Text(c, s).Font(monoFont).FontSize(size).LetterSpacing(size * .08).SingleLine()
}

// canvas is the full-bleed viewport covering the entire window edge-to-edge.
func canvas(c *ui.Context, key string) ui.Element {
	return ui.Box(c.Key(key)).Absolute().Left(0).Top(0).Right(0).Bottom(0).Clip()
}

func (s *Shell) stage(c *ui.Context) {
	canvas(c, "stage").PassThrough().Children(func() {
		ui.Box(c).Fill().Gradient(ui.Hex("#1B202C"), ui.Hex("#0B0D13"), 145)
		if s.Poster != nil {
			ui.Image(c.Key("background-still"), s.Poster).Absolute().Left(0).Right(0).Top(0).Bottom(0).Fit(ui.Cover)
		} else {
			// Native, asset-free ambient backdrop; official artwork is never bundled.
			tone := s.tone()
			ui.Box(c).Absolute().Right(-220).Top(-260).Size(860, 860).PassThrough().RadialGradient(ui.RadialGradient{
				Radius: 430,
				Stops: []ui.GradientStop{
					{Color: tone.Alpha(.14), At: 0},
					{Color: tone.Alpha(.04), At: .52},
					{Color: ui.Transparent, At: 1},
				},
			})
			ui.Box(c).Absolute().Right(-140).Top(-180).Size(680, 680).Radius(340).Border(1, tone.Alpha(.12))
			ui.Box(c).Absolute().Right(-20).Top(-60).Size(440, 440).Radius(220).Border(1, ui.RGBA(255, 255, 255, .07))
		}
		// Mount while loading: construction advances the native decoder. Hiding
		// an unready/paused surface must not stop its initialization.
		if s.Player != nil && !s.Model.MediaPreview && s.Model.Media != state.MediaUnavailable {
			occluded := s.Model.Page == state.LauncherSettings ||
				(s.Model.Page == state.Gallery && (s.Model.Gallery.ViewerOpen || (s.Model.Gallery.ViewMode == state.GalleryViewCanvas && len(s.gallery.assets) > 0)))
			v := ui.Video(c, s.Player).Label("背景视频").Absolute().Left(0).Top(0).Right(0).Bottom(0).Fit(ui.Cover)
			if occluded || s.Model.Media == state.MediaLoading || !s.Model.AnimateBackground() {
				v.Opacity(0)
			}
		}
		// A replacement decodes behind the visible frame. It must be mounted to
		// start, but stays invisible until tick swaps it in on Ready.
		if s.nextPlayer != nil && !s.Model.MediaPreview {
			ui.Video(c, s.nextPlayer).Label("背景视频（预载）").Absolute().Left(0).Top(0).Right(0).Bottom(0).Fit(ui.Cover).Opacity(0)
		}
		// Whisper atmospheric vignette only — preserves any version's colours
		// while giving floating glass and logo/slogan effortless legibility.
		ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).Width(460).LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: ui.RGBA(6, 8, 13, .28), At: 0}, {Color: ui.RGBA(6, 8, 13, .08), At: .62}, {Color: ui.Transparent, At: 1},
		}})
		ui.Box(c).Absolute().Left(0).Top(0).Right(0).Height(96).Gradient(ui.RGBA(6, 8, 13, .24), ui.Transparent, 180)
		ui.Box(c).Absolute().Left(0).Bottom(0).Right(0).Height(240).LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.Transparent, At: 0}, {Color: ui.RGBA(6, 8, 13, .16), At: .5}, {Color: ui.RGBA(6, 8, 13, .54), At: 1},
		}})
	})
}

// ButtonBase retains native focus, keyboard activation and accessible names.
func iconButton(c *ui.Context, key, label, icon string, size float32, fn func()) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Tooltip(label).Size(size, size).Radius(size / 2).Justify(ui.Center).AlignItems(ui.Center).TextColor(muted)
	if b.Hovered() || b.FocusVisible() {
		b.Background(ui.RGBA(255, 255, 255, .12)).TextColor(paper)
	}
	if b.Pressed() {
		b.Background(ui.RGBA(255, 255, 255, .20)).TextColor(paper)
	}
	b.Children(func() { glyph(c, icon, 15) }).OnClick(fn)
	return b
}

func (s *Shell) topbar(c *ui.Context) {
	// The full top strip drags the frameless window cleanly behind the sky pills.
	ui.Box(c.Key("topbar")).Absolute().Left(0).Top(0).Right(0).Height(58).DragWindow()
	ui.Row(c.Key("caption")).Absolute().Right(20).Top(skyBarTop).Height(captionPillHeight).Gap(8).AlignItems(ui.Center).Children(func() {
		s.updatePill(c)
		// Launcher settings + window controls unified inside one top-right Prismatic Liquid Glass capsule.
		ui.Row(c.Key("window-controls-pill")).Height(captionPillHeight).Padding(4, 5).Gap(3).AlignItems(ui.Center).
			Radius(captionPillHeight/2).
			Material(liquidGlass{Tint: ui.RGBA(12, 16, 28, .26), Accent: s.toneText(), OpaqueFill: ui.Hex("#161922")}).
			Shadow(0, 10, 26, -2, ui.RGBA(0, 0, 0, .30)).Children(func() {
			s.settingsSkyButton(c)
			ui.Box(c).Size(1, 16).Background(ui.RGBA(255, 255, 255, .14)).Margin(0, 2).PassThrough()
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
				b := ui.ButtonBase(c.Key(item.key)).Label(item.label).Tooltip(item.label).
					Size(captionSize, captionSize).Radius(captionSize / 2).
					Justify(ui.Center).AlignItems(ui.Center).TextColor(paper)
				switch {
				case b.Hovered() && item.key == "close":
					b.Background(ui.Hex("#E5484D"))
				case b.Hovered() || b.FocusVisible():
					b.Background(ui.RGBA(255, 255, 255, .14))
				}
				if b.Pressed() {
					b.Opacity(.80)
				}
				b.Children(func() { glyph(c, item.icon, 12) }).OnClick(func() {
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
func containedArtwork(c *ui.Context, key, label string, bitmap *ui.Bitmap, area ui.Rect) {
	w, h := ui.ImageSize(bitmap)
	if w <= 0 || h <= 0 || area.W <= 0 || area.H <= 0 {
		return
	}
	scale := min(area.W/w, area.H/h)
	ui.Image(c.Key(key), bitmap).Absolute().Left(area.X).Top(area.Y).Size(w*scale, h*scale).Fit(ui.Contain).Label(label).PassThrough()
}

func dockTop(height float32) float32 { return height - homeBottom - newsHeight }

func (s *Shell) hero(c *ui.Context) {
	_, height := c.Size()
	if s.Logo != nil {
		containedArtwork(c, "official-logo", "异环官方标志", s.Logo, ui.Rect{X: homeLeft, Y: 74, W: 120, H: 78})
	} else {
		ui.Text(c, "异环").Absolute().Left(homeLeft).Top(80).FontSize(22).FontWeight(700).TextColor(paper).
			TextShadow(0, 2, 12, ui.RGBA(0, 0, 0, .48)).PassThrough()
	}
	if s.Slogan != nil {
		available := min(sloganHeight, dockTop(height)-32-sloganTop)
		containedArtwork(c, "campaign", "异环官网活动标语", s.Slogan, ui.Rect{X: homeLeft, Y: sloganTop, W: sloganWidth, H: available})
	}
}

func (s *Shell) action(c *ui.Context, p state.Presentation) {
	s.newsCard(c)
	if s.Model.NormalMode {
		s.managedActionNote(c, p)
		// Unified bottom-right Command Deck: live stamina + account + launch + settings.
		s.homeDock(c, p)
	} else {
		if _, hasStamina := s.homeStaminaAvailable(); hasStamina && !p.Progress {
			ui.Row(c.Key("demo-command-telemetry")).Absolute().Right(dockRight).Bottom(homeBottom + actionHeight + 10).
				AlignItems(ui.Center).Justify(ui.End).Children(func() {
				s.homeStaminaPill(c)
			})
		}
		s.taskDeck(c, p)
		ui.Box(c.Key("action-area")).Absolute().Right(dockRight+actionHeight+menuGap).Bottom(homeBottom).Size(actionWidth, actionHeight).Children(func() {
			s.primary(c, p)
		})
		s.gameSettingsButton(c)
	}
	s.footer(c)
}

// locateActionBounds is the first-run link's box: bottom-right, just under
// the download capsule, and touching the strip the media lane reveals over.
// updateMediaBar reads the same box so the lane never opens under the link.
func locateActionBounds(width, height float32) ui.Rect {
	return ui.Rect{
		X: width - dockRight - homeDockHeight - homeDockCompanionGap - homeDockPrimaryWidth,
		Y: height - homeBottom + locateActionGap,
		W: homeDockPrimaryWidth,
		H: downloadStatusHeight,
	}
}

func (s *Shell) locateExistingAction(c *ui.Context) {
	width, height := c.Size()
	r := locateActionBounds(width, height)
	toneText := s.toneText()
	ui.Row(c.Key("locate-existing-row")).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).
		Justify(ui.End).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "已下载游戏？点击").FontSize(locateActionTextSize).TextColor(paper).
			TextShadow(0, 1, 6, ui.RGBA(0, 0, 0, .65)).SingleLine().PassThrough()
		const label = "定位游戏"
		b := ui.ButtonBase(c.Key("locate-existing")).Label(label).Height(downloadStatusHeight).Justify(ui.Center).AlignItems(ui.Center)
		if b.Hovered() || b.FocusVisible() {
			b.Draw(func(p *ui.Painter, r ui.Rect) {
				y := r.Y + r.H/2 + locateActionTextSize/2 + 2
				p.Line(r.X, y, r.X+r.W, y, 1, toneText)
			})
		}
		b.Children(func() {
			ui.Text(c, label).FontSize(locateActionTextSize).FontWeight(600).TextColor(toneText).
				TextShadow(0, 1, 6, ui.RGBA(0, 0, 0, .65)).SingleLine().PassThrough()
		}).OnClick(func() {
			s.ManagedPathInput = ""
			s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.LocateGame})
		})
	})
}

func (s *Shell) dispatchWidth(c *ui.Context) float32 {
	width, _ := c.Size()
	return max(min(newsWidth, width-homeLeft-dockRight-dockWidth-44), 360)
}

// newsCard floats as a sleek, collapsible Prismatic Liquid Glass broadcast card
// in the lower-left corner, giving maximum room to the full-bleed artwork while
// keeping one-click access to banner stories and announcements.
func (s *Shell) newsCard(c *ui.Context) {
	tab := s.Model.NewsTab
	if tab > 2 {
		tab = 0
	}
	toneText := s.toneText()
	if s.newsCollapsed {
		headline, _ := s.newsHeadline()
		pill := ui.Row(c.Key("news-module")).Label("官方公告").Absolute().Left(homeLeft).Bottom(homeBottom).
			Height(48).Width(256).Padding(0, 8, 0, 12).Gap(10).AlignItems(ui.Center).Radius(24).Clip().
			Material(liquidGlass{Tint: ui.RGBA(12, 16, 28, .32), Clarity: .36, Accent: toneText, OpaqueFill: ui.Hex("#161922")}).
			Shadow(0, 14, 34, -2, ui.RGBA(0, 0, 0, .34))
		pill.Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(toneText).Shadow(0, 0, 8, 0, toneText.Alpha(.80)).PassThrough()
			openBtn := ui.ButtonBase(c.Key("official-news")).Label("查看官方公告").Tooltip(headline).
				Grow(1).MinWidth(0).Height(36).AlignItems(ui.Center).TextColor(paper)
			openBtn.Children(func() {
				ui.Text(c, headline).FontSize(12.5).FontWeight(600).SingleLine().Grow(1).Shrink(1)
			}).OnClick(func() {
				if s.Model.News == state.NewsPresent && s.Model.NewsBanners.Count > 0 {
					s.Dispatch(state.Event{Kind: state.OpenNewsBanner})
					return
				}
				s.newsCollapsed = false
			})
			exp := iconButton(c, "news-expand", "展开公告", "\uE70E", 30, func() { s.newsCollapsed = false })
			exp.TextColor(paper)
		})
		return
	}
	width := s.dispatchWidth(c)
	module := ui.Box(c.Key("news-module")).Label("官方公告").Absolute().Left(homeLeft).Bottom(homeBottom).Size(width, newsHeight).
		Radius(22).Clip().
		Material(liquidGlass{Tint: ui.RGBA(12, 16, 28, .30), Clarity: .40, Accent: toneText, OpaqueFill: ui.Hex("#161922")}).
		Shadow(0, 16, 40, -2, ui.RGBA(0, 0, 0, .36)).Bind(&s.bannerRotation.module)
	s.updateBannerRotation(c, module)
	headline, meta := s.newsHeadline()
	module.Children(func() {
		cover := ui.ButtonBase(c.Key("official-news")).Label("查看官方公告").Tooltip(s.newsTooltip()).
			Absolute().Left(0).Top(0).Bottom(0).Width(coverWidth).TextColor(paper).Clip()
		cover.Children(func() {
			s.bannerArtwork(c)
			ui.Box(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).PassThrough().LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: ui.RGBA(8, 10, 16, .22), At: 0},
				{Color: ui.Transparent, At: .28},
				{Color: ui.RGBA(8, 10, 16, .34), At: .52},
				{Color: ui.RGBA(8, 10, 16, .92), At: .88},
				{Color: ui.RGBA(8, 10, 16, .96), At: 1},
			}})
			if cover.Hovered() {
				ui.Box(c).Fill().Background(ui.RGBA(255, 255, 255, .07))
			}
			ui.Row(c).Absolute().Left(12).Bottom(10).Right(12).Gap(7).AlignItems(ui.Center).PassThrough().Children(func() {
				ui.Box(c).Size(3, 14).Radius(1.5).Background(toneText).Shadow(0, 0, 8, 0, toneText.Alpha(.75)).PassThrough()
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).PassThrough().Children(func() {
					h := ui.Text(c, headline).FontSize(13).FontWeight(600).SingleLine()
					if cover.Hovered() {
						h.TextColor(toneText)
					}
					if meta != "" {
						ui.Text(c, meta).FontSize(10.5).TextColor(muted).SingleLine()
					}
				})
			})
		}).HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind != ui.InputScroll {
				return false
			}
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
		s.bannerSelector(c)
		// Luminous vertical optical seam separating the cover stage from the feed.
		ui.Box(c).Absolute().Left(coverWidth).Top(10).Bottom(10).Width(1).PassThrough().LinearGradient(ui.LinearGradient{
			Angle: 180,
			Stops: []ui.GradientStop{
				{Color: ui.Transparent, At: 0},
				{Color: pureWhite.Alpha(.24), At: .26},
				{Color: toneText.Alpha(.28), At: .76},
				{Color: ui.Transparent, At: 1},
			},
		})
		s.newsReading(c, tab)
	})
}

func (s *Shell) newsReading(c *ui.Context, tab uint8) {
	toneText := s.toneText()
	ui.Column(c.Key("news-reading")).Label("公告分类").Absolute().Left(coverWidth).Right(0).Top(0).Bottom(0).
		Padding(10, 14, 10, 14).Gap(3).
		LinearGradient(ui.LinearGradient{
			Angle: 90,
			Stops: []ui.GradientStop{
				{Color: ui.RGBA(8, 11, 20, .30), At: 0},
				{Color: ui.RGBA(8, 11, 20, .14), At: 1},
			},
		}).Children(func() {
		ui.Row(c).Height(28).Gap(6).AlignItems(ui.Center).Children(func() {
			// Segmented optical glass strip for announcement categories.
			ui.Row(c).Height(26).Padding(2).Gap(2).Radius(13).
				Background(ui.RGBA(255, 255, 255, .07)).Border(1, ui.RGBA(255, 255, 255, .10)).
				AlignItems(ui.Center).Children(func() {
				for index, label := range state.NewsCategories {
					index, label := uint8(index), label
					selected := s.Model.NewsTab == index
					b := ui.ButtonBase(c.Key(label)).Label(label).Tooltip("切换公告分类").
						Height(22).Padding(0, 10).Radius(11).Justify(ui.Center).AlignItems(ui.Center).
						TextColor(muted).Role(ui.RoleTab).Selected(selected).Background(ui.Transparent)
					if selected {
						b.Background(ui.RGBA(255, 255, 255, .18)).Border(1, pureWhite.Alpha(.20)).TextColor(paper)
					} else if b.Hovered() || b.FocusVisible() {
						b.Background(ui.RGBA(255, 255, 255, .09)).TextColor(paper)
					}
					b.Children(func() {
						ui.Text(c, label).FontSize(11.5).FontWeight(600).SingleLine()
					}).OnClick(func() { s.Dispatch(state.Event{Kind: state.SelectNewsTab, Index: index}) })
				}
			})
			ui.Box(c).Grow(1)
			if s.Model.NewsFromCache && !s.Model.NewsRefreshing {
				b := ui.ButtonBase(c.Key("news-cache-retry")).Label("重新获取公告").Tooltip("当前显示离线缓存，点击重新获取公告").
					Height(22).Padding(0, 7).Radius(11).TextColor(muted).Background(ui.RGBA(255, 255, 255, .06))
				if b.Hovered() {
					b.Background(ui.RGBA(255, 255, 255, .13)).TextColor(paper)
				}
				b.Children(func() { ui.Text(c, "离线缓存").FontSize(10.5).SingleLine() }).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.NewsRequested})
				})
			} else if s.Model.NewsFromCache && s.Model.NewsRefreshing {
				ui.Text(c, "刷新中…").FontSize(10.5).TextColor(muted)
			} else {
				iconButton(c, "news-collapse", "收起公告", "\uE70D", 24, func() { s.newsCollapsed = true })
			}
		})
		ui.Box(c).Height(1)
		switch s.Model.News {
		case state.NewsUnavailable:
			b := ui.ButtonBase(c.Key("news-retry")).Label("重新获取公告").Tooltip("再次读取官网公开公告").
				FillWidth().Height(28).Radius(9).Padding(0, 8).Gap(8).AlignItems(ui.Center).TextColor(paper)
			if b.Hovered() {
				b.Background(ui.RGBA(255, 255, 255, .09))
			}
			b.Children(func() {
				ui.Box(c).TextColor(warning).Children(func() { glyph(c, "\uE72C", 13) })
				ui.Text(c, "重新获取公告").Grow(1).FontSize(12)
			}).OnClick(func() { s.Dispatch(state.Event{Kind: state.NewsRequested}) })
		case state.NewsPending:
			ui.Row(c).Height(28).Gap(8).Padding(0, 6).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(6, 6).Radius(3).Background(toneText)
				ui.Text(c, state.NewsLoadingDetail).FontSize(12).TextColor(muted).SingleLine()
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
				b := ui.ButtonBase(c.Key(fmt.Sprintf("news-%d", item))).Label(title).Tooltip("打开官方公告详情").
					FillWidth().Height(24).Radius(7).Padding(0, 6).Gap(8).AlignItems(ui.Center).
					TextColor(ui.RGBA(245, 247, 250, .90))
				if b.Hovered() || b.FocusVisible() {
					b.TextColor(paper).Background(ui.RGBA(255, 255, 255, .10))
				}
				b.Children(func() {
					pipColor := ui.RGBA(255, 255, 255, .24)
					if item == 0 || b.Hovered() {
						pipColor = toneText
					}
					ui.Box(c).Size(4, 4).Radius(2).Background(pipColor).PassThrough()
					ui.Text(c, title).Grow(1).MinWidth(0).FontSize(12.5).SingleLine()
					mono(c, date, 10.5).TextColor(ui.RGBA(210, 218, 232, .72))
				}).OnClick(func() { s.Dispatch(state.Event{Kind: state.OpenOfficial, Index: item}) })
			}
			if rows == 0 {
				ui.Text(c, "暂无内容").FontSize(12).TextColor(ui.RGBA(164, 168, 177, .72)).Padding(0, 8).Height(24).SingleLine()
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
func (s *Shell) primary(c *ui.Context, p state.Presentation) {
	tone := s.tone()
	fg := s.onTone()
	companion := accentCompanion(tone)
	b := ui.ButtonBase(c.Key("primary")).Label(p.Primary).Size(actionWidth, actionHeight).
		Radius(actionHeight / 2).TextColor(fg).Disabled(!p.Enabled).DimDisabled(false).Clip().ZIndex(1)
	if p.Detail != "" {
		b.Tooltip(p.Detail)
	} else if p.Status != "" {
		b.Tooltip(p.Status)
	}
	fill, glow := tone, float32(.52)
	switch {
	case !p.Enabled:
		fill, glow = tone.Mix(ui.Hex("#5E6370"), .55), 0
	case b.Pressed():
		fill, glow = tone.Mix(ink, .14), .22
	case b.Hovered() || b.FocusVisible():
		fill, glow = tone.Mix(pureWhite, .14), 1
	}
	if s.motion() {
		fill = b.AnimateColor("fill", fill, ui.Animation{Duration: 140 * time.Millisecond})
		glow = b.AnimateTo("glow", glow, ui.Animation{Duration: 200 * time.Millisecond})
	}
	b.Draw(func(pt *ui.Painter, r ui.Rect) {
		paintJewelCapsule(pt, r, r.H/2, fill, companion, glow)
	})
	if glow > .01 {
		b.Shadow(0, 12+4*glow, 26+14*glow, -2, tone.Alpha(.52*glow))
	}
	b.Children(func() {
		if s.motion() && p.Enabled && glow < .6 {
			const cycle = 6 * time.Second
			const sweep = time.Duration(float64(cycle) * 0.22)
			start := ui.Local(b, "sheen-start", func() time.Time { return c.Now() })
			ui.Box(c.Key("sheen")).Fill().PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
				elapsed := pt.Now().Sub(*start)
				if elapsed < 0 {
					elapsed = 0
				}
				rem := elapsed % cycle
				if rem >= sweep {
					pt.After(cycle - rem)
					return
				}
				t := float32(rem) / float32(sweep)
				x := r.X - 90 + (r.W+180)*t
				var band ui.Path
				band.MoveTo(x, r.Y).LineTo(x+46, r.Y).LineTo(x+16, r.Y+r.H).LineTo(x-30, r.Y+r.H).Close()
				pt.FillPath(&band, ui.RGBA(255, 255, 255, .20))
				pt.AnimationFrame()
			})
		}
		discBg, discFg, ringCol := ink, tone, ink.Alpha(.58)
		if fg == pureWhite {
			discBg, discFg, ringCol = ui.RGBA(0, 0, 0, .24), pureWhite, pureWhite.Alpha(.58)
		}
		ui.Row(c).Absolute().Left(9).Top(9).Size(40, 40).Radius(20).Background(discBg).
			Justify(ui.Center).AlignItems(ui.Center).TextColor(discFg).PassThrough().DrawOver(func(pt *ui.Painter, r ui.Rect) {
			paintAnomalyRingAccent(pt, r, ringCol, discFg)
		}).Children(func() {
			glyph(c, flowGlyph(s.Model.Flow), 16)
		})
		status := fg.Alpha(.76)
		if s.Model.Flow == state.Failed && fg == ink {
			status = ui.Hex("#9E1030")
		}
		ui.Column(c).Absolute().Left(60).Right(20).Top(0).Bottom(0).Justify(ui.Center).PassThrough().Children(func() {
			if p.Status != "" {
				ui.Text(c, p.Status).FontSize(11).FontWeight(600).TextColor(status).SingleLine()
			}
			title := ui.Text(c, p.Primary).FontSize(17).FontWeight(700).LetterSpacing(0.8).SingleLine()
			if fg == pureWhite {
				title.TextShadow(0, 1, 6, ui.RGBA(0, 0, 0, .35))
			}
		})
	}).OnClick(func() { s.Dispatch(state.Event{Kind: state.Primary}) })
}

// gameSettingsButton is the Prismatic Liquid Glass orb companion of the demo launch pill.
func (s *Shell) gameSettingsButton(c *ui.Context) {
	const label = "游戏设置"
	toneText := s.toneText()
	b := ui.ButtonBase(c.Key("game-settings-button")).Label(label).Tooltip(label).Absolute().Right(dockRight).Bottom(homeBottom).
		Size(actionHeight, actionHeight).Radius(actionHeight/2).Justify(ui.Center).AlignItems(ui.Center).
		TextColor(paper).Disabled(!s.Model.NormalMode).
		Material(liquidGlass{Tint: ui.RGBA(12, 16, 28, .26), Interactive: s.motion() && s.Model.NormalMode, Accent: toneText, OpaqueFill: ui.Hex("#161922")}).
		Shadow(0, 12, 30, -2, ui.RGBA(0, 0, 0, .32))
	if b.FocusVisible() {
		b.Border(1, toneText)
	}
	if b.Pressed() {
		b.Opacity(.84)
	}
	b.Children(func() {
		ui.Column(c).Gap(gameSettingsLabelGap).AlignItems(ui.Center).PassThrough().Children(func() {
			glyph(c, "\uE713", gameSettingsIconSize)
			ui.Text(c, label).FontSize(gameSettingsLabelSize).SingleLine()
		})
	}).OnClick(func() { s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.GameSettings}) })
}

func (s *Shell) demoNote(c *ui.Context) {
	if s.ManagedBackend != nil {
		if s.quietButton(c, "back-to-normal", "返回正常启动", false).Height(24).Radius(12).Padding(0, 10).Clicked() {
			s.Dispatch(state.Event{Kind: state.ManagedResume})
		}
	}
	ui.Row(c).Gap(7).Padding(0, 10).Height(22).Radius(11).AlignItems(ui.Center).
		Background(ui.RGBA(10, 12, 20, .50)).Border(1, ui.RGBA(255, 255, 255, .14)).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(warning)
		ui.Text(c, "MOCK · 交互演示").FontSize(10).TextColor(paper.Alpha(.86))
		ui.Box(c).Size(1, 8).Background(hairline)
		ui.Text(c, "不操作游戏文件").FontSize(10).TextColor(muted)
	})
}

func (s *Shell) footer(c *ui.Context) {
	if !s.Model.NormalMode && s.Model.Page != state.WishAnalysis {
		ui.Row(c.Key("home-note")).Absolute().Left(homeLeft).Bottom(12).Height(22).Gap(8).AlignItems(ui.Center).Children(func() {
			s.demoNote(c)
		})
	}
}
