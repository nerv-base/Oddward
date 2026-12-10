// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/gacha"
	"github.com/nerv-base/Oddward/internal/launcher/state"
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

func (s *Shell) wishPage(data wishPageData) {
	c := ui.Current()
	toneText := s.toneText()
	sz := c.Size().Get()
	width, height := sz.Width, sz.Height
	available := width - contentLeft - wishInset
	narrow := available < 3*wishCardMinWidth+2*wishCardGap
	cardsTop := wishCardsTop
	if data.ImportReported && (data.Outside > 0 || data.Conflicts > 0) {
		cardsTop += wishImportReportHeight
	}
	if wishLinkNote(data.Tajiduo) != "" {
		cardsTop += wishLinkNoteHeight
	}
	if narrow {
		cardsTop += wishNarrowHeaderExtra
	}
	surface := s.pageSurface("feature-surface", style.RGBA(8, 11, 20, .54))
	surface.Children(func() {
		s.pageAura()
		ui.Column().Key("wish-header").Style(style.Position(style.Absolute), style.Left(contentLeft), style.Right(wishInset), style.Top(wishHeaderTop), style.Gap(6)).Children(func() {
			s.pageKicker("WISH ARCHIVE")
			ui.Row().Style(style.Height(wishHeaderHeight), style.Gap(wishSpaceXL), style.Align(style.Center)).Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(12), style.Grow(1), style.MinWidth(0)).Children(func() {
					ui.Text("抽卡分析").Style(style.FontSize(wishTextTitle), style.FontWeight(700), style.SingleLine(true))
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
							ui.Row().Style(style.Height(26), style.Padding(0, 10), style.Radius(13), style.Align(style.Center), style.Gap(8), style.Background(style.RGBA(255, 255, 255, .06)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .10))).Children(func() {
								mono(fmt.Sprintf("总计 %d 抽", totalDraws), 11.5).Style(style.FontWeight(600), style.TextColor(paper.Alpha(.90)))
								ui.Box().Style(style.Width(1), style.Height(10), style.Background(style.RGBA(255, 255, 255, .14)))
								mono(fmt.Sprintf("S 级 %d 条", totalS), 11.5).Style(style.FontWeight(700), style.TextColor(style.Hex("#F5C451")))
							})
						}
					}
				})
				if !narrow {
					s.wishActions(data)
				}
			})
			if narrow {
				ui.Row().Style(style.Height(wishActionsHeight), style.Gap(wishSpaceMD)).Children(func() { s.wishActions(data) })
			}
			ui.Row().Key("wish-source").Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Width(wishSourceDotSize), style.Height(wishSourceDotSize), style.Radius(wishSourceDotSize/2), style.Background(toneText))
				source := "本地档案 · 尚无角色档案 · 尚无快照"
				role := data.RoleID
				if role == "" {
					role = data.Archive.RoleID
				}
				if role != "" {
					origin, freshness := "本地档案", "尚无快照"
					if data.Stats.Tajiduo != nil {
						origin = "塔吉多"
						freshness = "更新于 " + gacha.FormatTime(data.Stats.Tajiduo.FetchedAt, data.Location)
					}
					source = fmt.Sprintf("%s · 角色 %s · %s", origin, role, freshness)
					if data.ImportReported {
						source += fmt.Sprintf(" · 新增 %d 条", data.NewCount)
					}
				}
				ui.Text(source).Style(style.FontSize(wishTextBody), style.TextColor(muted), style.SingleLine(true), style.Shrink(1)).Tooltip(source)
			})
			if data.ImportReported && (data.Outside > 0 || data.Conflicts > 0) {
				ui.Textf("上次导入：新增 %d 条 · 窗口外保留 %d 条 · 冲突保留本地 %d 条", data.NewCount, data.Outside, data.Conflicts).Style(style.FontSize(wishTextCaption), style.TextColor(muted))
			}
			if note := wishLinkNote(data.Tajiduo); note != "" {
				color := muted
				if data.Tajiduo.StatusWarn {
					color = s.wishWarningColor()
				}
				ui.Text(note).Style(style.FontSize(wishTextCaption), style.TextColor(color), style.SingleLine(true), style.Shrink(1)).Tooltip(note)
			}
		})
		if data.Loading || data.Failed || data.Corrupt || data.Archive.RoleID == "" {
			s.wishEmpty(data, cardsTop)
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
	return s.quietButton(key, label, disabled).Style(style.Height(wishActionsHeight), style.Radius(19), style.Padding(0, 14))
}

