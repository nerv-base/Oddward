// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/gacha"
	"github.com/nerv-base/Oddward/internal/launcher/state"
	"github.com/nerv-base/Oddward/internal/uitext"
)

// wishPageData is a UI-thread projection. Archives and maps deliberately stay
// outside the comparable state.Model; callbacks only dispatch scalar events.
type wishPageData struct {
	Roles                          []string
	RoleID                         string
	Archive                        gacha.Archive
	Stats                          gacha.Stats
	Catalog                        gacha.Catalog
	Location                       *time.Location
	Now                            time.Time
	Loading, Busy, Failed, Corrupt bool
	ImportReported                 bool
	FailureTitle, FailureBody      string
	NewCount, Outside, Conflicts   int
	OnRole                         func(string)
	OnImport                       func()
	OnExport                       func(nteuid bool)
	OnDelete                       func()
	OnRetry                        func()
	Image                          func(string) *ui.Bitmap
	Confirm                        *wishPageConfirmation
	// Tajiduo drives the 更新记录 split button. Its zero value means no saved
	// account exists, so the button explains how to save one (decision Q15).
	Tajiduo wishTajiduo
}

// wishTajiduo is the Tajiduo link projection the page renders. It carries no
// credential: only flags, a status line and callbacks that dispatch events.
type wishTajiduo struct {
	Linkable     bool
	Linked       bool
	NeedsRelink  bool
	Fetching     bool
	Cooldown     int
	RoleID       string
	RoleMismatch bool
	Status       string
	StatusWarn   bool
	OnUpdate     func()
	OnUnlink     func()
}

type wishPageConfirmation struct {
	Title, Body, Accept string
	OnAccept, OnCancel  func()
}

func wishInvoke(fn func()) {
	if fn != nil {
		fn()
	}
}

func (s *Shell) wishPageMount() {
	c := ui.Current()
	sig := s.ensureSignals()
	ui.Dynamic(func() {
		_ = sig.wish.Get()
		_ = c.Size().Get()
		s.wishPage(s.wishProjection())
	})
}

func wishTotals(data wishPageData, toneText style.Color) {
	if !data.Loading && !data.Failed && !data.Corrupt && data.Archive.RoleID != "" {
		var totalDraws int64
		totalS := 0
		for _, pool := range []gacha.Pool{gacha.Limited, gacha.Permanent, gacha.Weapon} {
			ps := data.Stats.Pools[pool]
			if ps.SCount > ps.Anomalous {
				totalDraws += ps.SumPity
			}
			totalS += ps.SCount
		}
		if totalDraws > 0 || totalS > 0 {
			ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(10), style.Padding(4, 0, 0, 0)).Children(func() {
				ui.Box().Style(style.Width(1), style.Height(14), style.Background(style.RGBA(255, 255, 255, .14))).PassThrough(true)
				mono(fmt.Sprintf(Localize("总计 %d 抽"), totalDraws), 12.5).Style(style.FontWeight(600), style.TextColor(paper.Alpha(.86)))
				ui.Text("·").Style(style.FontSize(12), style.TextColor(muted))
				mono(fmt.Sprintf(Localize("S 级 %d 条"), totalS), 12.5).Style(style.FontWeight(700), style.TextColor(toneText))
			})
		}
	}
}

