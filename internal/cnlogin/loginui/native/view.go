// SPDX-License-Identifier: GPL-3.0-or-later

package native

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/cnlogin/loginui"
	"github.com/nerv-base/Oddward/internal/cnlogin/loginui/state"
	"github.com/nerv-base/Oddward/internal/uitext"
)

// ViewShell owns the pure MyGo UI presentation of the login window and welcome
// banner. It can be rendered headlessly with ui.NewTester or inside a real
// mygo.Window; all business logic stays in internal/cnlogin/session.
type ViewShell struct {
	State       state.State
	OverlayMode bool

	// BannerAlpha scales the welcome pill opacity in [0, 1]. Zero is treated
	// as fully hidden only when BannerAlphaSet is true, so tests that omit it
	// render a visible banner by default.
	BannerAlpha    float32
	BannerAlphaSet bool

	// Optional overrides for deterministic accessibility & preference testing.
	// Nil reads the live OS preferences from ui.Context.Preferences().
	HighContrastOverride *bool
	TransparencyOverride *bool

	// OnEffect is invoked synchronously when user interaction emits an effect.
	OnEffect func(state.Effect)

	// OnInvalidate requests a redraw when local state changes outside a build.
	OnInvalidate func()

	stateSig           *ui.Signal[state.State]
	bannerAlphaSig     *ui.Signal[float32]
	phoneSig           *ui.Signal[string]
	captchaSig         *ui.Signal[string]
	accountSig         *ui.Signal[string]
	passwordSig        *ui.Signal[string]
	passwordVisibleSig *ui.Signal[bool]
	renameSig          *ui.Signal[string]
	rememberSig        *ui.Signal[bool]

	formScroll     *ui.ScrollState
	accountsScroll *ui.ScrollState
	statusScroll   *ui.ScrollState

	phoneEl    *ui.TextInputElement
	captchaEl  *ui.TextInputElement
	accountEl  *ui.TextInputElement
	passwordEl *ui.TextInputElement
	renameEl   *ui.TextInputElement
	ctx        *ui.Context

	composing     bool
	lastScrollGen uint64
}

// NewViewShell returns an initialized login UI presentation shell.
func NewViewShell(onEffect func(state.Effect)) *ViewShell {
	v := &ViewShell{OnEffect: onEffect}
	v.ensureSignals()
	return v
}

func (v *ViewShell) ensureSignals() {
	if v.stateSig == nil {
		v.stateSig = ui.NewSignalFunc(v.State, nil)
	}
	if v.bannerAlphaSig == nil {
		initAlpha := float32(1)
		if v.BannerAlphaSet {
			initAlpha = clampAlpha(v.BannerAlpha)
		}
		v.bannerAlphaSig = ui.NewSignal(initAlpha)
	}
	if v.phoneSig == nil {
		v.phoneSig = ui.NewSignal(v.State.Form.Phone)
	}
	if v.captchaSig == nil {
		v.captchaSig = ui.NewSignal(v.State.Form.Captcha)
	}
	if v.accountSig == nil {
		v.accountSig = ui.NewSignal(v.State.Form.Account)
	}
	if v.passwordSig == nil {
		v.passwordSig = ui.NewSignal(v.State.Form.Password)
	}
	if v.passwordVisibleSig == nil {
		v.passwordVisibleSig = ui.NewSignal(v.State.Form.PasswordVisible)
	}
	if v.renameSig == nil {
		v.renameSig = ui.NewSignal(v.State.Form.RenameDraft)
	}
	if v.rememberSig == nil {
		v.rememberSig = ui.NewSignal(v.State.Form.Remember)
	}
	if v.formScroll == nil {
		v.formScroll = ui.NewScrollState()
	}
	if v.accountsScroll == nil {
		v.accountsScroll = ui.NewScrollState()
	}
	if v.statusScroll == nil {
		v.statusScroll = ui.NewScrollState()
	}
}

func clampAlpha(a float32) float32 {
	if a < 0 {
		return 0
	}
	if a > 1 {
		return 1
	}
	return a
}

// SetBannerAlpha updates the welcome banner opacity reactively.
func (v *ViewShell) SetBannerAlpha(alpha float32) {
	v.ensureSignals()
	clamped := clampAlpha(alpha)
	v.BannerAlpha = clamped
	v.BannerAlphaSet = true
	v.bannerAlphaSig.Set(clamped)
}

func (v *ViewShell) syncFormSignals() {
	v.ensureSignals()
	if v.phoneSig.Peek() != v.State.Form.Phone {
		v.phoneSig.Set(v.State.Form.Phone)
	}
	if v.captchaSig.Peek() != v.State.Form.Captcha {
		v.captchaSig.Set(v.State.Form.Captcha)
	}
	if v.accountSig.Peek() != v.State.Form.Account {
		v.accountSig.Set(v.State.Form.Account)
	}
	if v.passwordSig.Peek() != v.State.Form.Password {
		v.passwordSig.Set(v.State.Form.Password)
	}
	if v.passwordVisibleSig.Peek() != v.State.Form.PasswordVisible {
		v.passwordVisibleSig.Set(v.State.Form.PasswordVisible)
	}
	if v.renameSig.Peek() != v.State.Form.RenameDraft {
		v.renameSig.Set(v.State.Form.RenameDraft)
	}
	if v.rememberSig.Peek() != v.State.Form.Remember {
		v.rememberSig.Set(v.State.Form.Remember)
	}
}

// Dispatch advances the pure state machine and forwards any emitted effects.
func (v *ViewShell) Dispatch(ev state.Event) {
	v.ensureSignals()
	next, effects := state.Reduce(v.State, ev)
	v.State = next
	v.syncFormSignals()
	if v.State.FormGen != v.lastScrollGen {
		v.formScroll.ScrollTo(0, v.State.Form.FormScroll)
		v.accountsScroll.ScrollTo(0, v.State.Form.AccountsScroll)
		v.statusScroll.ScrollTo(0, 0)
		v.lastScrollGen = v.State.FormGen
	}
	v.stateSig.Set(v.State)
	if v.OnInvalidate != nil {
		v.OnInvalidate()
	}
	if v.OnEffect != nil {
		for _, fx := range effects {
			v.OnEffect(fx)
		}
	}
}

// ApplyModel applies a backend loginui.Model snapshot.
func (v *ViewShell) ApplyModel(m loginui.Model) {
	v.Dispatch(state.Event{Kind: state.EvSnapshot, Model: m})
}

// CaptureForm returns the in-memory unsubmitted form state, including current
// scroll offsets, for controlled window recreation.
func (v *ViewShell) CaptureForm() state.FormState {
	v.ensureSignals()
	f := v.State.CaptureForm()
	if v.phoneEl != nil && v.phoneEl.Valid() {
		s, e := v.phoneEl.TextSelection()
		f.PhoneSel = state.Selection{Start: s, End: e}
	}
	if v.captchaEl != nil && v.captchaEl.Valid() {
		s, e := v.captchaEl.TextSelection()
		f.CaptchaSel = state.Selection{Start: s, End: e}
	}
	if v.accountEl != nil && v.accountEl.Valid() {
		s, e := v.accountEl.TextSelection()
		f.AccountSel = state.Selection{Start: s, End: e}
	}
	if v.passwordEl != nil && v.passwordEl.Valid() {
		s, e := v.passwordEl.TextSelection()
		f.PasswordSel = state.Selection{Start: s, End: e}
	}
	if v.renameEl != nil && v.renameEl.Valid() {
		s, e := v.renameEl.TextSelection()
		f.RenameSel = state.Selection{Start: s, End: e}
	}
	f.FormScroll = ui.Untrack(v.formScroll.Y)
	f.AccountsScroll = ui.Untrack(v.accountsScroll.Y)
	return f
}

// RestoreForm restores form text, selections, focus and scroll positions into
// a freshly created view for the same screen.
func (v *ViewShell) RestoreForm(captured state.FormState) {
	v.ensureSignals()
	v.State = v.State.RestoreForm(captured)
	v.syncFormSignals()
	if v.State.HasModel && captured.Screen == v.State.Model.Screen {
		v.formScroll.ScrollTo(0, captured.FormScroll)
		v.accountsScroll.ScrollTo(0, captured.AccountsScroll)
	}
	v.stateSig.Set(v.State)
}

func (v *ViewShell) preferences(c *ui.Context) (highContrast, transparencyEnabled bool) {
	prefs := c.Preferences()
	highContrast = prefs.HighContrast
	transparencyEnabled = !prefs.ReduceTransparency
	if v.HighContrastOverride != nil {
		highContrast = *v.HighContrastOverride
	}
	if v.TransparencyOverride != nil {
		transparencyEnabled = *v.TransparencyOverride
	}
	return highContrast, transparencyEnabled
}