// wishSplitHalf is one half of the split key: the outer capsule owns the glass
// fill, border and rounding so the two halves read as one unified pill.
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
	s.wishQuietButton("wish-role", "角色档案 ▾", data.Loading || data.Busy).Label("角色档案").Menu(func(m *ui.Menu) {
		if len(data.Roles) == 0 {
			m.Item("尚无角色档案").Disabled(true)
		}
		for _, role := range data.Roles {
			role := role
			m.Item("角色 " + role).Radio(role == data.RoleID || role == data.Archive.RoleID).OnClick(func() {
				if data.OnRole != nil {
					data.OnRole(role)
				}
			})
		}
		if data.RoleID != "" || data.Archive.RoleID != "" {
			m.Separator()
			m.Item("删除本地记录").OnClick(func() {
				wishInvoke(data.OnDelete)
			})
		}
	})
	s.wishUpdateControl(data)
	if data.Archive.RoleID != "" || len(data.Roles) > 0 {
		s.wishQuietButton("wish-import", "导入", data.Loading || data.Busy).OnClick(func() { wishInvoke(data.OnImport) })
		s.wishQuietButton("wish-export", "导出 ▾", data.Loading || data.Busy || data.Failed || data.Corrupt || data.Archive.RoleID == "").Label("导出").Menu(func(m *ui.Menu) {
			m.Item("Oddward 完整格式").OnClick(func() {
				if data.OnExport != nil {
					data.OnExport(false)
				}
			})
			m.Item("NTEUID 互通格式（不含 luck）").OnClick(func() {
				if data.OnExport != nil {
					data.OnExport(true)
				}
			})
		})
	}
}

func (s *Shell) wishUpdateControl(data wishPageData) {
	t := data.Tajiduo
	if !t.Linkable {
		return
	}
	switch {
	case t.Linked || t.NeedsRelink:
		label, disabled := "更新记录", data.Loading || t.Fetching || t.Cooldown > 0 || t.RoleMismatch
		switch {
		case t.NeedsRelink:
			label, disabled = "重新关联", data.Loading
		case t.Fetching:
			label = "正在更新…"
		case t.Cooldown > 0:
			label = fmt.Sprintf("%d 秒后可更新", t.Cooldown)
		}
		outerBg := style.RGBA(255, 255, 255, .07)
		outerBorder := style.RGBA(255, 255, 255, .13)
		if !disabled {
			outerBg = s.tone().Alpha(.16)
			outerBorder = s.toneText().Alpha(.42)
		}
		hoverBorder := style.BorderColor(s.toneText().Alpha(.72))
		outer := ui.Row().Style(
			style.Height(wishActionsHeight), style.Radius(19), style.Overflow(style.Clip),
			style.BorderWidth(wishHairlineWidth), style.BorderColor(outerBorder), style.Background(outerBg),
			style.Align(style.Stretch),
			style.Hover(hoverBorder),
		)
		outer.Children(func() {
			text := label
			if !t.NeedsRelink {
				text = "↻ " + label
			}
			main := s.wishSplitHalf("wish-update", text, disabled).Label(label)
			main.OnClick(func() { wishInvoke(t.OnUpdate) })
			ui.Box().Style(style.Width(wishHairlineWidth), style.Height(wishActionsHeight), style.Background(style.RGBA(255, 255, 255, .12)))
			more := s.wishSplitHalf("wish-update-more", "▾", data.Loading).Label("塔吉多关联").Style(style.Padding(0, 11))
			more.Menu(func(m *ui.Menu) {
				m.Item("解除关联").OnClick(func() {
					wishInvoke(t.OnUnlink)
				})
			})
		})
	case t.Linkable:
		s.wishQuietButton("wish-update", "关联塔吉多", data.Loading || t.Fetching).OnClick(func() { wishInvoke(t.OnUpdate) })
	}
}