func (s *Shell) wishPage(data wishPageData) {
	c := ui.Current()
	toneText := s.toneText()
	sz := c.Size().Get()
	width, height := sz.Width, sz.Height
	available := width - contentLeft - wishInset
	station := s.Model.StationLayout()
	wide := station && available >= 740
	narrow := !wide && available < 3*wishCardMinWidth+2*wishCardGap
	album := wide && !data.Loading && !data.Failed && !data.Corrupt && data.Archive.RoleID != ""
	cardsTop, headerTop := wishCardsTop, wishHeaderTop
	headerRight := wishInset
	if station {
		headerTop, headerRight = featureHeaderTop, stationInset
		cardsTop = headerTop + (wishCardsTop - wishHeaderTop)
	}
	if album {
		cardsTop = featureHeaderRule
	}
	if data.ImportReported && (data.Outside > 0 || data.Conflicts > 0) {
		cardsTop += wishImportReportHeight
	}
	if !album && wishLinkNote(data.Tajiduo) != "" {
		cardsTop += wishLinkNoteHeight
	}
	if narrow {
		cardsTop += wishNarrowHeaderExtra
	}
	left := contentLeft
	if album {
		left = stationLeft
	}
	surface := canvas("wish-surface")
	surface.Children(func() {
		ui.Column().Key("wish-header").Style(style.Position(style.Absolute), style.Left(left), style.Right(headerRight), style.Top(headerTop), style.Gap(5)).Children(func() {
			ui.Row().Style(style.Height(featureHeaderHeight), style.Gap(wishSpaceXL), style.Align(style.Center)).Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(14), style.Grow(1), style.MinWidth(0)).Children(func() {
					if album {
						stationTitle(Localize("抽卡分析"), toneText)
						s.wishSource(data, toneText, true)
					} else {
						ui.Text(Localize("抽卡分析")).Style(style.FontSize(wishTextTitle), style.FontWeight(700), style.SingleLine(true))
					}
					if !station {
						wishTotals(data, toneText)
					}
				})
				if !narrow {
					s.wishActions(data)
				}
			})
			if narrow {
				ui.Row().Style(style.Height(wishActionsHeight), style.Gap(wishSpaceMD)).Children(func() { s.wishActions(data) })
			}
			if !album {
				s.wishSource(data, toneText, false)
			}
			if data.ImportReported && (data.Outside > 0 || data.Conflicts > 0) {
				ui.Textf(Localize("上次导入：新增 %d 条 · 窗口外保留 %d 条 · 冲突保留本地 %d 条"), data.NewCount, data.Outside, data.Conflicts).Style(style.FontSize(wishTextCaption), style.TextColor(muted))
			}
			if !album {
				s.wishStatus(data)
			}
		})
		if data.Loading || data.Failed || data.Corrupt || data.Archive.RoleID == "" {
			s.wishEmpty(data, cardsTop)
			return
		}
		if album {
			s.wishAlbum(data, cardsTop, height-cardsTop-wishBottomInset)
			return
		}
		highlighted := ui.NewSignal("")
		ui.ScrollView().Key("wish-pools-scroll").Style(style.Position(style.Absolute), style.Left(contentLeft), style.Right(wishInset), style.Top(cardsTop), style.Bottom(wishBottomInset)).Scrollbars(true).Children(func() {
			var container ui.Element
			if narrow {
				container = ui.Column().Key("wish-pools").Style(style.Width(style.Fill), style.Gap(wishCardGap))
			} else {
				container = ui.Row().Key("wish-pools").Style(style.Width(style.Fill), style.Gap(wishCardGap), style.Align(style.Stretch))
			}
			container.Children(func() {
				cardW := (available - 2*wishCardGap) / 3
				cardH := height - cardsTop - wishBottomInset
				for _, pool := range []gacha.Pool{gacha.Limited, gacha.Permanent, gacha.Weapon} {
					w, h := cardW, cardH
					if narrow {
						w, h = available, wishNarrowCardH
					}
					s.wishPool(data, pool, w, h, highlighted)
				}
			})
		})
	})
	if data.Confirm != nil {
		s.wishConfirmation(*data.Confirm)
	}
}

func (s *Shell) wishQuietButton(key, label string, disabled bool) ui.Element {
	return s.quietButton(key, label, disabled).Style(style.Height(wishActionsHeight), style.Radius(stationButtonRadius), style.Padding(0, 14))
}

// 更新记录和账号菜单共用底色，各自保留点击和键盘焦点。
func (s *Shell) wishSplitHalf(key, label string, disabled bool) ui.Element {
	textColor := paper
	if disabled {
		textColor = style.Hex("#6E7482")
	}
	attrs := []style.Attr{
		style.Height(wishActionsHeight), style.Padding(0, 14),
		style.Justify(style.Center), style.Align(style.Center),
		style.Background(style.Transparent), style.TextColor(textColor),
	}
	if !disabled {
		hoverAttr := style.Background(style.RGBA(255, 255, 255, .11))
		attrs = append(attrs,
			style.Hover(hoverAttr), style.FocusVisible(hoverAttr),
			style.Pressed(style.Background(style.RGBA(255, 255, 255, .18))),
		)
		if tr := s.colorTransition(); tr != (style.Attr{}) {
			attrs = append(attrs, tr)
		}
	}
	b := ui.ButtonBase().Key(key).Label(label).Style(attrs...).Disabled(disabled).DimDisabled(false)
	b.Children(func() { ui.Text(label).Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true)) })
	return b
}

func (s *Shell) wishActions(data wishPageData) {
	s.wishQuietButton("wish-role", Localize("角色档案 ▾"), data.Loading || data.Busy).Label(Localize("角色档案")).Menu(func(m *ui.Menu) {
		if len(data.Roles) == 0 {
			m.Item(Localize("尚无角色档案")).Disabled(true)
		}
		for i, role := range data.Roles {
			label := Localize("角色 ") + role
			if s.Model.Station.Privacy {
				label = fmt.Sprintf(Localize("档案 %d"), i+1)
			}
			m.Item(label).Radio(role == data.RoleID || role == data.Archive.RoleID).OnClick(func() {
				if data.OnRole != nil {
					data.OnRole(role)
				}
			})
		}
		if data.RoleID != "" || data.Archive.RoleID != "" {
			m.Separator()
			m.Item(Localize("删除本地记录")).OnClick(func() {
				wishInvoke(data.OnDelete)
			})
		}
	})
	if !s.Model.StationLayout() {
		s.wishUpdateControl(data)
	}
	if data.Archive.RoleID != "" || len(data.Roles) > 0 {
		s.quietIconButton("wish-import", Localize("导入"), "\uE896", data.Loading || data.Busy).Style(style.Height(wishActionsHeight)).OnClick(func() { wishInvoke(data.OnImport) })
		s.quietIconButton("wish-export", Localize("导出 ▾"), "export", data.Loading || data.Busy || data.Failed || data.Corrupt || data.Archive.RoleID == "").Style(style.Height(wishActionsHeight)).Label(Localize("导出")).Menu(func(m *ui.Menu) {
			m.Item(Localize("Oddward 完整格式")).OnClick(func() {
				if data.OnExport != nil {
					data.OnExport(false)
				}
			})
			m.Item(Localize("NTEUID 互通格式（不含 luck）")).OnClick(func() {
				if data.OnExport != nil {
					data.OnExport(true)
				}
			})
		})
	}
	if s.Model.StationLayout() {
		s.wishUpdateControl(data)
	}
}