func (v *ViewShell) loginTheme(highContrast bool) *ui.Theme {
	t := *ui.DarkTheme()
	t.Background = colTransparent
	t.Surface = colInputBg
	t.SurfaceHover = colInputBg
	t.SurfacePressed = colPrimaryPress
	t.Border = colInputBorder
	t.Text = colText
	t.TextMuted = colMutedText
	t.Accent = colPrimaryTop
	t.AccentHover = colWhite
	t.AccentPressed = colPrimaryPress
	t.AccentText = colPrimaryText
	t.Selection = colSelection
	t.Focus = colInputFocus
	t.Font = uitext.Font()
	t.FontSize = 14
	t.Radius = 12
	t.Scrollbar = colScrollbar
	if highContrast {
		t.Surface = colWhite
		t.SurfaceHover = colWhite
		t.Border = colBlack
		t.Text = colBlack
		t.TextMuted = colBlack
		t.Focus = colBlack
	}
	return &t
}

type rootScreenKey struct {
	hasModel bool
	screen   string
}

// View mounts the retained MyGo 1.0 view for either the welcome banner or the
// login card.
func (v *ViewShell) View() {
	c := ui.Current()
	v.ctx = c
	v.ensureSignals()

	// Keep the window theme synchronized with OS high-contrast preferences.
	ui.Watch(func() bool {
		hc, _ := v.preferences(c)
		return hc
	}, func(hc, _ bool) {
		c.SetTheme(v.loginTheme(hc))
	})

	// Keep overlay zoom synchronized with window size and active screen.
	winSize := c.Size()
	ui.Watch(func() float32 {
		st := v.stateSig.Get()
		sz := winSize.Get()
		z := ui.Untrack(c.Zoom)
		if !st.HasModel || st.Model.Screen == "welcome" || !v.OverlayMode {
			return 1
		}
		winW := float32(math.Round(float64(sz.Width * z)))
		winH := float32(math.Round(float64(sz.Height * z)))
		return OverlayCardScale(winW, winH)
	}, func(z, _ float32) {
		if math.Abs(float64(z-ui.Untrack(c.Zoom))) >= 1e-4 {
			c.SetZoom(z)
		}
	})

	ui.DynamicOn(func() rootScreenKey {
		st := v.stateSig.Get()
		return rootScreenKey{hasModel: st.HasModel, screen: st.Model.Screen}
	}, func(k rootScreenKey) {
		if !k.hasModel {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(colTransparent))
			return
		}
		if k.screen == "welcome" {
			v.bannerView()
			return
		}

		ui.Shortcut(0, ui.KeyEscape, func() {
			if !v.composing {
				v.Dispatch(state.Event{Kind: state.EvPressEscape})
			}
		})
		if k.screen == "notice" || k.screen == "accounts" {
			ui.Shortcut(0, ui.KeyEnter, func() {
				st := v.stateSig.Peek()
				if !v.composing && (st.Model.Screen == "notice" || (st.Model.Screen == "accounts" && st.Form.EditMode != state.EditRename)) {
					v.Dispatch(state.Event{Kind: state.EvPressEnter})
				}
			})
		}

		if v.OverlayMode {
			ui.Column().Key("overlay-mask").Style(
				style.Width(style.Fill),
				style.Height(style.Fill),
				style.Justify(style.Center),
				style.Align(style.Center),
				style.Background(func() style.Color {
					hc, trans := v.preferences(c)
					return OverlayMaskColor(hc, trans)
				}),
			).Children(func() {
				v.loginCard()
			})
			return
		}
		ui.Column().Key("standalone-root").Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Justify(style.Center),
			style.Align(style.Center),
			style.Background(colTransparent),
		).Children(func() {
			v.loginCard()
		})
	})
}

func (v *ViewShell) bannerView() {
	c := v.ctx
	winSize := c.Size()
	maxPillW := func() float32 {
		w := winSize.Get().Width - bannerSideInset*2
		if w < 0 {
			return 0
		}
		return w
	}

	ui.Column().Key("banner-root").Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Padding(bannerTopInset, bannerSideInset, 0, bannerSideInset),
		style.Align(style.Center),
		style.Background(colTransparent),
	).Children(func() {
		pill := ui.Row().Key("banner_card").
			Label(uitext.Localize("欢迎登录横幅")).
			Style(
				style.Padding(10, 22, 10, 18),
				style.Gap(9),
				style.Radius(22),
				style.Align(style.Center),
				style.BorderWidth(1),
				style.Shadow(style.BoxShadow{X: 0, Y: 3, Blur: 18, Spread: 0, Color: style.RGBA(0, 0, 0, 0.35)}),
				ui.LiveOpacity(func() float32 {
					return v.bannerAlphaSig.Get()
				}),
				style.Dynamic(func() style.Attr {
					hc, trans := v.preferences(c)
					bg, border, _ := BannerColors(hc, trans)
					return style.Of(
						style.MaxWidth(maxPillW()),
						style.Background(bg),
						style.BorderColor(border),
					)
				}),
			)
		pill.Children(func() {
			ui.Icon(svgBrandMark).Key("banner_mark").
				Label("Oddward").
				Style(
					style.Width(20),
					style.Height(20),
					style.NoShrink(true),
					style.TextColor(func() style.Color {
						hc, trans := v.preferences(c)
						_, _, fg := BannerColors(hc, trans)
						return fg
					}),
				)
			bannerText := func() string { return welcomeCaption(v.stateSig.Get().Model.Banner) }
			ui.Text(bannerText).Key("banner").
				Label(bannerText).
				Style(
					style.Font(uitext.Font()),
					style.FontSize(15),
					style.FontWeight(600),
					style.SingleLine(true),
					style.Ellipsis("…"),
					style.Dynamic(func() style.Attr {
						hc, trans := v.preferences(c)
						_, _, fg := BannerColors(hc, trans)
						textMax := maxPillW() - 18 - 22 - 20 - 9 - 2
						if textMax < 0 {
							textMax = 0
						}
						return style.Of(style.TextColor(fg), style.MaxWidth(textMax))
					}),
				)
		})
	})
}

func (v *ViewShell) loginCard() {
	c := v.ctx
	card := ui.Box().Key("login_card").
		Role(ui.RoleDialog).
		Label(uitext.Localize("社区/非官方登录窗口")).
		Style(
			style.Width(cardWidth),
			style.Height(cardHeight),
			style.Radius(cardRadius),
			style.Padding(bezelWidth),
			style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 28, Spread: 0, Color: style.RGBA(0, 0, 0, 0.42)}),
			style.Dynamic(func() style.Attr {
				hc, _ := v.preferences(c)
				if hc {
					return style.Of(
						style.Background(colBlack),
						style.BorderWidth(2),
						style.BorderColor(colWhite),
					)
				}
				return style.Of(
					ui.GradientFill(ui.LinearGradient{From: colBezelTop, To: colBezelBottom, Angle: 90}),
					style.BorderWidth(1),
					style.BorderColor(colBezelBorder),
				)
			}),
		)
	card.Children(func() {
		ui.Column().Key("login_frame").Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Radius(frameRadius),
			style.Overflow(style.Clip),
			style.Background(func() style.Color {
				hc, _ := v.preferences(c)
				if hc {
					return colWhite
				}
				return colBody
			}),
		).Children(func() {
			v.headerBar()
			ui.Box().Key("header_seam").Style(style.Width(style.Fill), style.Height(2), style.Background(colSeam))
			v.cardBody()
			v.cardFooter()
		})
	})
}