func wishLinkHint(t wishTajiduo) string {
	if !t.Linkable {
		return "先在登录窗口勾选「在此设备保存账号」才能关联塔吉多"
	}
	switch {
	case t.NeedsRelink:
		return "塔吉多关联已失效，本地档案仍可查看；需要更新时重新关联"
	case t.Linked || t.Fetching:
		return ""
	}
	return "关联塔吉多会顶掉手机上已登录的塔吉多；使用已保存的游戏账号无需短信，短信登录时手机号未注册会自动创建账号"
}

func wishLinkNote(t wishTajiduo) string {
	if t.Status != "" {
		return t.Status
	}
	return wishLinkHint(t)
}

func (s *Shell) wishEmpty(data wishPageData, top float32) {
	ui.Column().Key("wish-empty").Style(style.Position(style.Absolute), style.Left(contentLeft), style.Right(wishInset), style.Top(top), style.Padding(wishEmptyPadding), style.Gap(wishSpaceXXL), style.Radius(wishCardRadius), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: 0, Color: style.RGBA(0, 0, 0, .24)})).Material(crystallineSurface{}).Children(func() {
		title, body := "开始记录你的抽卡数据", "支持 Oddward 或 NTEUID JSON；关联账号可同步最近约 6 个月的记录。"
		switch {
		case data.Loading:
			title, body = "正在读取本地档案", "读取完成后会显示角色档案与出货记录。"
		case data.Corrupt:
			title, body = "本地档案已损坏", "原文件已保留，不会覆盖。可从角色档案菜单删除损坏的本地记录，再导入备份。"
		case data.Failed:
			title, body = "无法读取本地档案", "请检查档案文件及访问权限，然后重试。"
			if data.FailureTitle != "" {
				title, body = data.FailureTitle, data.FailureBody
			}
		case len(data.Roles) > 0:
			title, body = "选择角色档案", "从角色档案菜单选择要查看的本地记录。"
		}
		ui.Text(title).Style(style.FontSize(wishTextDialog), style.FontWeight(700))
		ui.Text(body).Style(style.FontSize(wishTextHelp), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			if data.Failed && !data.Corrupt {
				s.accentButton("wish-retry", "重试读取").Disabled(data.Busy).OnClick(func() { wishInvoke(data.OnRetry) })
			} else if !data.Loading {
				s.accentButton("wish-empty-import", "导入抽卡记录").Disabled(data.Busy).OnClick(func() { wishInvoke(data.OnImport) })
				if !data.Tajiduo.Linkable && s.Model.NormalMode {
					s.quietButton("wish-empty-account", "启动游戏并保存账号", false).OnClick(func() {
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
	if vc.roleID == data.Archive.RoleID && vc.count == len(recs) && vc.firstRec == first && vc.lastRec == last && vc.catalogLen == len(data.Catalog.Items) && vc.loc == data.Location {
		return &vc.pools
	}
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
		label := fmt.Sprintf("%s，%d 抽，%s", name, r.Pity, at)
		if featured {
			label += "，当期限定"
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
			pityText: fmt.Sprintf("%d 抽", r.Pity),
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
		return "限定卡池"
	case gacha.Permanent:
		return "常驻卡池"
	default:
		return "弧盘池"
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
	c := ui.Current()
	stats := data.Stats.Pools[pool]
	name := wishPoolName(pool)
	poolAura := wishPoolAura(pool)
	avgColor := wishPoolAvgColor(pool, stats)
	avgRatio := float32(0)
	if stats.SCount > stats.Anomalous && stats.AveragePity > 0 {
		avgRatio = float32(gacha.Ratio(pool, int(math.Round(stats.AveragePity))))
	}
	tileBg := func() style.Color {
		prefs := c.Preferences()
		if prefs.HighContrast || prefs.ReduceTransparency {
			return s.theme.SurfaceHover
		}
		return style.RGBA(255, 255, 255, .045)
	}
	ui.Column().Key("wish-pool-"+string(pool)).Label(name).Role(ui.RoleGroup).
		Style(style.Width(width), style.Height(height), style.NoShrink(true), style.Radius(wishCardRadius), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 14, Blur: 34, Spread: -4, Color: style.RGBA(0, 0, 0, .30)})).Material(crystallineSurface{Aura: poolAura, Accent: poolAura}).
		Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Padding(wishCardPaddingY, wishCardPaddingX), style.Gap(8)).Children(func() {
				// Pool Title + Signature Prism Dot + Count Pill
				ui.Column().Style(style.Width(style.Fill), style.Gap(3)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Height(wishPoolHeaderHeight), style.Align(style.Center), style.Gap(8)).Children(func() {
						ui.Box().Style(style.Width(7), style.Height(7), style.Radius(3.5), style.Background(poolAura), style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 10, Spread: 0, Color: poolAura.Alpha(.75)})).PassThrough(true)
						ui.Text(name).Style(style.FontSize(wishTextPool), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true), style.Grow(1), style.Shrink(1))
						ui.Row().Style(style.Height(22), style.Padding(0, 10), style.Radius(11), style.Align(style.Center), style.Background(poolAura.Alpha(.15)), style.BorderWidth(1), style.BorderColor(poolAura.Alpha(.38))).Tooltip("已出 S 记录").Children(func() {
							mono(fmt.Sprint(stats.SCount), 12).Style(style.FontWeight(700), style.TextColor(poolAura.Mix(pureWhite, .28)))
						})
					})
					if !stats.Earliest.IsZero() {
						span := gacha.FormatTime(stats.Earliest, data.Location) + " - " + gacha.FormatTime(stats.Latest, data.Location)
						ui.Text(span).Style(style.FontSize(wishTextFootnote), style.TextColor(muted), style.SingleLine(true)).Tooltip(span)
					}
				})

				// Optical Bento KPI Strip: Real Orbital Average Gauge + S Count
				ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
					ui.Row().Style(style.Grow(1.25), style.Shrink(1), style.Padding(8, 10), style.Radius(13), style.Background(tileBg), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .08)), style.Align(style.Center), style.Gap(9)).Children(func() {
						ui.Box().Style(style.Width(36), style.Height(36), style.NoShrink(true)).PassThrough(true).Draw(func(pt *ui.Painter, r ui.Rect) {
							paintOrbitalGauge(pt, r, avgRatio, 2.5, style.RGBA(255, 255, 255, .13), avgColor, avgRatio > 0)
						})
						ui.Column().Style(style.MinWidth(0), style.Gap(1)).Children(func() {
							ui.Text("S 平均").Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
							mono(wishPoolStatValue(stats, fmt.Sprintf("%.1f 抽", stats.AveragePity)), 17).Style(style.FontWeight(700), style.TextColor(avgColor))
						})
					})
					ui.Column().Style(style.Grow(0.85), style.Shrink(1), style.Padding(8, 10), style.Radius(13), style.Background(tileBg), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .08)), style.Justify(style.Center), style.Gap(1)).Children(func() {
						ui.Text("S 统计").Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
						mono(wishPoolStatValue(stats, fmt.Sprintf("%d 条", stats.SCount)), 17).Style(style.FontWeight(700), style.TextColor(poolAura.Mix(pureWhite, .22)))
					})
				})

				// Secondary Metrics Row (累计 / 最欧 / 最非)
				ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Padding(0, 2), style.Align(style.Center)).Children(func() {
					ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
						ui.Text("累计").Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
						mono(wishPoolStatValue(stats, fmt.Sprintf("%d 抽", stats.SumPity)), 12).Style(style.FontWeight(600), style.TextColor(paper))
					})
					ui.Box().Style(style.Grow(1))
					ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
						ui.Text("最欧 / 最非").Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
						mono(wishPoolSpread(stats), 12).Style(style.FontWeight(600), style.TextColor(paper))
					})
				})

				ui.Box().Style(style.Width(style.Fill), style.Height(wishHairlineWidth), ui.GradientFill(ui.LinearGradient{
					Angle: 90,
					Stops: []ui.GradientStop{
						{Color: poolAura.Alpha(.30), At: 0},
						{Color: pureWhite.Alpha(.10), At: .45},
						{Color: style.Transparent, At: 1},
					},
				})).PassThrough(true)

				ui.Row().Style(style.Width(style.Fill), style.Height(20), style.Align(style.Center)).Children(func() {
					ui.Text("出货记录").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(paper), style.SingleLine(true))
					ui.Box().Style(style.Grow(1))
					ui.Textf("%d 条", stats.SCount).Style(style.FontSize(wishTextFootnote), style.TextColor(muted), style.SingleLine(true))
				})

				poolIdx := wishPoolIdx(pool)
				prepared := s.ensureWishPoolRows(data)[poolIdx]
				if len(prepared) == 0 {
					ui.ScrollView().Key("wish-records-"+string(pool)).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(wishRecordsMinHeight)).Scrollbars(true).Children(func() {
						ui.Text("尚无 S 级出货记录").Style(style.FontSize(wishTextBody), style.TextColor(muted), style.Padding(8, 0))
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
					ui.Text("更早的记录来自本地档案").Style(style.FontSize(wishTextFootnote), style.TextColor(muted))
				}
				if stats.Anomalous > 0 {
					ui.Textf("! %d 条异常抽数未计入平均", stats.Anomalous).Style(style.FontSize(wishTextFootnote), style.TextColor(s.wishWarningColor()))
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

func wishPoolSpread(stats gacha.PoolStatistics) string {
	if stats.SCount <= stats.Anomalous {
		return "—"
	}
	return fmt.Sprintf("%d / %d 抽", stats.MinPity, stats.MaxPity)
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
		return strings.TrimSuffix(item.Name, "角色卡"), true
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
			ui.Box().Key(pr.iconKey).Style(style.Width(wishIconSize), style.Height(wishIconSize), style.NoShrink(true), style.Radius(wishIconRadius), style.Background(style.RGBA(255, 255, 255, .07)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .08))).
				Role(ui.RoleImage).Label(pr.name + "，图片不可用").Children(func() {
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
							ui.Row().Style(style.Height(16), style.Padding(0, 5), style.Radius(5), style.Align(style.Center), style.Background(style.RGBA(255, 255, 255, .06)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .08))).Children(func() {
								ui.Text("未收录").Style(style.FontSize(10), style.TextColor(muted), style.SingleLine(true))
							})
						}
					})
				})
				ui.Column().Style(style.Width(wishRecordPityWidth), style.NoShrink(true), style.Align(style.End)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Align(style.Center), style.Gap(4)).Children(func() {
						if pr.featured {
							ui.Row().Style(style.Height(16), style.Padding(0, 4), style.Radius(5), style.Align(style.Center), style.Background(wishUpAccent.Alpha(.18))).Children(func() {
								ui.Text("up!").Style(style.FontSize(10), style.FontWeight(700), style.TextColor(wishUpAccent), style.SingleLine(true))
							})
						}
						ui.Text(pr.pityText).Style(style.Font(monoFont), style.FontSize(wishTextNumber), style.FontWeight(600), style.TextColor(bandColor), style.SingleLine(true))
					})
				})
			})
		})
	})
}