func (s *Shell) wishUpdateControl(data wishPageData) {
	t := data.Tajiduo
	if !t.Linkable {
		return
	}
	switch {
	case t.Linked || t.NeedsRelink:
		label, disabled := Localize("更新记录"), data.Loading || t.Fetching || t.Cooldown > 0 || t.RoleMismatch
		switch {
		case t.NeedsRelink:
			label, disabled = Localize("重新关联"), data.Loading
		case t.Fetching:
			label = Localize("正在更新…")
		case t.Cooldown > 0:
			label = fmt.Sprintf(Localize("%d 秒后可更新"), t.Cooldown)
		}
		outerBg := style.RGBA(255, 255, 255, .06)
		outerBorder := style.RGBA(255, 255, 255, .13)
		if !disabled {
			outerBg = style.RGBA(255, 255, 255, .10)
			outerBorder = s.toneText().Alpha(.50)
		}
		hoverBorder := style.BorderColor(s.toneText().Alpha(.72))
		outer := ui.Row().Style(
			style.Height(wishActionsHeight), style.Radius(stationButtonRadius), style.Overflow(style.Clip),
			style.BorderWidth(wishHairlineWidth), style.BorderColor(outerBorder), style.Background(outerBg),
			style.Align(style.Stretch),
			style.Hover(hoverBorder),
		)
		if s.Model.StationLayout() {
			outer.Style(style.Background(albumBase), style.BorderWidth(0))
			if !disabled {
				outer.Style(style.Background(s.tone()))
			}
		}
		outer.Children(func() {
			text := label
			if !t.NeedsRelink {
				text = "↻ " + label
			}
			main := s.wishSplitHalf("wish-update", text, disabled).Label(label)
			main.OnClick(func() { wishInvoke(t.OnUpdate) })
			ui.Box().Style(style.Width(wishHairlineWidth), style.Height(wishActionsHeight), style.Background(style.RGBA(255, 255, 255, .12)))
			more := s.wishSplitHalf("wish-update-more", "▾", data.Loading).Label(Localize("塔吉多关联")).Style(style.Padding(0, 11))
			if s.Model.StationLayout() && !disabled {
				main.Style(style.TextColor(s.onTone()))
				more.Style(style.TextColor(s.onTone()))
			}
			more.Menu(func(m *ui.Menu) {
				m.Item(Localize("解除关联")).OnClick(func() {
					wishInvoke(t.OnUnlink)
				})
			})
		})
	case t.Linkable:
		s.wishQuietButton("wish-update", Localize("关联塔吉多"), data.Loading || t.Fetching).OnClick(func() { wishInvoke(t.OnUpdate) })
	}
}

func wishLinkHint(t wishTajiduo) string {
	if !t.Linkable {
		return Localize("先在登录窗口勾选「在此设备保存账号」才能关联塔吉多")
	}
	switch {
	case t.NeedsRelink:
		return Localize("塔吉多关联已失效，本地档案仍可查看；需要更新时重新关联")
	case t.Linked || t.Fetching:
		return ""
	}
	return Localize("关联塔吉多会顶掉手机上已登录的塔吉多；使用已保存的游戏账号无需短信，短信登录时手机号未注册会自动创建账号")
}

func wishLinkNote(t wishTajiduo) string {
	if t.Status != "" {
		return Localize(t.Status)
	}
	return wishLinkHint(t)
}