func (v *ViewShell) headerBar() {
	disabledFn := func() bool { return !v.stateSig.Get().CanAct() }
	ui.Row().Key("header_bar").Style(
		style.Width(style.Fill),
		style.Height(headerHeight),
		style.Background(colHeader),
		style.Align(style.Center),
	).Children(func() {
		// Left leading actions (Back + Help).
		ui.Row().Key("header_leading").Style(
			style.Width(headerSideWidth),
			style.Height(style.Fill),
			style.Padding(0, 0, 0, 10),
			style.Align(style.Center),
		).Children(func() {
			ui.Show(func() bool { return v.stateSig.Get().ShowBack() }, func() {
				b := v.ghostIconButton("back", uitext.Localize("返回"), svgBack, 22, disabledFn)
				b.OnClick(func() {
					v.Dispatch(state.Event{Kind: state.EvClickBack})
				})
			})
			ui.Show(func() bool { return v.stateSig.Get().ShowHelp() }, func() {
				b := v.ghostIconButton("help", uitext.Localize("登录说明"), svgHelp, 24, disabledFn)
				b.OnClick(func() {
					v.Dispatch(state.Event{Kind: state.EvClickHelp})
				})
			})
		})

		// Center brand lockup: Anomaly Eye + ODDWARD + 非官方.
		ui.Row().Key("header_brand").Style(
			style.Grow(1),
			style.Height(style.Fill),
			style.Justify(style.Center),
			style.Align(style.Center),
		).Label(uitext.Localize("Oddward 社区启动器 · 非官方")).Children(func() {
			ui.Icon(svgBrandMark).Key("brand_mark").Style(style.Width(24), style.Height(24), style.TextColor(colPrimaryTop), style.NoShrink(true))
			ui.Box().Style(style.Width(9))
			ui.Text("ODDWARD").Key("brand_wordmark").
				Style(style.Font(wordmarkFont), style.FontSize(21), style.FontWeight(600), style.TextColor(colWhite), style.SingleLine(true))
			ui.Box().Key("brand_tag").
				Style(style.Margin(1, 0, 0, 9), style.Padding(1, 5, 2, 5), style.Radius(4), style.BorderWidth(1), style.BorderColor(colTagBorder)).Children(func() {
				ui.Text(uitext.Localize("非官方")).Style(style.Font(uitext.Font()), style.FontSize(10), style.TextColor(colTagText), style.SingleLine(true))
			})
		})

		// Right trailing action (Close).
		ui.Row().Key("header_trailing").Style(
			style.Width(headerSideWidth),
			style.Height(style.Fill),
			style.Padding(0, 10, 0, 0),
			style.Justify(style.End),
			style.Align(style.Center),
		).Children(func() {
			ui.Show(func() bool { return v.stateSig.Get().ShowClose() }, func() {
				b := v.ghostIconButton("close", uitext.Localize("关闭"), svgClose, 22, func() bool { return false })
				b.OnClick(func() {
					v.Dispatch(state.Event{Kind: state.EvClickClose})
				})
			})
		})
	})
}

func (v *ViewShell) ghostIconButton(key, label string, icon *ui.SVG, iconSize float32, disabled func() bool) ui.Element {
	b := ui.ButtonBase().Key(key).
		Label(label).
		Disabled(disabled).
		DimDisabled(false).
		Style(
			style.Width(iconBtnSize),
			style.Height(iconBtnSize),
			style.Radius(iconBtnSize/2),
			style.Justify(style.Center),
			style.Align(style.Center),
			style.BorderWidth(1.5),
			style.BorderColor(colTransparent),
			style.Hover(style.Background(colGhostHover)),
			style.Pressed(style.Background(colGhostPress)),
			style.Disabled(style.Opacity(0.40), style.Background(colTransparent)),
			style.FocusVisible(style.BorderWidth(1.5), style.BorderColor(colGhostFocus)),
		)
	b.Children(func() {
		ui.Icon(icon).Style(style.Width(iconSize), style.Height(iconSize), style.TextColor(colWhite))
	})
	return b
}

type bodyFormKey struct {
	screen   string
	editMode state.EditMode
	formGen  uint64
}

func (v *ViewShell) cardBody() {
	c := v.ctx
	ui.Column().Key("card_body").Style(style.Grow(1), style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		// Heading.
		ui.Column().Key("heading").Style(style.Width(style.Fill), style.Padding(14, 32, 0, 32), style.Align(style.Center)).Children(func() {
			ui.Text(func() string { return uitext.Localize(v.stateSig.Get().Title()) }).Key("title").
				Style(
					style.Font(uitext.Font()),
					style.FontSize(16),
					style.FontWeight(style.Bold),
					style.TextAlign(style.Center),
					style.TextColor(func() style.Color {
						hc, _ := v.preferences(c)
						if hc {
							return colBlack
						}
						return colText
					}),
				)
			ui.Show(func() bool { return v.stateSig.Get().Model.Subtitle != "" }, func() {
				ui.Box().Style(style.Height(2))
				ui.Text(func() string { return uitext.Localize(v.stateSig.Get().Model.Subtitle) }).Key("subtitle").
					Style(
						style.Font(uitext.Font()),
						style.FontSize(12),
						style.TextAlign(style.Center),
						style.TextColor(func() style.Color {
							hc, _ := v.preferences(c)
							if hc {
								return colBlack
							}
							return colMutedText
						}),
					)
			})
		})

		// Status chip (only visible when Status has non-whitespace text).
		ui.Show(func() bool { return strings.TrimSpace(v.stateSig.Get().Model.Status) != "" }, func() {
			ui.Box().Key("status_wrap").Style(style.Width(style.Fill), style.Padding(8, 32, 0, 32)).Children(func() {
				ui.ScrollView().Key("status_scroll").
					TrackScroll(v.statusScroll).
					Style(style.Width(style.Fill), style.MaxHeight(statusMaxH)).
					Children(func() {
						chip := ui.Box().Key("status_chip").
							Style(
								style.Width(style.Fill),
								style.Radius(14),
								style.Padding(7, 14),
								style.Dynamic(func() style.Attr {
									hc, _ := v.preferences(c)
									if hc {
										return style.Of(style.Background(colBlack), style.BorderWidth(1), style.BorderColor(colWhite))
									}
									return style.Background(colStatus)
								}),
							)
						chip.Children(func() {
							ui.Text(func() string { return uitext.Localize(v.stateSig.Get().Model.Status) }).Key("status").
								Label(uitext.Localize("登录状态")).
								Style(style.Font(uitext.Font()), style.FontSize(12.5), style.TextColor(colWhite))
						})
					})
			})
		})

		// Scrollable form body (344px centered column).
		ui.Box().Key("form_wrap").Style(style.Grow(1), style.Width(style.Fill), style.Padding(10, 24, 8, 24)).Children(func() {
			ui.ScrollView().Key("form_scroll").
				Label(uitext.Localize("登录表单")).
				TrackScroll(v.formScroll).
				Style(style.Width(style.Fill), style.Height(style.Fill)).
				Children(func() {
					ui.Column().Key("form_inner").Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
						ui.Column().Key("form_content").Style(style.Width(fieldWidth)).Children(func() {
							ui.DynamicOn(func() bodyFormKey {
								st := v.stateSig.Get()
								return bodyFormKey{
									screen:   st.Model.Screen,
									editMode: st.Form.EditMode,
									formGen:  st.FormGen,
								}
							}, func(k bodyFormKey) {
								switch k.screen {
								case "notice":
									v.noticeForm()
								case "accounts":
									if k.editMode != state.EditNone {
										v.accountEditForm()
									} else {
										v.accountsForm()
									}
								default:
									v.phoneForm(k.formGen)
								}
							})
						})
					})
				})
		})
	})
}

func (v *ViewShell) noticeForm() {
	c := v.ctx
	type indexedSection struct {
		idx int
		sec loginui.Section
	}
	sections := ui.NewMemoFunc(func() []indexedSection {
		raw := v.stateSig.Get().Model.Notice
		out := make([]indexedSection, len(raw))
		for i, sec := range raw {
			out[i] = indexedSection{idx: i, sec: sec}
		}
		return out
	}, nil)
	textCol := func() style.Color {
		hc, _ := v.preferences(c)
		if hc {
			return colBlack
		}
		return colText
	}
	ui.For(sections, func(item indexedSection) int { return item.idx }, func(item indexedSection) {
		if item.sec.Title != "" {
			ui.Text(uitext.Localize(item.sec.Title)).Key(fmt.Sprintf("notice_title_%d", item.idx)).
				Style(style.Font(uitext.Font()), style.FontSize(14), style.FontWeight(style.Bold), style.TextColor(textCol), style.Margin(10, 0, 8, 0))
		}
		if item.sec.Body != "" {
			ui.Text(uitext.Localize(item.sec.Body)).Key(fmt.Sprintf("notice_body_%d", item.idx)).
				Style(style.Font(uitext.Font()), style.FontSize(12.5), style.TextColor(textCol), style.Margin(4, 0, 8, 0))
		}
	})
}

type loginTabMatch struct{}

func (v *ViewShell) phoneForm(formGen uint64) {
	c := v.ctx
	ui.Show(func() bool { return v.stateSig.Get().ShowLoginTabs() }, func() {
		v.loginTabSwitcher()
	})
	ui.DynamicOn(func() state.LoginTab {
		return v.stateSig.Get().Form.Tab
	}, func(tab state.LoginTab) {
		ui.Column().Key("login_tab_body").Style(
			style.Width(fieldWidth),
			style.Dynamic(func() style.Attr {
				if c.Preferences().ReduceMotion {
					return style.Attr{}
				}
				return style.Of(
					style.Enter(style.Opacity(0), style.Y(6)),
					style.Exit(style.Opacity(0)),
					ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: ui.Animation{Duration: 180 * time.Millisecond}, ExitDuration: 110 * time.Millisecond}),
				)
			}),
		).Children(func() {
			if tab == state.TabPassword {
				v.passwordInputs(formGen)
			} else {
				v.smsInputs(formGen)
			}
		})
	})
}