func (s *Shell) wishSnapshot(meta gacha.PoolMeta, luckTitle string) {
	summary := fmt.Sprintf("塔吉多统计 · %d 抽 · 平均 %s · 超过 %s", meta.DrawCount, meta.Average, meta.PlayerOver)
	summaryColor := muted
	if meta.RuleMismatch {
		summary += " · 规则表可能过期"
		summaryColor = s.wishWarningColor()
	}
	ui.Row().Key("wish-snapshot-"+string(meta.Pool)).Style(style.Width(style.Fill), style.Padding(6, 10), style.Radius(wishSnapshotRadius), style.Background(style.RGBA(255, 255, 255, .05)), style.BorderWidth(wishHairlineWidth), style.BorderColor(style.RGBA(255, 255, 255, .09)), style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Text(summary).Style(style.Font(monoFont), style.FontSize(wishTextIndex), style.TextColor(summaryColor), style.SingleLine(true), style.Grow(1), style.Shrink(1)).Tooltip(summary)
		if luckTitle != "" {
			aura := wishPoolAura(meta.Pool)
			ui.Row().Style(style.Height(21), style.Padding(0, 9), style.Radius(10.5), style.Align(style.Center), style.Background(aura.Alpha(.18)), style.BorderWidth(1), style.BorderColor(aura.Alpha(.42))).Children(func() {
				ui.Text(luckTitle).Style(style.FontSize(wishTextIndex), style.FontWeight(700), style.TextColor(aura.Mix(pureWhite, .32)), style.SingleLine(true))
			})
		}
	})
}