func (s *Shell) wishEmpty(data wishPageData, top float32) {
	ui.Column().Key("wish-empty").Style(style.Position(style.Absolute), style.Left(contentLeft), style.Right(wishInset), style.Top(top), style.Padding(wishEmptyPadding), style.Gap(wishSpaceXXL), style.Radius(wishCardRadius), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: 0, Color: style.RGBA(0, 0, 0, .24)})).Style(style.Background(albumBase)).Children(func() {
		title, body := Localize("开始记录你的抽卡数据"), Localize("支持 Oddward 或 NTEUID JSON；关联账号可同步最近约 6 个月的记录。")
		switch {
		case data.Loading:
			title, body = Localize("正在读取本地档案"), Localize("读取完成后会显示角色档案与出货记录。")
		case data.Corrupt:
			title, body = Localize("本地档案已损坏"), Localize("原文件已保留，不会覆盖。可从角色档案菜单删除损坏的本地记录，再导入备份。")
		case data.Failed:
			title, body = Localize("无法读取本地档案"), Localize("请检查档案文件及访问权限，然后重试。")
			if data.FailureTitle != "" {
				title, body = data.FailureTitle, data.FailureBody
			}
		case len(data.Roles) > 0:
			title, body = Localize("选择角色档案"), Localize("从角色档案菜单选择要查看的本地记录。")
		}
		ui.Text(title).Style(style.FontSize(wishTextDialog), style.FontWeight(700))
		ui.Text(body).Style(style.FontSize(wishTextHelp), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			if data.Failed && !data.Corrupt {
				s.accentButton("wish-retry", Localize("重试读取")).Disabled(data.Busy).OnClick(func() { wishInvoke(data.OnRetry) })
			} else if !data.Loading {
				s.accentButton("wish-empty-import", Localize("导入抽卡记录")).Disabled(data.Busy).OnClick(func() { wishInvoke(data.OnImport) })
				if !data.Tajiduo.Linkable && s.Model.NormalMode {
					s.quietButton("wish-empty-account", Localize("启动游戏并保存账号"), false).OnClick(func() {
						s.Dispatch(state.Event{Kind: state.Navigate, Page: state.Home})
						s.Dispatch(state.Event{Kind: state.Primary})
					})
				}
			}
		})
	})
}

func wishPoolIdx(pool gacha.Pool) int {
	switch pool {
	case gacha.Limited:
		return 0
	case gacha.Permanent:
		return 1
	default:
		return 2
	}
}

func (s *Shell) ensureWishPoolRows(data wishPageData) *[3][]wishPreparedRow {
	vc := &s.wish.view
	recs := data.Archive.Records
	var first, last gacha.Record
	if len(recs) > 0 {
		first, last = recs[0], recs[len(recs)-1]
	}
	locale := i18n.Locale()
	if vc.locale == locale && vc.roleID == data.Archive.RoleID && vc.count == len(recs) && vc.firstRec == first && vc.lastRec == last && vc.catalogLen == len(data.Catalog.Items) && vc.loc == data.Location {
		return &vc.pools
	}
	vc.locale = locale
	vc.roleID = data.Archive.RoleID
	vc.count = len(recs)
	vc.firstRec = first
	vc.lastRec = last
	vc.catalogLen = len(data.Catalog.Items)
	vc.loc = data.Location
	vc.pools = [3][]wishPreparedRow{}
	for i, r := range recs {
		idx := wishPoolIdx(r.Pool)
		name, known := wishItemName(data.Catalog, r.ItemID)
		at := gacha.FormatTime(r.At, data.Location)
		featured := r.Pool == gacha.Weapon && gacha.IsUp(r.Pool, r.ItemID)
		label := fmt.Sprintf(Localize("%s，%d 抽，%s"), name, r.Pity, at)
		if featured {
			label += Localize("，当期限定")
		}
		initial := "?"
		if known {
			firstRune, _ := utf8.DecodeRuneInString(name)
			initial = string(firstRune)
		}
		vc.pools[idx] = append(vc.pools[idx], wishPreparedRow{
			index:    i,
			itemID:   r.ItemID,
			name:     name,
			known:    known,
			initial:  initial,
			pityText: fmt.Sprintf(Localize("%d 抽"), r.Pity),
			label:    label,
			featured: featured,
			band:     gacha.Band(r.Pool, r.Pity),
			barFill:  wishPityBarColor(r.Pool, r.Pity),
			barPct:   max(float32(gacha.Ratio(r.Pool, r.Pity))*100, 12),
			isArc:    r.Pool == gacha.Weapon || gacha.Kind(r.ItemID) == gacha.Arc,
			rowKey:   fmt.Sprintf("wish-record-row-%d", i),
			iconKey:  fmt.Sprintf("wish-icon-%d", i),
			btnKey:   fmt.Sprintf("wish-record-%d", i),
			barKey:   fmt.Sprintf("wish-bar-%d", i),
		})
	}
	return &vc.pools
}
func wishPoolName(pool gacha.Pool) string {
	switch pool {
	case gacha.Limited:
		return Localize("限定卡池")
	case gacha.Permanent:
		return Localize("常驻卡池")
	default:
		return Localize("弧盘池")
	}
}

func (s *Shell) wishWarningColor() style.Color {
	s.ensureAccentCache()
	return s.accentCache.warning
}

func wishPoolStatValue(stats gacha.PoolStatistics, value string) string {
	if stats.SCount <= stats.Anomalous {
		return "—"
	}
	return value
}

func wishPoolAura(pool gacha.Pool) style.Color {
	switch pool {
	case gacha.Limited:
		return style.Hex("#F5C451") // Radiant solar gold for Limited banners
	case gacha.Permanent:
		return style.Hex("#5AC8FA") // Iridescent sapphire cyan for Standard
	default:
		return style.Hex("#C084FC") // Electric amethyst for Arc Discs
	}
}