func (v *ViewShell) loginTabSwitcher() {
	c := v.ctx
	disabledFn := func() bool { return !v.stateSig.Get().CanAct() }
	ui.Row().Key("login_tabs").Role(ui.RoleTabList).Label(uitext.Localize("登录方式")).Style(
		style.Width(fieldWidth),
		style.Height(tabBarHeight),
		style.Radius(tabBarHeight/2),
		style.Padding(3),
		style.Gap(4),
		style.Margin(0, 0, 10, 0),
		style.Align(style.Center),
		style.Dynamic(func() style.Attr {
			hc, _ := v.preferences(c)
			if hc {
				return style.Of(style.Background(colWhite), style.BorderWidth(1.5), style.BorderColor(colBlack))
			}
			return style.Background(colTabTrackBg)
		}),
	).Children(func() {
		tabs := []struct {
			key, label string
			tab        state.LoginTab
		}{
			{"tab_sms", uitext.Localize("短信验证码"), state.TabSMS},
			{"tab_password", uitext.Localize("密码登录"), state.TabPassword},
		}
		for _, item := range tabs {
			item := item
			selectedFn := func() bool { return v.stateSig.Get().Form.Tab == item.tab }
			b := ui.ButtonBase().Key(item.key).
				Role(ui.RoleTab).
				Label(item.label).
				Checked(selectedFn).
				Disabled(disabledFn).
				DimDisabled(false).
				Style(
					style.Grow(1),
					style.Basis(0),
					style.Height(tabBarHeight-6),
					style.Radius((tabBarHeight-6)/2),
					style.Justify(style.Center),
					style.Align(style.Center),
					style.FocusVisible(style.BorderWidth(1.5), style.BorderColor(colInputFocus)),
				)
			b.Children(func() {
				ui.Show(selectedFn, func() {
					pillAttrs := []style.Attr{
						style.Position(style.Absolute),
						style.Width(style.Fill),
						style.Height(style.Fill),
						style.Radius((tabBarHeight - 6) / 2),
						style.Dynamic(func() style.Attr {
							hc, _ := v.preferences(c)
							if hc {
								return style.Of(style.Background(colBlack), style.BorderWidth(1), style.BorderColor(colBlack))
							}
							return style.Of(
								style.Background(colTabActiveBg),
								style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 4, Spread: 0, Color: style.RGBA(0, 0, 0, 0.12)}),
							)
						}),
						style.Dynamic(func() style.Attr {
							if c.Preferences().ReduceMotion {
								return style.Attr{}
							}
							return ui.Animate(&ui.Transition{
								Match:     loginTabMatch{},
								Position:  true,
								Size:      true,
								Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.08}},
							})
						}),
					}
					ui.Box().Key("login_tab_pill").Style(pillAttrs...).PassThrough(true)
				})
				ui.Text(item.label).Style(
					style.Font(uitext.Font()),
					style.FontSize(13),
					style.FontWeight(style.Bold),
					style.SingleLine(true),
					style.TextColor(func() style.Color {
						hc, _ := v.preferences(c)
						sel := selectedFn()
						if hc {
							if sel {
								return colWhite
							}
							return colBlack
						}
						if sel {
							return colTabActiveText
						}
						return colTabIdleText
					}),
				).PassThrough(true)
			}).OnClick(func() {
				v.Dispatch(state.Event{Kind: state.EvSelectTab, Tab: item.tab})
			})
		}
	})
}

func (v *ViewShell) smsInputs(formGen uint64) {
	c := v.ctx
	canAct := func() bool { return v.stateSig.Get().CanAct() }
	disabledFn := func() bool { return !v.stateSig.Get().CanAct() }
	textCol := func() style.Color {
		hc, _ := v.preferences(c)
		if hc {
			return colBlack
		}
		return colText
	}
	borderCol := func() style.Color {
		hc, _ := v.preferences(c)
		if hc {
			return colBlack
		}
		return colInputBorder
	}

	var phoneInput, captchaInput *ui.TextInputElement

	// Phone pill input with "+86" prefix.
	phoneFocused := ui.NewSignal(false)
	phoneShell := ui.Row().Key("phone_group").
		Label(uitext.Localize("手机号")).
		Style(
			style.Width(fieldWidth),
			style.Height(fieldHeight),
			style.Radius(14),
			style.Background(func() style.Color {
				hc, _ := v.preferences(c)
				if hc {
					return colWhite
				}
				return colInputBg
			}),
			style.BorderWidth(1.5),
			style.Align(style.Center),
			style.Margin(0, 0, 10, 0),
			style.Dynamic(func() style.Attr {
				bc := borderCol()
				if phoneFocused.Get() || v.stateSig.Get().Form.Focused == state.FocusPhone {
					bc = colInputFocus
				}
				if !canAct() {
					return style.Of(style.BorderColor(bc), style.Opacity(0.55))
				}
				return style.Of(style.BorderColor(bc), style.Opacity(1))
			}),
		)
	phoneShell.Children(func() {
		ui.Box().Style(style.Width(22))
		ui.Text("+86").Style(style.Font(uitext.Font()), style.FontSize(15), style.FontWeight(style.Bold), style.TextColor(textCol), style.SingleLine(true), style.NoShrink(true))
		ui.Box().Style(style.Width(14))
		ui.Box().Style(style.Width(2), style.Height(24), style.Radius(1), style.Background(borderCol), style.NoShrink(true))
		ui.Box().Style(style.Width(14))

		phoneInput = ui.TextInput(v.phoneSig).
			Placeholder(uitext.Localize("请输入手机号")).
			MaxLength(11).
			Keyboard(ui.KeyboardPhone).
			OnSubmit(func() {
				if !v.composing {
					v.Dispatch(state.Event{Kind: state.EvPressEnter})
				}
			})
		phoneInput.Key(fmt.Sprintf("phone-%d", formGen)).
			Label(uitext.Localize("请输入手机号")).
			Style(
				style.PlaceholderColor(colMutedText),
				style.Font(uitext.Font()),
				style.FontSize(15),
				style.FontWeight(600),
				style.TextColor(textCol),
				style.Background(colTransparent),
				style.BorderWidth(0),
				style.BorderColor(colTransparent),
				style.Padding(0, 0),
				style.Grow(1),
				style.Height(fieldHeight-6),
			).
			Disabled(disabledFn).
			DimDisabled(false).
			OnChange(func() {
				val := v.phoneSig.Peek()
				if val != v.State.Form.Phone {
					v.Dispatch(state.Event{Kind: state.EvSetPhone, Text: val})
				}
			}).
			OnFocus(func(focused bool) {
				phoneFocused.Set(focused)
				if focused {
					s, e := phoneInput.TextSelection()
					v.State.Form.Focused = state.FocusPhone
					v.State.Form.PhoneSel = state.Selection{Start: s, End: e}
				}
			})
		ui.Box().Style(style.Width(22))
	})

	// Captcha pill input with embedded SMS button.
	captchaFocused := ui.NewSignal(false)
	captchaShell := ui.Row().Key("captcha_group").
		Label(uitext.Localize("验证码")).
		Style(
			style.Width(fieldWidth),
			style.Height(fieldHeight),
			style.Radius(14),
			style.Background(func() style.Color {
				hc, _ := v.preferences(c)
				if hc {
					return colWhite
				}
				return colInputBg
			}),
			style.BorderWidth(1.5),
			style.Align(style.Center),
			style.Margin(0, 0, 14, 0),
			style.Dynamic(func() style.Attr {
				bc := borderCol()
				if captchaFocused.Get() || v.stateSig.Get().Form.Focused == state.FocusCaptcha {
					bc = colInputFocus
				}
				if !canAct() {
					return style.Of(style.BorderColor(bc), style.Opacity(0.55))
				}
				return style.Of(style.BorderColor(bc), style.Opacity(1))
			}),
		)
	captchaShell.Children(func() {
		ui.Box().Style(style.Width(22))
		captchaInput = ui.TextInput(v.captchaSig).
			Placeholder(uitext.Localize("请输入验证码")).
			MaxLength(8).
			Keyboard(ui.KeyboardNumber).
			OnSubmit(func() {
				if !v.composing {
					v.Dispatch(state.Event{Kind: state.EvPressEnter})
				}
			})
		captchaInput.Key(fmt.Sprintf("captcha-%d", formGen)).
			Label(uitext.Localize("请输入验证码")).
			Style(
				style.PlaceholderColor(colMutedText),
				style.Font(uitext.Font()),
				style.FontSize(15),
				style.FontWeight(600),
				style.TextColor(textCol),
				style.Background(colTransparent),
				style.BorderWidth(0),
				style.BorderColor(colTransparent),
				style.Padding(0, 0),
				style.Grow(1),
				style.Height(fieldHeight-6),
			).
			Disabled(disabledFn).
			DimDisabled(false).
			OnChange(func() {
				val := v.captchaSig.Peek()
				if val != v.State.Form.Captcha {
					v.Dispatch(state.Event{Kind: state.EvSetCaptcha, Text: val})
				}
			}).
			OnFocus(func(focused bool) {
				captchaFocused.Set(focused)
				if focused {
					s, e := captchaInput.TextSelection()
					v.State.Form.Focused = state.FocusCaptcha
					v.State.Form.CaptchaSel = state.Selection{Start: s, End: e}
				}
			})

		smsBtn := v.linkButton(
			"send_sms",
			func() string { return smsCaption(v.stateSig.Get().SMSLabel()) },
			120,
			36,
			func() bool { return !v.stateSig.Get().CanSendSMS() },
		)
		smsBtn.OnClick(func() {
			v.Dispatch(state.Event{Kind: state.EvClickSendSMS})
		})
		ui.Box().Style(style.Width(10))
	})

	v.phoneEl = phoneInput
	v.captchaEl = captchaInput
	ui.OnCleanup(func() {
		if v.phoneEl == phoneInput {
			v.phoneEl = nil
		}
		if v.captchaEl == captchaInput {
			v.captchaEl = nil
		}
		v.composing = false
	})

	ui.Watch(func() bool {
		return phoneInput.Composing() || captchaInput.Composing()
	}, func(comp, _ bool) {
		v.composing = comp
	})

	type restoreReq struct {
		focus state.FocusTarget
		sel   bool
	}
	ui.Watch(func() restoreReq {
		st := v.stateSig.Get()
		return restoreReq{focus: st.RestoreFocus, sel: st.RestoreSelection}
	}, func(req, _ restoreReq) {
		if req.focus == state.FocusNone && !req.sel {
			return
		}
		st := v.stateSig.Peek()
		switch req.focus {
		case state.FocusPhone:
			phoneInput.Focus()
			if req.sel {
				phoneInput.SetTextSelection(st.Form.PhoneSel.Start, st.Form.PhoneSel.End)
			}
			v.Dispatch(state.Event{Kind: state.EvConsumeRestore})
		case state.FocusCaptcha:
			captchaInput.Focus()
			if req.sel {
				captchaInput.SetTextSelection(st.Form.CaptchaSel.Start, st.Form.CaptchaSel.End)
			}
			v.Dispatch(state.Event{Kind: state.EvConsumeRestore})
		default:
			if req.sel {
				phoneInput.SetTextSelection(st.Form.PhoneSel.Start, st.Form.PhoneSel.End)
				captchaInput.SetTextSelection(st.Form.CaptchaSel.Start, st.Form.CaptchaSel.End)
				v.Dispatch(state.Event{Kind: state.EvConsumeRestore})
			}
		}
	})
}