func (s *Shell) wishConfirmation(confirmation wishPageConfirmation) {
	c := ui.Current()
	ui.Overlay(func() {
		back := ui.Box().Key("wish-confirm-backdrop").Style(
			style.Width(style.Fill), style.Height(style.Fill),
			style.Background(func() style.Color {
				if prefs := c.Preferences(); prefs.HighContrast || prefs.ReduceTransparency {
					return ink
				}
				return ink.Alpha(wishBackdropOpacity)
			}),
		).Modal()
		back.Children(func() {
			ui.Column().Key("wish-confirm").Style(style.Position(style.Absolute), style.Left(style.Percent(50)), style.Top(style.Percent(50)), style.X(-wishConfirmWidth/2), style.Y(-wishConfirmOffsetY), style.Width(wishConfirmWidth), style.Padding(wishConfirmPadding), style.Gap(wishSpaceHero), style.Radius(sheetRadius), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 22, Blur: 56, Spread: 0, Color: style.RGBA(0, 0, 0, .50)})).
				Material(liquidGlass{Tint: style.RGBA(14, 16, 24, .76), OpaqueFill: s.theme.Surface}).
				Role(ui.RoleDialog).Label(confirmation.Title).Children(func() {
				ui.Text(confirmation.Title).Style(style.FontSize(wishTextDialog), style.FontWeight(700))
				ui.Text(confirmation.Body).Style(style.FontSize(wishTextHelp), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
				ui.Row().Style(style.Width(style.Fill), style.Gap(wishSpaceXL)).Children(func() {
					s.wishQuietButton("wish-cancel", "取消", false).Style(style.Grow(1)).AutoFocus().OnClick(func() { wishInvoke(confirmation.OnCancel) })
					s.wishQuietButton("wish-accept", confirmation.Accept, false).Style(style.Grow(1)).OnClick(func() { wishInvoke(confirmation.OnAccept) })
				})
			})
		})
		back.OverlayShortcut(0, ui.KeyEscape, func() {
			wishInvoke(confirmation.OnCancel)
		})
	})
}