func wishPoolAvgColor(pool gacha.Pool, stats gacha.PoolStatistics) style.Color {
	if stats.SCount <= stats.Anomalous {
		return muted
	}
	high := 62.0
	mid := 46.0
	if pool == gacha.Weapon {
		high = 52.0
		mid = 38.0
	}
	switch {
	case stats.AveragePity >= high:
		return wishPityRed
	case stats.AveragePity >= mid:
		return style.Hex("#F5C451")
	default:
		return wishPityGreen
	}
}

func (s *Shell) wishPool(data wishPageData, pool gacha.Pool, width, height float32, highlighted *ui.Signal[string]) {
	stats := data.Stats.Pools[pool]
	name := wishPoolName(pool)
	poolAura := wishPoolAura(pool)
	avgColor := wishPoolAvgColor(pool, stats)
	prepared := s.ensureWishPoolRows(data)[wishPoolIdx(pool)]
	ui.Column().Key("wish-pool-"+string(pool)).Label(name).Role(ui.RoleGroup).
		Style(style.Width(width), style.Height(height), style.NoShrink(true), style.Radius(wishCardRadius), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 26, Spread: -6, Color: style.RGBA(0, 0, 0, .20)}), s.surfaceBackground(albumBase)).
		Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Padding(16, 18), style.Gap(10)).Children(func() {
				// Pool title + date span: clean single-plane header without nested badge boxes.
				ui.Column().Style(style.Width(style.Fill), style.Gap(3)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Height(wishPoolHeaderHeight), style.Align(style.Center), style.Gap(8)).Children(func() {
						ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(poolAura)).PassThrough(true)
						ui.Text(name).Style(style.FontSize(wishTextPool), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true), style.Grow(1), style.Shrink(1))
						if !stats.Earliest.IsZero() {
							span := gacha.FormatTime(stats.Earliest, data.Location) + " — " + gacha.FormatTime(stats.Latest, data.Location)
							ui.Text(span).Style(style.Font(monoFont), style.FontSize(10.5), style.TextColor(muted), style.SingleLine(true), style.Shrink(1)).Tooltip(span)
						}
					})
				})

				// Flat editorial KPI hero: big tabular average + right-aligned S count, zero inner boxes.
				ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.End), style.Gap(12)).Children(func() {
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
							ui.Text(Localize("S 平均")).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
							if stats.SCount > stats.Anomalous {
								ui.Row().Style(style.Align(style.End), style.Gap(4)).Children(func() {
									mono(fmt.Sprintf("%.1f", stats.AveragePity), 30).Style(style.FontWeight(700), style.TextColor(avgColor))
									ui.Text(Localize("抽")).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(avgColor.Alpha(.85)), style.Padding(0, 0, 5, 0), style.SingleLine(true))
								})
							} else {
								mono("—", 30).Style(style.FontWeight(700), style.TextColor(muted))
							}
						})
						ui.Column().Style(style.Align(style.End), style.Gap(2)).Children(func() {
							ui.Text(Localize("S 统计")).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
							mono(wishPoolStatValue(stats, fmt.Sprintf(Localize("%d 条"), stats.SCount)), 20).Style(style.FontWeight(700), style.TextColor(poolAura.Mix(pureWhite, .28)))
						})
					})
					wishTrend(data, prepared, poolAura, highlighted)
					// Secondary metrics directly on the plane.
					ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
						ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
							ui.Text(Localize("累计")).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
							mono(wishPoolStatValue(stats, fmt.Sprintf(Localize("%d 抽"), stats.SumPity)), 12).Style(style.FontWeight(600), style.TextColor(paper.Alpha(.90)))
						})
						ui.Box().Style(style.Grow(1))
						ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
							ui.Text(Localize("最欧 / 最非")).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
							mono(wishPoolSpread(stats), 12).Style(style.FontWeight(600), style.TextColor(paper.Alpha(.90)))
						})
					})
				})

				accentHairline(poolAura)

				ui.Row().Style(style.Width(style.Fill), style.Height(18), style.Align(style.Center)).Children(func() {
					ui.Text(Localize("出货记录")).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(paper.Alpha(.88)), style.SingleLine(true))
					ui.Box().Style(style.Grow(1))
					mono(fmt.Sprintf(Localize("%d 条"), stats.SCount), wishTextFootnote).Style(style.TextColor(muted))
				})

				if len(prepared) == 0 {
					ui.ScrollView().Key("wish-records-"+string(pool)).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(wishRecordsMinHeight)).Scrollbars(true).Children(func() {
						ui.Text(Localize("尚无 S 级出货记录")).Style(style.FontSize(wishTextBody), style.TextColor(muted), style.Padding(8, 0))
					})
				} else {
					ui.List(prepared, func(pr wishPreparedRow) int { return pr.index }, func(pr wishPreparedRow, _ ui.ListRow) {
						ui.Box().Style(style.Width(style.Fill), style.Height(wishRowHeight+wishRowGap), style.Padding(0, 0, wishRowGap, 0)).Children(func() {
							s.wishPreparedRecord(data, &pr, highlighted)
						})
					}).RowHeight(wishRowHeight+wishRowGap).
						Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(wishRecordsMinHeight)).
						Key("wish-records-" + string(pool)).Scrollbars(true)
				}

				now := data.Now
				if now.IsZero() {
					now = s.now
				}
				if !now.IsZero() && !stats.Earliest.IsZero() && stats.Earliest.Before(now.AddDate(0, -6, 0)) {
					ui.Text(Localize("更早的记录来自本地档案")).Style(style.FontSize(wishTextFootnote), style.TextColor(muted))
				}
				if stats.Anomalous > 0 {
					ui.Textf(Localize("! %d 条异常抽数未计入平均"), stats.Anomalous).Style(style.FontSize(wishTextFootnote), style.TextColor(s.wishWarningColor()))
				}
				if data.Stats.Tajiduo != nil {
					for _, meta := range data.Stats.Tajiduo.Pools {
						if meta.Pool == pool {
							s.wishSnapshot(meta, data.Stats.Tajiduo.LuckTitle)
						}
					}
				}
			})
		})
}