// MyGo 的单行输入框会将换行转为空格，需要在默认粘贴之前处理整行复制。
func credentialPaste(input *ui.TextInputElement, value *ui.Signal[string]) func(string) bool {
	return func(text string) bool {
		start, end := input.TextSelection()
		line := state.CredentialPaste(value.Peek(), state.Selection{Start: start, End: end}, text)
		if line == text {
			return false
		}
		if line != "" {
			input.ReplaceText(start, end, line)
		}
		return true
	}
}

func (v *ViewShell) passwordInputs(formGen uint64) {
	c := v.ctx
	canAct := func() bool { return v.stateSig.Get().CanAct() }
	disabledFn := func() bool { return !v.stateSig.Get().CanAct() }
	textCol := func() style.Color {
		hc, _ := v.preferences(c)
		if hc {
			return colBlack
		}
		return colText
	}
	borderCol := func() style.Color {
		hc, _ := v.preferences(c)
		if hc {
			return colBlack
		}
		return colInputBorder
	}

	var accountInput, passwordInput *ui.TextInputElement

	accountPlaceholder := uitext.Localize("请输入手机号")
	if v.stateSig.Peek().Model.CanAccountPassword {
		accountPlaceholder = uitext.Localize("请输入手机号或老虎账号")
	}

	// Account / Phone pill input.
	accountFocused := ui.NewSignal(false)
	accountShell := ui.Row().Key("account_group").
		Label(uitext.Localize("账号")).
		Style(
			style.Width(fieldWidth),
			style.Height(fieldHeight),
			style.Radius(14),
			style.Background(func() style.Color {
				hc, _ := v.preferences(c)
				if hc {
					return colWhite
				}
				return colInputBg
			}),
			style.BorderWidth(1.5),
			style.Align(style.Center),
			style.Margin(0, 0, 10, 0),
			style.Dynamic(func() style.Attr {
				bc := borderCol()
				if accountFocused.Get() || v.stateSig.Get().Form.Focused == state.FocusAccount {
					bc = colInputFocus
				}
				if !canAct() {
					return style.Of(style.BorderColor(bc), style.Opacity(0.55))
				}
				return style.Of(style.BorderColor(bc), style.Opacity(1))
			}),
		)
	accountShell.Children(func() {
		ui.Box().Style(style.Width(22))
		accountInput = ui.TextInput(v.accountSig).
			Placeholder(accountPlaceholder).
			MaxLength(loginui.MaxCredentialBytes).
			OnSubmit(func() {
				if !v.composing {
					v.Dispatch(state.Event{Kind: state.EvPressEnter})
				}
			})
		accountInput.OnPaste(credentialPaste(accountInput, v.accountSig))
		accountInput.Key(fmt.Sprintf("account-%d", formGen)).
			Label(accountPlaceholder).
			Style(
				style.PlaceholderColor(colMutedText),
				style.Font(uitext.Font()),
				style.FontSize(15),
				style.FontWeight(600),
				style.TextColor(textCol),
				style.Background(colTransparent),
				style.BorderWidth(0),
				style.BorderColor(colTransparent),
				style.Padding(0, 0),
				style.Grow(1),
				style.Height(fieldHeight-6),
			).
			Disabled(disabledFn).
			DimDisabled(false).
			OnChange(func() {
				val := v.accountSig.Peek()
				if val != v.State.Form.Account {
					v.Dispatch(state.Event{Kind: state.EvSetAccount, Text: val})
				}
			}).
			OnFocus(func(focused bool) {
				accountFocused.Set(focused)
				if focused {
					s, e := accountInput.TextSelection()
					v.State.Form.Focused = state.FocusAccount
					v.State.Form.AccountSel = state.Selection{Start: s, End: e}
				}
			})
		ui.Box().Style(style.Width(22))
	})

	// Password pill input with inline visibility toggle.
	passwordFocused := ui.NewSignal(false)
	passwordShell := ui.Row().Key("password_group").
		Label(uitext.Localize("密码")).
		Style(
			style.Width(fieldWidth),
			style.Height(fieldHeight),
			style.Radius(14),
			style.Background(func() style.Color {
				hc, _ := v.preferences(c)
				if hc {
					return colWhite
				}
				return colInputBg
			}),
			style.BorderWidth(1.5),
			style.Align(style.Center),
			style.Margin(0, 0, 14, 0),
			style.Dynamic(func() style.Attr {
				bc := borderCol()
				if passwordFocused.Get() || v.stateSig.Get().Form.Focused == state.FocusPassword {
					bc = colInputFocus
				}
				if !canAct() {
					return style.Of(style.BorderColor(bc), style.Opacity(0.55))
				}
				return style.Of(style.BorderColor(bc), style.Opacity(1))
			}),
		)
	passwordShell.Children(func() {
		ui.Box().Style(style.Width(22))
		passwordInput = ui.TextInput(v.passwordSig).
			Password(func() bool { return !v.passwordVisibleSig.Get() }).
			Placeholder(uitext.Localize("请输入密码")).
			MaxLength(loginui.MaxCredentialBytes).
			OnSubmit(func() {
				if !v.composing {
					v.Dispatch(state.Event{Kind: state.EvPressEnter})
				}
			})
		passwordInput.OnPaste(credentialPaste(passwordInput, v.passwordSig))
		passwordInput.Key(fmt.Sprintf("password-%d", formGen)).
			Label(uitext.Localize("请输入密码")).
			Style(
				style.PlaceholderColor(colMutedText),
				style.Font(uitext.Font()),
				style.FontSize(15),
				style.FontWeight(600),
				style.TextColor(textCol),
				style.Background(colTransparent),
				style.BorderWidth(0),
				style.BorderColor(colTransparent),
				style.Padding(0, 0),
				style.Grow(1),
				style.Height(fieldHeight-6),
			).
			Disabled(disabledFn).
			DimDisabled(false).
			OnChange(func() {
				val := v.passwordSig.Peek()
				if val != v.State.Form.Password {
					v.Dispatch(state.Event{Kind: state.EvSetPassword, Text: val})
				}
			}).
			OnFocus(func(focused bool) {
				passwordFocused.Set(focused)
				if focused {
					s, e := passwordInput.TextSelection()
					v.State.Form.Focused = state.FocusPassword
					v.State.Form.PasswordSel = state.Selection{Start: s, End: e}
				}
			})

		toggleLabel := func() string {
			if v.passwordVisibleSig.Get() {
				return uitext.Localize("隐藏密码")
			}
			return uitext.Localize("显示密码")
		}
		toggleBtn := ui.ButtonBase().Key("toggle_password").
			Label(toggleLabel).
			Disabled(disabledFn).
			DimDisabled(false).
			Style(
				style.Width(36),
				style.Height(36),
				style.Radius(18),
				style.Justify(style.Center),
				style.Align(style.Center),
				style.NoShrink(true),
				style.BorderWidth(1.5),
				style.BorderColor(colTransparent),
				style.Hover(style.Background(colLinkHoverBg)),
				style.Disabled(style.Opacity(0.45)),
				style.FocusVisible(style.BorderWidth(1.5), style.BorderColor(colInputFocus)),
			)
		toggleBtn.Children(func() {
			ui.DynamicOn(v.passwordVisibleSig.Get, func(visible bool) {
				icon := svgEyeClosed
				if visible {
					icon = svgEyeOpen
				}
				ui.Icon(icon).Style(style.Width(18), style.Height(18), style.TextColor(textCol))
			})
		}).OnClick(func() {
			v.Dispatch(state.Event{Kind: state.EvTogglePasswordVisible})
		})
		ui.Box().Style(style.Width(10))
	})

	v.accountEl = accountInput
	v.passwordEl = passwordInput
	ui.OnCleanup(func() {
		if v.accountEl == accountInput {
			v.accountEl = nil
		}
		if v.passwordEl == passwordInput {
			v.passwordEl = nil
		}
		v.composing = false
	})

	ui.Watch(func() bool {
		return accountInput.Composing() || passwordInput.Composing()
	}, func(comp, _ bool) {
		v.composing = comp
	})

	type restoreReq struct {
		focus state.FocusTarget
		sel   bool
	}
	ui.Watch(func() restoreReq {
		st := v.stateSig.Get()
		return restoreReq{focus: st.RestoreFocus, sel: st.RestoreSelection}
	}, func(req, _ restoreReq) {
		if req.focus == state.FocusNone && !req.sel {
			return
		}
		st := v.stateSig.Peek()
		switch req.focus {
		case state.FocusAccount:
			accountInput.Focus()
			if req.sel {
				accountInput.SetTextSelection(st.Form.AccountSel.Start, st.Form.AccountSel.End)
			}
			v.Dispatch(state.Event{Kind: state.EvConsumeRestore})
		case state.FocusPassword:
			passwordInput.Focus()
			if req.sel {
				passwordInput.SetTextSelection(st.Form.PasswordSel.Start, st.Form.PasswordSel.End)
			}
			v.Dispatch(state.Event{Kind: state.EvConsumeRestore})
		default:
			if req.sel {
				accountInput.SetTextSelection(st.Form.AccountSel.Start, st.Form.AccountSel.End)
				passwordInput.SetTextSelection(st.Form.PasswordSel.Start, st.Form.PasswordSel.End)
				v.Dispatch(state.Event{Kind: state.EvConsumeRestore})
			}
		}
	})
}