// 从左到右显示最近十二条本地记录，异常值保留原始数值。
func wishTrend(data wishPageData, rows []wishPreparedRow, tone style.Color, highlighted *ui.Signal[string]) {
	n := min(12, len(rows))
	if n == 0 {
		return
	}
	peak := 1
	for _, row := range rows[:n] {
		peak = max(peak, data.Archive.Records[row.index].Pity)
	}
	ui.Row().Role(ui.RoleGroup).Label(Localize("S 级出货趋势")).Style(style.Height(34), style.Width(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
		var lastX, lastY float32
		for i := 0; i < n; i++ {
			row := rows[n-1-i]
			pity := data.Archive.Records[row.index].Pity
			x := r.X + (float32(i)+.5)*r.W/float32(n)
			y := r.Y + r.H - 5 - (r.H-10)*float32(pity)/float32(peak)
			if i > 0 {
				strokeSegment(p, lastX, lastY, x, y, 1.6, tone)
			}
			if highlighted.Peek() == row.itemID {
				cityCircle(p, x, y, 5, paper)
			}
			cityCircle(p, x, y, 3, row.barFill)
			lastX, lastY = x, y
		}
	}).Children(func() {
		for i := n - 1; i >= 0; i-- {
			row := rows[i]
			point := ui.ButtonBase().Key(fmt.Sprintf("wish-point-%d", row.index)).Label(Localize("趋势 ")+row.label).Tooltip(row.label).Style(style.Grow(1), style.Basis(0), style.Height(style.Fill), style.Hover(style.Background(tone.Alpha(.12))), style.FocusVisible(style.Background(tone.Alpha(.2))))
			point.OnClick(func() {
				if highlighted.Peek() == row.itemID {
					highlighted.Set("")
				} else {
					highlighted.Set(row.itemID)
				}
			})
		}
	})
}

func wishPoolSpread(stats gacha.PoolStatistics) string {
	if stats.SCount <= stats.Anomalous {
		return "—"
	}
	return fmt.Sprintf(Localize("%d / %d 抽"), stats.MinPity, stats.MaxPity)
}

func wishPityBarColor(pool gacha.Pool, pity int) style.Color {
	threshold := 60
	if pool == gacha.Weapon {
		threshold = 50
	}
	if pity >= threshold {
		return wishPityRed
	}
	return wishPityGreen
}

func wishItemName(catalog gacha.Catalog, id string) (string, bool) {
	if item, ok := catalog.Lookup(id); ok {
		return uitext.GameName(id, strings.TrimSuffix(item.Name, "角色卡")), true
	}
	return id, false
}