func (v *ViewShell) accountsForm() {
	accounts := ui.NewMemoFunc(func() []loginui.Account {
		return v.stateSig.Get().Model.Accounts
	}, nil)
	disabledFn := func() bool { return !v.stateSig.Get().CanAct() }

	ui.ScrollView().Key("accounts_scroll").
		Label(uitext.Localize("保存的账号")).
		TrackScroll(v.accountsScroll).
		Style(style.Width(style.Fill), style.MaxHeight(accountsMaxH)).
		Children(func() {
			ui.Column().Key("accounts_list").Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				ui.For(accounts, func(acc loginui.Account) string { return acc.ID }, func(acc loginui.Account) {
					v.accountItem(acc, disabledFn)
				})
			})
		})

	toolsDisabled := func() bool {
		st := v.stateSig.Get()
		return !st.CanAct() || st.SelectedAccount() == nil
	}
	ui.Row().Key("accounts_tools").Style(style.Width(style.Fill), style.Justify(style.Center), style.Gap(8), style.Margin(8, 0, 0, 0)).Children(func() {
		renameBtn := v.linkButton("rename", func() string { return uitext.Localize("重命名") }, 0, 32, toolsDisabled)
		renameBtn.OnClick(func() {
			v.Dispatch(state.Event{Kind: state.EvBeginRename})
		})
		deleteBtn := v.linkButton("delete", func() string { return uitext.Localize("删除账号") }, 0, 32, toolsDisabled)
		deleteBtn.OnClick(func() {
			v.Dispatch(state.Event{Kind: state.EvBeginDelete})
		})
	})
}

func (v *ViewShell) accountItem(acc loginui.Account, disabled func() bool) {
	c := v.ctx
	acc.MaskedPhone = uitext.Localize(acc.MaskedPhone)
	accessLabel := strings.TrimSpace(acc.Label + " " + acc.MaskedPhone)
	isSelected := func() bool {
		return v.stateSig.Get().Model.SelectedAccountID == acc.ID
	}
	colors := func() (bg, border, fg style.Color) {
		selected := isSelected()
		hc, _ := v.preferences(c)
		bg, border, fg = colInputBg, colInputBorder, colText
		if selected {
			bg, border, fg = colAccBg, colInputFocus, colAccSelText
		}
		if hc {
			if selected {
				bg, border, fg = colWhite, colBlack, colBlack
			} else {
				bg, border, fg = colBlack, colWhite, colWhite
			}
		}
		return bg, border, fg
	}

	hovered := ui.NewSignal(false)
	b := ui.ButtonBase().Key("account_" + acc.ID).
		Label(accessLabel).
		Disabled(disabled).
		DimDisabled(false).
		OnHover(func(in bool) { hovered.Set(in) })
	b.Style(
		style.Width(style.Fill),
		style.MinHeight(70),
		style.Radius(18),
		style.Padding(11, 14),
		style.BorderWidth(2),
		style.Dynamic(func() style.Attr {
			bg, border, _ := colors()
			selected := isSelected()
			hc, _ := v.preferences(c)
			dis := disabled()
			if !selected && !dis && hovered.Get() && !hc {
				bg = colAccHover
				border = colAccHover
			}
			if dis {
				return style.Of(style.Background(bg), style.BorderColor(border), style.Opacity(0.55))
			}
			return style.Of(style.Background(bg), style.BorderColor(border), style.Opacity(1))
		}),
		style.FocusVisible(style.BorderWidth(2), style.BorderColor(colPrimaryBorder)),
	)
	b.Children(func() {
		fgColor := func() style.Color {
			_, _, fg := colors()
			return fg
		}
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			// Avatar circle.
			ui.Box().Style(style.Width(44), style.Height(44), style.Radius(22), style.Background(colAccAvatarBg), style.Justify(style.Center), style.Align(style.Center), style.NoShrink(true)).Children(func() {
				ui.Icon(svgUser).Style(style.Width(20), style.Height(20), style.TextColor(colWhite))
			})
			// Vertical divider.
			ui.Box().Style(
				style.Width(2),
				style.Height(38),
				style.Radius(1),
				style.Margin(0, 14),
				style.Background(func() style.Color { return fgColor().Alpha(0.30) }),
				style.NoShrink(true),
			)
			// Name + MaskedPhone.
			ui.Column().Style(style.Grow(1)).Children(func() {
				ui.Text(acc.Label).Style(
					style.Font(uitext.Font()),
					style.FontSize(16),
					style.FontWeight(style.Bold),
					style.TextColor(fgColor),
					style.SingleLine(true),
					style.Ellipsis("…"),
				)
				if acc.MaskedPhone != "" {
					ui.Text(acc.MaskedPhone).Style(
						style.Font(uitext.Font()),
						style.FontSize(12.5),
						style.FontWeight(600),
						style.TextColor(func() style.Color { return fgColor().Alpha(0.80) }),
						style.Margin(3, 0, 0, 0),
						style.SingleLine(true),
						style.Ellipsis("…"),
					)
				}
			})
			ui.Text(uitext.Localize("本机")).Style(
				style.Font(uitext.Font()),
				style.FontSize(11),
				style.TextColor(func() style.Color { return fgColor().Alpha(0.70) }),
				style.Margin(0, 0, 0, 8),
				style.SingleLine(true),
				style.NoShrink(true),
			)
		})
	})
	b.OnClick(func() {
		v.Dispatch(state.Event{Kind: state.EvSelectAccount, AccountID: acc.ID})
	})
}