func (s *Shell) wishPreparedRecord(data wishPageData, pr *wishPreparedRow, highlighted *ui.Signal[string]) {
	c := ui.Current()
	tone := s.tone()
	toneText := s.toneText()
	bandColor := toneText
	if pr.band == gacha.Boosted || pr.band == gacha.Abnormal {
		bandColor = s.wishWarningColor()
	}
	itemID := pr.itemID
	row := ui.Row().Key(pr.rowKey).Style(
		style.Height(wishRowHeight), style.Width(style.Fill), style.Padding(0, 4), style.Gap(6),
		style.Align(style.Center), style.Radius(8), style.TextColor(paper),
		style.Background(func() style.Color {
			if highlighted.Get() != itemID {
				return style.Transparent
			}
			if prefs := c.Preferences(); prefs.HighContrast || prefs.ReduceTransparency {
				return tone.Mix(ink, wishOpaqueHighlightMix)
			}
			return toneText.Alpha(wishHighlightOpacity)
		}),
	).OnHover(func(in bool) {
		if in {
			highlighted.Set(itemID)
		} else if highlighted.Peek() == itemID {
			highlighted.Set("")
		}
	})
	row.Children(func() {
		var img *ui.Bitmap
		if data.Image != nil {
			img = data.Image(pr.itemID)
		}
		if img != nil {
			ui.Image(img).Fit(ui.Contain).Key(pr.iconKey).Style(style.Width(wishIconSize), style.Height(wishIconSize), style.NoShrink(true), style.Radius(wishIconRadius)).Label(pr.name)
		} else {
			ui.Box().Key(pr.iconKey).Style(style.Width(wishIconSize), style.Height(wishIconSize), style.NoShrink(true), style.Radius(wishIconRadius), style.Background(style.RGBA(255, 255, 255, .06))).
				Role(ui.RoleImage).Label(pr.name + Localize("，图片不可用")).Children(func() {
				ui.Text(pr.initial).Style(style.FontSize(wishTextIcon), style.TextColor(muted), style.Position(style.Absolute), style.Left(wishIconInitialLeft), style.Top(wishIconInitialTop)).PassThrough(true)
				if pr.isArc {
					ui.Text("◇").Style(style.FontSize(wishTextIndex), style.TextColor(muted), style.Position(style.Absolute), style.Right(wishIconCornerRight), style.Bottom(wishIconCornerBottom)).PassThrough(true)
				}
			})
		}
		record := ui.ButtonBase().Key(pr.btnKey).Label(pr.label).Tooltip(pr.label).Style(style.Grow(1), style.MinWidth(0), style.Height(wishRowHeight), style.TextColor(paper))
		ui.Watch(record.Focused, func(foc, _ bool) {
			if foc {
				highlighted.Set(itemID)
			} else if highlighted.Peek() == itemID {
				highlighted.Set("")
			}
		})
		record.OnClick(func() { record.Focus() }).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Height(wishRowHeight), style.Align(style.Center), style.Gap(6)).Children(func() {
				ui.Box().Style(style.Grow(1), style.MinWidth(0), style.Height(wishRowHeight)).Children(func() {
					fill := pr.barFill
					ui.Box().Key(pr.barKey).Style(
						style.Position(style.Absolute), style.Left(0), style.Top(wishRecordBarInsetTop), style.Bottom(wishRecordBarInsetBottom),
						style.Width(style.Percent(pr.barPct)), style.Radius(wishRecordBarRadius),
						style.Dynamic(func() style.Attr {
							if prefs := c.Preferences(); prefs.HighContrast || prefs.ReduceTransparency {
								return style.Background(fill.Mix(ink, wishOpaqueBarMix))
							}
							return ui.GradientFill(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
								{Color: fill.Alpha(.36), At: 0},
								{Color: fill.Alpha(.13), At: .68},
								{Color: fill.Alpha(0), At: 1},
							}})
						}),
					).PassThrough(true)
					ui.Show(func() bool {
						prefs := c.Preferences()
						return !prefs.HighContrast && !prefs.ReduceTransparency
					}, func() {
						// Luminous leading spine anchors each S-rank spectrum ribbon.
						ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(wishRecordBarInsetTop+2), style.Bottom(wishRecordBarInsetBottom+2), style.Width(2.5), style.Radius(1.25), style.Background(fill.Mix(pureWhite, .20))).PassThrough(true)
					})
					ui.Row().Style(style.Width(style.Fill), style.Height(wishRowHeight), style.Padding(0, 8), style.Gap(6), style.Align(style.Center)).Children(func() {
						titleAttrs := []style.Attr{style.FontSize(wishTextBody), style.FontWeight(600), style.SingleLine(true), style.Grow(1), style.Shrink(1)}
						if !pr.known {
							titleAttrs = append(titleAttrs, style.Font(wishMonospace))
						}
						ui.Text(pr.name).Style(titleAttrs...)
						if !pr.known {
							ui.Text(Localize("未收录")).Style(style.FontSize(10.5), style.TextColor(muted.Alpha(.72)), style.SingleLine(true))
						}
					})
				})
				ui.Column().Style(style.Width(wishRecordPityWidth), style.NoShrink(true), style.Align(style.End)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Align(style.Center), style.Gap(5)).Children(func() {
						if pr.featured {
							ui.Text("up!").Style(style.Font(monoFont), style.FontSize(10.5), style.FontWeight(700), style.TextColor(wishUpAccent), style.SingleLine(true))
						}
						ui.Text(pr.pityText).Style(style.Font(monoFont), style.FontSize(wishTextNumber), style.FontWeight(600), style.TextColor(bandColor), style.SingleLine(true))
					})
				})
			})
		})
	})
}