func (v *ViewShell) accountEditForm() {
	c := v.ctx
	stInit := v.stateSig.Peek()
	acc := stInit.EditingAccount()
	if acc == nil {
		c.Post(func() {
			v.Dispatch(state.Event{Kind: state.EvCancelEdit})
		})
		return
	}
	deletion := stInit.Form.EditMode == state.EditDelete
	disabledFn := func() bool { return !v.stateSig.Get().CanAct() }
	textCol := func() style.Color {
		hc, _ := v.preferences(c)
		if hc {
			return colBlack
		}
		return colText
	}
	borderCol := func() style.Color {
		hc, _ := v.preferences(c)
		if hc {
			return colBlack
		}
		return colInputBorder
	}

	heading := uitext.Localize("修改账号名称")
	if deletion {
		heading = uitext.Localize("删除本机保存的账号？")
	}
	ui.Text(heading).Key("edit_heading").Style(
		style.Font(uitext.Font()),
		style.FontSize(14),
		style.FontWeight(style.Bold),
		style.TextColor(textCol),
		style.Margin(2, 0, 4, 0),
	)

	summary := acc.Label
	if acc.MaskedPhone != "" {
		summary = acc.Label + " · " + uitext.Localize(acc.MaskedPhone)
	}
	ui.Text(summary).Key("edit_summary").Style(
		style.Font(uitext.Font()),
		style.FontSize(12.5),
		style.TextColor(textCol),
		style.Margin(0, 0, 10, 0),
	)

	if !deletion {
		renameFocused := ui.NewSignal(false)
		var labelIn *ui.TextInputElement
		shell := ui.Row().Key("rename_group").
			Label(uitext.Localize("账号名称")).
			Style(
				style.Width(fieldWidth),
				style.Height(fieldHeight),
				style.Radius(14),
				style.Background(func() style.Color {
					hc, _ := v.preferences(c)
					if hc {
						return colWhite
					}
					return colInputBg
				}),
				style.BorderWidth(1.5),
				style.Align(style.Center),
				style.Margin(0, 0, 12, 0),
				style.BorderColor(func() style.Color {
					if renameFocused.Get() || v.stateSig.Get().Form.Focused == state.FocusRename {
						return colInputFocus
					}
					return borderCol()
				}),
			)
		shell.Children(func() {
			ui.Box().Style(style.Width(22))
			labelIn = ui.TextInput(v.renameSig).
				Placeholder(uitext.Localize("账号名称")).
				MaxLength(32).
				OnSubmit(func() {
					if !v.composing {
						v.Dispatch(state.Event{Kind: state.EvConfirmRename})
					}
				})
			labelIn.Key("account_label").
				Label(uitext.Localize("账号名称")).
				Style(
					style.PlaceholderColor(colMutedText),
					style.Font(uitext.Font()),
					style.FontSize(15),
					style.FontWeight(600),
					style.TextColor(textCol),
					style.Background(colTransparent),
					style.BorderWidth(0),
					style.BorderColor(colTransparent),
					style.Padding(0, 0),
					style.Grow(1),
					style.Height(fieldHeight-6),
				).
				Disabled(disabledFn).
				DimDisabled(false).
				OnChange(func() {
					draft := v.renameSig.Peek()
					if draft != v.State.Form.RenameDraft {
						v.Dispatch(state.Event{Kind: state.EvSetRenameDraft, Text: draft})
					}
				}).
				OnFocus(func(focused bool) {
					renameFocused.Set(focused)
					if focused {
						s, e := labelIn.TextSelection()
						v.State.Form.Focused = state.FocusRename
						v.State.Form.RenameSel = state.Selection{Start: s, End: e}
					}
				})
			ui.Box().Style(style.Width(22))
		})

		v.renameEl = labelIn
		ui.OnCleanup(func() {
			if v.renameEl == labelIn {
				v.renameEl = nil
			}
			v.composing = false
		})
		ui.Watch(labelIn.Composing, func(comp, _ bool) {
			v.composing = comp
		})
		type restoreReq struct {
			focus state.FocusTarget
			sel   bool
		}
		ui.Watch(func() restoreReq {
			st := v.stateSig.Get()
			return restoreReq{focus: st.RestoreFocus, sel: st.RestoreSelection}
		}, func(req, _ restoreReq) {
			if req.focus != state.FocusRename {
				return
			}
			st := v.stateSig.Peek()
			labelIn.Focus()
			if req.sel {
				labelIn.SetTextSelection(st.Form.RenameSel.Start, st.Form.RenameSel.End)
			}
			v.Dispatch(state.Event{Kind: state.EvConsumeRestore})
		})
	}

	confirmKey, confirmLabel := "confirm_rename", uitext.Localize("保存名称")
	if deletion {
		confirmKey, confirmLabel = "confirm_delete", uitext.Localize("确认删除")
	}
	ui.Row().Key("confirm_row").Style(style.Width(style.Fill), style.Height(secondaryHeight)).Children(func() {
		confirmBtn := v.secondaryButton(confirmKey, confirmLabel, disabledFn)
		confirmBtn.OnClick(func() {
			if deletion {
				v.Dispatch(state.Event{Kind: state.EvConfirmDelete})
			} else {
				v.Dispatch(state.Event{Kind: state.EvConfirmRename})
			}
		})
	})
	ui.Box().Style(style.Height(6))
	ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center)).Children(func() {
		cancelBtn := v.linkButton("cancel_edit", func() string { return uitext.Localize("取消") }, 0, 32, func() bool { return false })
		cancelBtn.OnClick(func() {
			v.Dispatch(state.Event{Kind: state.EvCancelEdit})
		})
	})
}

func (v *ViewShell) cardFooter() {
	disabledFn := func() bool { return !v.stateSig.Get().CanAct() }
	ui.Column().Key("footer").
		Label(uitext.Localize("登录操作")).
		Style(style.Width(style.Fill), style.Height(footerHeight+footerInset), style.Padding(0, 0, footerInset, 0), style.Align(style.Center)).
		Children(func() {
			ui.Column().Key("footer_inner").Style(style.Width(fieldWidth), style.Height(footerHeight)).Children(func() {
				// Row 1: Primary action pill (52px).
				prim := v.primaryButton(
					"primary",
					func() string { return uitext.Localize(v.stateSig.Get().PrimaryLabel()) },
					func() bool { return !v.stateSig.Get().CanPrimary() },
				)
				prim.OnClick(func() {
					v.Dispatch(state.Event{Kind: state.EvClickPrimary})
				})

				ui.Box().Style(style.Height(12))

				// Row 2: Secondary pills (44px), split 50/50 when both visible.
				ui.Row().Key("secondary_row").Style(style.Width(style.Fill), style.Height(secondaryHeight), style.Gap(10)).Children(func() {
					ui.Show(func() bool { return v.stateSig.Get().ShowOtherAccount() }, func() {
						otherBtn := v.secondaryButton("other_account", uitext.Localize("其他账号"), disabledFn)
						otherBtn.OnClick(func() {
							v.Dispatch(state.Event{Kind: state.EvClickOtherAccount})
						})
					})
					ui.Show(func() bool { return v.stateSig.Get().ShowOfficial() }, func() {
						offBtn := v.secondaryButton("official", uitext.Localize("使用官方启动器"), disabledFn)
						offBtn.OnClick(func() {
							v.Dispatch(state.Event{Kind: state.EvClickOfficial})
						})
					})
				})

				ui.Box().Style(style.Height(10))

				// Row 3: Remember checkbox (26px, visible on phone screen only).
				ui.Row().Key("remember_row").Style(style.Width(style.Fill), style.Height(rememberHeight), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
					ui.Show(func() bool { return v.stateSig.Get().ShowRemember() }, func() {
						v.rememberCheckbox(disabledFn)
					})
				})
			})
		})
}

func (v *ViewShell) primaryButton(key string, label func() string, disabled func() bool) ui.Element {
	c := v.ctx
	hovered := ui.NewSignal(false)
	pressed := ui.NewSignal(false)
	b := ui.ButtonBase().Key(key).
		Label(label).
		Disabled(disabled).
		DimDisabled(false).
		OnHover(func(in bool) { hovered.Set(in) }).
		OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				pressed.Set(true)
			case ui.PointerRelease, ui.PointerCancel:
				pressed.Set(false)
			}
		}).
		Style(
			style.Width(style.Fill),
			style.Height(primaryHeight),
			style.Radius(primaryHeight/2),
			style.Padding(3),
			style.BorderWidth(1),
			style.Dynamic(func() style.Attr {
				hc, _ := v.preferences(c)
				dis := disabled()
				ringBg, ringBorder := colPrimaryRingBg, colPrimaryRingBd
				if dis {
					ringBg, ringBorder = colTransparent, colTransparent
				}
				if hc {
					ringBg, ringBorder = colWhite, colBlack
				}
				return style.Of(style.Background(ringBg), style.BorderColor(ringBorder))
			}),
		)

	b.Children(func() {
		inner := ui.Box().Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Radius((primaryHeight-6)/2),
			style.Justify(style.Center),
			style.Align(style.Center),
			style.Dynamic(func() style.Attr {
				hc, _ := v.preferences(c)
				dis := disabled()
				if hc && !dis {
					return style.Of(style.Background(colBlack), style.BorderWidth(2), style.BorderColor(colWhite))
				}
				var base style.Attr
				switch {
				case dis:
					base = style.Of(style.Background(colPrimaryDisBg), style.BorderWidth(1.2), style.BorderColor(colPrimaryDisBg))
				case pressed.Get():
					base = style.Of(style.Background(colPrimaryPress), style.BorderWidth(1.2), style.BorderColor(colPrimaryBorder))
				case hovered.Get():
					base = style.Of(style.Background(colPrimaryTop), style.BorderWidth(1.2), style.BorderColor(colInputFocus))
				default:
					base = style.Of(ui.GradientFill(ui.LinearGradient{From: colPrimaryTop, To: colPrimaryBot, Angle: 90}), style.BorderWidth(1.2), style.BorderColor(colPrimaryBorder))
				}
				if b.FocusVisible() {
					return style.Of(base, style.BorderWidth(2), style.BorderColor(colPrimaryText))
				}
				return base
			}),
		)
		inner.Children(func() {
			ui.Text(label).Style(
				style.Font(uitext.Font()),
				style.FontSize(16),
				style.FontWeight(style.Bold),
				style.SingleLine(true),
				style.TextColor(func() style.Color {
					hc, _ := v.preferences(c)
					dis := disabled()
					if dis {
						return colPrimaryDisTxt
					}
					if hc {
						return colWhite
					}
					return colPrimaryText
				}),
			)
		})
	})
	return b
}

func (v *ViewShell) secondaryButton(key, label string, disabled func() bool) ui.Element {
	c := v.ctx
	hovered := ui.NewSignal(false)
	pressed := ui.NewSignal(false)
	b := ui.ButtonBase().Key(key).
		Label(label).
		Disabled(disabled).
		DimDisabled(false).
		OnHover(func(in bool) { hovered.Set(in) }).
		OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				pressed.Set(true)
			case ui.PointerRelease, ui.PointerCancel:
				pressed.Set(false)
			}
		}).
		Style(
			style.Grow(1),
			style.Height(secondaryHeight),
			style.Radius(14),
			style.Padding(4, 14),
			style.Justify(style.Center),
			style.Align(style.Center),
			style.BorderWidth(2),
			style.Dynamic(func() style.Attr {
				hc, _ := v.preferences(c)
				dis := disabled()
				if hc {
					if dis {
						return style.Of(style.Background(colWhite), style.BorderColor(colBlack), style.Opacity(0.55))
					}
					return style.Of(style.Background(colWhite), style.BorderColor(colBlack), style.Opacity(1))
				}
				bg := colSecondBg
				switch {
				case dis:
					return style.Of(style.Background(bg), style.BorderColor(colTransparent), style.Opacity(0.55))
				case pressed.Get():
					bg = colSecondPress
				case hovered.Get():
					bg = colSecondHover
				}
				return style.Of(style.Background(bg), style.BorderColor(colTransparent), style.Opacity(1))
			}),
			style.FocusVisible(style.BorderWidth(2), style.BorderColor(colInputFocus)),
		)
	b.Children(func() {
		ui.Text(label).Style(
			style.Font(uitext.Font()),
			style.FontSize(14),
			style.FontWeight(style.Bold),
			style.SingleLine(true),
			style.TextColor(func() style.Color {
				hc, _ := v.preferences(c)
				if hc {
					return colBlack
				}
				if !disabled() && (pressed.Get() || hovered.Get()) {
					return colText
				}
				return colSecondText
			}),
		)
	})
	return b
}

func (v *ViewShell) linkButton(key string, label func() string, width, height float32, disabled func() bool) ui.Element {
	hovered := ui.NewSignal(false)
	attrs := []style.Attr{
		style.Height(height),
		style.Radius(height / 2),
		style.Padding(2, 8),
		style.Justify(style.Center),
		style.Align(style.Center),
		style.BorderWidth(1.5),
		style.BorderColor(colTransparent),
		style.Hover(style.Background(colLinkHoverBg)),
		style.Disabled(style.Background(colTransparent)),
		style.FocusVisible(style.BorderWidth(1.5), style.BorderColor(colInputFocus)),
	}
	if width > 0 {
		attrs = append(attrs, style.Width(width), style.NoShrink(true))
	}
	b := ui.ButtonBase().Key(key).
		Label(label).
		Disabled(disabled).
		DimDisabled(false).
		OnHover(func(in bool) { hovered.Set(in) }).
		Style(attrs...)
	b.Children(func() {
		ui.Text(label).Style(
			style.Font(uitext.Font()),
			style.FontSize(13),
			style.FontWeight(style.Bold),
			style.SingleLine(true),
			style.TextColor(func() style.Color {
				if disabled() {
					return colLinkDisText
				}
				if hc, _ := v.preferences(v.ctx); hc {
					return colBlack
				}
				if hovered.Get() {
					return colWhite
				}
				return colLinkText
			}),
		)
	})
	return b
}

func (v *ViewShell) rememberCheckbox(disabled func() bool) {
	c := v.ctx
	hovered := ui.NewSignal(false)
	cb := ui.CheckboxBase(v.rememberSig).Key("remember").
		Label(uitext.Localize("在此设备保存账号")).
		Disabled(disabled).
		DimDisabled(false).
		OnHover(func(in bool) { hovered.Set(in) }).
		OnChange(func() {
			v.Dispatch(state.Event{Kind: state.EvSetRemember, Bool: v.rememberSig.Peek()})
		}).
		Style(
			style.Height(rememberHeight),
			style.Align(style.Center),
			style.Gap(8),
			style.Disabled(style.Opacity(0.50)),
		)

	cb.Children(func() {
		dot := ui.Box().Style(
			style.Width(18),
			style.Height(18),
			style.Radius(9),
			style.Justify(style.Center),
			style.Align(style.Center),
			style.Dynamic(func() style.Attr {
				checked := v.rememberSig.Get()
				hc, _ := v.preferences(c)
				ringBorder := colCheckRing
				ringWidth := float32(1.6)
				if !disabled() && hovered.Get() {
					ringBorder = colInputFocus
				}
				if cb.FocusVisible() {
					ringBorder = colInputFocus
					ringWidth = 2.2
				}
				if hc {
					ringBorder = colBlack
				}
				if checked {
					fill := colAccBg
					if hc {
						fill = colBlack
					}
					return style.Of(style.Background(fill), style.BorderWidth(ringWidth), style.BorderColor(ringBorder))
				}
				return style.Of(style.Background(colWhite), style.BorderWidth(ringWidth), style.BorderColor(ringBorder))
			}),
		)
		dot.Children(func() {
			ui.Show(v.rememberSig, func() {
				ui.Icon(svgCheck).Style(style.Width(12), style.Height(12), style.TextColor(colWhite))
			})
		})
		ui.Text(uitext.Localize("在此设备保存账号")).Style(
			style.Font(uitext.Font()),
			style.FontSize(12),
			style.FontWeight(600),
			style.SingleLine(true),
			style.TextColor(func() style.Color {
				hc, _ := v.preferences(c)
				if hc {
					return colBlack
				}
				return colCheckLabel
			}),
		)
	})
}

func smsCaption(label string) string {
	if value, ok := strings.CutSuffix(label, " 秒后重发"); ok {
		if seconds, err := strconv.Atoi(value); err == nil {
			return fmt.Sprintf(uitext.Localize("%d 秒后重发"), seconds)
		}
	}
	return uitext.Localize(label)
}

func welcomeCaption(label string) string {
	if name, ok := strings.CutSuffix(label, "，欢迎登录"); ok {
		return fmt.Sprintf(uitext.Localize("%s，欢迎登录"), name)
	}
	return uitext.Localize(label)
}