func (s *Shell) wishSnapshot(meta gacha.PoolMeta, luckTitle string) {
	summary := fmt.Sprintf(Localize("塔吉多统计 · %d 抽 · 平均 %s · 超过 %s"), meta.DrawCount, meta.Average, meta.PlayerOver)
	summaryColor := muted
	if meta.RuleMismatch {
		summary += Localize(" · 规则表可能过期")
		summaryColor = s.wishWarningColor()
	}
	ui.Column().Key("wish-snapshot-"+string(meta.Pool)).Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		hairlineRule()
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
			ui.Text(summary).Style(style.Font(monoFont), style.FontSize(wishTextIndex), style.TextColor(summaryColor), style.SingleLine(true), style.Grow(1), style.Shrink(1)).Tooltip(summary)
			if luckTitle != "" {
				aura := wishPoolAura(meta.Pool)
				ui.Text(luckTitle).Style(style.FontSize(11.5), style.FontWeight(700), style.TextColor(aura.Mix(pureWhite, .24)), style.SingleLine(true))
			}
		})
	})
}

func (s *Shell) wishConfirmation(confirmation wishPageConfirmation) {
	c := ui.Current()
	prefs := c.Preferences()
	opaque := prefs.HighContrast || prefs.ReduceTransparency
	ui.Overlay(func() {
		backAttrs := []style.Attr{
			style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			style.Background(func() style.Color {
				if p := c.Preferences(); p.HighContrast || p.ReduceTransparency {
					return ink
				}
				return ink.Alpha(wishBackdropOpacity)
			}),
		}
		backAttrs = append(backAttrs, s.overlayBackdropMotionAttrs(opaque)...)
		ui.Box().Key("wish-confirm-backdrop").Style(backAttrs...)

		wrapAttrs := []style.Attr{
			style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			style.Justify(style.Center), style.Align(style.Center),
		}
		wrapAttrs = append(wrapAttrs, s.dialogMotionAttrs()...)
		wrap := ui.Row().Key("wish-confirm-wrap").Style(wrapAttrs...).PassThrough(true).Modal()
		wrap.OverlayShortcut(0, ui.KeyEscape, func() {
			wishInvoke(confirmation.OnCancel)
		})
		wrap.Children(func() {
			ui.Column().Key("wish-confirm").Style(style.Width(wishConfirmWidth), style.Padding(wishConfirmPadding), style.Gap(wishSpaceHero), style.Radius(sheetRadius), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 22, Blur: 56, Spread: 0, Color: style.RGBA(0, 0, 0, .50)})).
				Style(style.Background(albumBase)).
				Role(ui.RoleDialog).Label(confirmation.Title).Children(func() {
				ui.Text(confirmation.Title).Style(style.FontSize(wishTextDialog), style.FontWeight(700))
				ui.Text(confirmation.Body).Style(style.FontSize(wishTextHelp), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
				ui.Row().Style(style.Width(style.Fill), style.Gap(wishSpaceXL)).Children(func() {
					s.wishQuietButton("wish-cancel", Localize("取消"), false).Style(style.Grow(1)).AutoFocus().OnClick(func() { wishInvoke(confirmation.OnCancel) })
					s.wishQuietButton("wish-accept", confirmation.Accept, false).Style(style.Grow(1)).OnClick(func() { wishInvoke(confirmation.OnAccept) })
				})
			})
		})
	})
}

func (s *Shell) wishSource(data wishPageData, toneText style.Color, album bool) {
	ui.Row().Key("wish-source").Style(style.Gap(8), style.Grow(1), style.MinWidth(0), style.Align(style.Center)).Children(func() {
		ui.Box().Style(style.Width(wishSourceDotSize), style.Height(wishSourceDotSize), style.Radius(wishSourceDotSize/2), style.Background(toneText))
		source := Localize("本地档案 · 尚无角色档案 · 尚无快照")
		role := data.RoleID
		if role == "" {
			role = data.Archive.RoleID
		}
		if role != "" {
			origin, freshness := Localize("本地档案"), Localize("尚无快照")
			if data.Stats.Tajiduo != nil {
				origin = Localize("塔吉多")
				freshness = Localize("更新于 ") + gacha.FormatTime(data.Stats.Tajiduo.FetchedAt, data.Location)
			}
			if s.Model.Station.Privacy {
				role = "••••••"
			}
			source = fmt.Sprintf(Localize("%s · 角色 %s · %s"), origin, role, freshness)
			if data.ImportReported {
				source += fmt.Sprintf(Localize(" · 新增 %d 条"), data.NewCount)
			}
		}
		ui.Text(source).Style(style.FontSize(wishTextBody), style.TextColor(muted), style.SingleLine(true), style.Shrink(1)).Tooltip(source)
		if !album && s.Model.StationLayout() {
			wishTotals(data, toneText)
		}
	})
}

func (s *Shell) wishStatus(data wishPageData) {
	if note := wishLinkNote(data.Tajiduo); note != "" {
		color := muted
		if data.Tajiduo.StatusWarn {
			color = s.wishWarningColor()
		}
		ui.Text(note).Style(style.FontSize(wishTextCaption), style.TextColor(color), style.SingleLine(true), style.Shrink(1)).Tooltip(note)
	}
}
