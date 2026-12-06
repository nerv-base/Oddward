// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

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

func (s *Shell) wishPage(c *ui.Context, data wishPageData) {
	toneText := s.toneText()
	width, height := c.Size()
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
	surface := s.pageSurface(c, "feature-surface", ui.RGBA(8, 11, 20, .54))
	surface.Children(func() {
		s.pageAura(c)
		ui.Column(c.Key("wish-header")).Absolute().Left(contentLeft).Right(wishInset).Top(wishHeaderTop).Gap(6).Children(func() {
			s.pageKicker(c, "WISH ARCHIVE")
			ui.Row(c).Height(wishHeaderHeight).Gap(wishSpaceXL).AlignItems(ui.Center).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(12).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, "抽卡分析").FontSize(wishTextTitle).FontWeight(700).SingleLine()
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
							ui.Row(c).Height(26).Padding(0, 10).Radius(13).AlignItems(ui.Center).Gap(8).
								Background(ui.RGBA(255, 255, 255, .06)).Border(1, ui.RGBA(255, 255, 255, .10)).Children(func() {
								mono(c, fmt.Sprintf("总计 %d 抽", totalDraws), 11.5).FontWeight(600).TextColor(paper.Alpha(.90))
								ui.Box(c).Size(1, 10).Background(ui.RGBA(255, 255, 255, .14))
								mono(c, fmt.Sprintf("S 级 %d 条", totalS), 11.5).FontWeight(700).TextColor(ui.Hex("#F5C451"))
							})
						}
					}
				})
				if !narrow {
					s.wishActions(c, data)
				}
			})
			if narrow {
				ui.Row(c).Height(wishActionsHeight).Gap(wishSpaceMD).Children(func() { s.wishActions(c, data) })
			}
			ui.Row(c.Key("wish-source")).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(wishSourceDotSize, wishSourceDotSize).Radius(wishSourceDotSize / 2).Background(toneText)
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
				ui.Text(c, source).FontSize(wishTextBody).TextColor(muted).SingleLine().Shrink(1).Tooltip(source)
			})
			if data.ImportReported && (data.Outside > 0 || data.Conflicts > 0) {
				ui.Text(c, fmt.Sprintf("上次导入：新增 %d 条 · 窗口外保留 %d 条 · 冲突保留本地 %d 条", data.NewCount, data.Outside, data.Conflicts)).FontSize(wishTextCaption).TextColor(muted)
			}
			if note := wishLinkNote(data.Tajiduo); note != "" {
				color := muted
				if data.Tajiduo.StatusWarn {
					color = s.wishWarningColor()
				}
				ui.Text(c, note).FontSize(wishTextCaption).TextColor(color).SingleLine().Shrink(1).Tooltip(note)
			}
		})
		if data.Loading || data.Failed || data.Corrupt || data.Archive.RoleID == "" {
			s.wishEmpty(c, data, cardsTop)
			return
		}
		highlighted := ui.Local(surface, "wish-highlight", func() string { return "" })
		nextHighlight := ""
		ui.Scroll(c.Key("wish-pools-scroll")).Absolute().Left(contentLeft).Right(wishInset).Top(cardsTop).Bottom(wishBottomInset).Scrollbars(true).Children(func() {
			var container ui.Element
			if narrow {
				container = ui.Column(c.Key("wish-pools")).FillWidth().Gap(wishCardGap)
			} else {
				container = ui.Row(c.Key("wish-pools")).FillWidth().Gap(wishCardGap).AlignItems(ui.Stretch)
			}
			container.Children(func() {
				cardW := (available - 2*wishCardGap) / 3
				cardH := height - cardsTop - wishBottomInset
				for _, pool := range []gacha.Pool{gacha.Limited, gacha.Permanent, gacha.Weapon} {
					w, h := cardW, cardH
					if narrow {
						w, h = available, wishNarrowCardH
					}
					s.wishPool(c, data, pool, w, h, *highlighted, &nextHighlight)
				}
			})
		})
		if nextHighlight != *highlighted {
			*highlighted = nextHighlight
			c.Invalidate()
		}
	})
	if s.wishIconsEnabled() && !s.wishIcons.active && len(s.wishIcons.wanted) > 0 {
		c.Invalidate()
	}
	if data.Confirm != nil {
		s.wishConfirmation(c, *data.Confirm)
	}
}

func (s *Shell) wishQuietButton(c *ui.Context, key, label string, disabled bool) ui.Element {
	return s.quietButton(c, key, label, disabled).Height(wishActionsHeight).Radius(19).Padding(0, 14)
}

// wishSplitHalf is one half of the split key: the outer capsule owns the glass
// fill, border and rounding so the two halves read as one unified pill.
func (s *Shell) wishSplitHalf(c *ui.Context, key, label string, disabled bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Height(wishActionsHeight).Padding(0, 14).Justify(ui.Center).AlignItems(ui.Center).TextColor(paper).Disabled(disabled).DimDisabled(false)
	fill := ui.Transparent
	if disabled {
		b.TextColor(ui.Hex("#6E7482"))
	} else if b.Pressed() {
		fill = ui.RGBA(255, 255, 255, .18)
	} else if b.Hovered() || b.FocusVisible() {
		fill = ui.RGBA(255, 255, 255, .11)
	}
	s.controlFill(b, fill)
	b.Children(func() { ui.Text(c, label).FontSize(13).FontWeight(500).SingleLine() })
	return b
}

func (s *Shell) wishActions(c *ui.Context, data wishPageData) {
	s.wishQuietButton(c, "wish-role", "角色档案 ▾", data.Loading || data.Busy).Label("角色档案").Menu(func(m *ui.Menu) {
		if len(data.Roles) == 0 {
			m.Item("尚无角色档案").Disabled(true)
		}
		for _, role := range data.Roles {
			if m.Item("角色 "+role).Radio(role == data.RoleID || role == data.Archive.RoleID).Chosen() && data.OnRole != nil {
				data.OnRole(role)
			}
		}
		if data.RoleID != "" || data.Archive.RoleID != "" {
			m.Separator()
			if m.Item("删除本地记录").Chosen() {
				wishInvoke(data.OnDelete)
			}
		}
	})
	s.wishUpdateControl(c, data)
	if data.Archive.RoleID != "" || len(data.Roles) > 0 {
		s.wishQuietButton(c, "wish-import", "导入", data.Loading || data.Busy).OnClick(func() { wishInvoke(data.OnImport) })
		s.wishQuietButton(c, "wish-export", "导出 ▾", data.Loading || data.Busy || data.Failed || data.Corrupt || data.Archive.RoleID == "").Label("导出").Menu(func(m *ui.Menu) {
			if m.Item("Oddward 完整格式").Chosen() && data.OnExport != nil {
				data.OnExport(false)
			}
			if m.Item("NTEUID 互通格式（不含 luck）").Chosen() && data.OnExport != nil {
				data.OnExport(true)
			}
		})
	}
}

func (s *Shell) wishUpdateControl(c *ui.Context, data wishPageData) {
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
		var main, more ui.Element
		outerBg := ui.RGBA(255, 255, 255, .07)
		outerBorder := ui.RGBA(255, 255, 255, .13)
		if !disabled {
			outerBg = s.tone().Alpha(.16)
			outerBorder = s.toneText().Alpha(.42)
		}
		outer := ui.Row(c).Height(wishActionsHeight).Radius(19).Clip().Border(wishHairlineWidth, outerBorder).Background(outerBg).AlignItems(ui.Stretch)
		outer.Children(func() {
			text := label
			if !t.NeedsRelink {
				text = "↻ " + label
			}
			main = s.wishSplitHalf(c, "wish-update", text, disabled).Label(label)
			main.OnClick(func() { wishInvoke(t.OnUpdate) })
			ui.Box(c).Width(wishHairlineWidth).Height(wishActionsHeight).Background(ui.RGBA(255, 255, 255, .12))
			more = s.wishSplitHalf(c, "wish-update-more", "▾", data.Loading).Label("塔吉多关联").Padding(0, 11)
			more.Menu(func(m *ui.Menu) {
				if m.Item("解除关联").Chosen() {
					wishInvoke(t.OnUnlink)
				}
			})
		})
		if main.Hovered() || main.FocusVisible() || more.Hovered() || more.FocusVisible() {
			outer.Border(wishHairlineWidth, s.toneText().Alpha(.72))
		}
	case t.Linkable:
		s.wishQuietButton(c, "wish-update", "关联塔吉多", data.Loading || t.Fetching).OnClick(func() { wishInvoke(t.OnUpdate) })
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

func (s *Shell) wishEmpty(c *ui.Context, data wishPageData, top float32) {
	ui.Column(c.Key("wish-empty")).Absolute().Left(contentLeft).Right(wishInset).Top(top).
		Padding(wishEmptyPadding).Gap(wishSpaceXXL).Radius(wishCardRadius).Clip().
		Material(crystallineSurface{}).Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, .24)).Children(func() {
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
		ui.Text(c, title).FontSize(wishTextDialog).FontWeight(700)
		ui.Text(c, body).FontSize(wishTextHelp).TextColor(muted).LineHeight(wishBodyLineHeight)
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if data.Failed && !data.Corrupt {
				s.accentButton(c, "wish-retry", "重试读取").Disabled(data.Busy).OnClick(func() { wishInvoke(data.OnRetry) })
			} else if !data.Loading {
				s.accentButton(c, "wish-empty-import", "导入抽卡记录").Disabled(data.Busy).OnClick(func() { wishInvoke(data.OnImport) })
				if !data.Tajiduo.Linkable && s.Model.NormalMode {
					s.quietButton(c, "wish-empty-account", "启动游戏并保存账号", false).OnClick(func() {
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

func (s *Shell) wishWarningColor() ui.Color {
	s.ensureAccentCache()
	return s.accentCache.warning
}

func wishPoolStatValue(stats gacha.PoolStatistics, value string) string {
	if stats.SCount <= stats.Anomalous {
		return "—"
	}
	return value
}

func wishPoolAura(pool gacha.Pool) ui.Color {
	switch pool {
	case gacha.Limited:
		return ui.Hex("#F5C451") // Radiant solar gold for Limited banners
	case gacha.Permanent:
		return ui.Hex("#5AC8FA") // Iridescent sapphire cyan for Standard
	default:
		return ui.Hex("#C084FC") // Electric amethyst for Arc Discs
	}
}

func wishPoolAvgColor(pool gacha.Pool, stats gacha.PoolStatistics) ui.Color {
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
		return ui.Hex("#F5C451")
	default:
		return wishPityGreen
	}
}

func (s *Shell) wishPool(c *ui.Context, data wishPageData, pool gacha.Pool, width, height float32, highlight string, nextHighlight *string) {
	stats := data.Stats.Pools[pool]
	name := wishPoolName(pool)
	poolAura := wishPoolAura(pool)
	avgColor := wishPoolAvgColor(pool, stats)
	avgRatio := float32(0)
	if stats.SCount > stats.Anomalous && stats.AveragePity > 0 {
		avgRatio = float32(gacha.Ratio(pool, int(math.Round(stats.AveragePity))))
	}
	prefs := c.Preferences()
	opaque := prefs.HighContrast || prefs.ReduceTransparency
	tileBg := ui.RGBA(255, 255, 255, .045)
	if opaque {
		tileBg = s.theme.SurfaceHover
	}
	ui.Column(c.Key("wish-pool-"+string(pool))).Label(name).Role(ui.RoleGroup).
		Width(width).Height(height).Shrink(0).Radius(wishCardRadius).Clip().
		Material(crystallineSurface{Aura: poolAura, Accent: poolAura}).
		Shadow(0, 14, 34, -4, ui.RGBA(0, 0, 0, .30)).Children(func() {
		ui.Column(c).FillWidth().Grow(1).MinHeight(0).Padding(wishCardPaddingY, wishCardPaddingX).Gap(8).Children(func() {
			// Pool Title + Signature Prism Dot + Count Pill
			ui.Column(c).FillWidth().Gap(3).Children(func() {
				ui.Row(c).FillWidth().Height(wishPoolHeaderHeight).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Box(c).Size(7, 7).Radius(3.5).Background(poolAura).Shadow(0, 0, 10, 0, poolAura.Alpha(.75)).PassThrough()
					ui.Text(c, name).FontSize(wishTextPool).FontWeight(700).TextColor(paper).SingleLine().Grow(1).Shrink(1)
					ui.Row(c).Height(22).Padding(0, 10).Radius(11).AlignItems(ui.Center).
						Background(poolAura.Alpha(.15)).Border(1, poolAura.Alpha(.38)).Tooltip("已出 S 记录").Children(func() {
						mono(c, fmt.Sprint(stats.SCount), 12).FontWeight(700).TextColor(poolAura.Mix(pureWhite, .28))
					})
				})
				if !stats.Earliest.IsZero() {
					span := gacha.FormatTime(stats.Earliest, data.Location) + " - " + gacha.FormatTime(stats.Latest, data.Location)
					ui.Text(c, span).FontSize(wishTextFootnote).TextColor(muted).SingleLine().Tooltip(span)
				}
			})

			// Optical Bento KPI Strip: Real Orbital Average Gauge + S Count
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Row(c).Grow(1.25).Shrink(1).Padding(8, 10).Radius(13).Background(tileBg).
					Border(1, ui.RGBA(255, 255, 255, .08)).AlignItems(ui.Center).Gap(9).Children(func() {
					ui.Box(c).Size(36, 36).Shrink(0).PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
						paintOrbitalGauge(pt, r, avgRatio, 2.5, ui.RGBA(255, 255, 255, .13), avgColor, avgRatio > 0)
					})
					ui.Column(c).MinWidth(0).Gap(1).Children(func() {
						ui.Text(c, "S 平均").FontSize(11).TextColor(muted).SingleLine()
						mono(c, wishPoolStatValue(stats, fmt.Sprintf("%.1f 抽", stats.AveragePity)), 17).FontWeight(700).TextColor(avgColor)
					})
				})
				ui.Column(c).Grow(0.85).Shrink(1).Padding(8, 10).Radius(13).Background(tileBg).
					Border(1, ui.RGBA(255, 255, 255, .08)).Justify(ui.Center).Gap(1).Children(func() {
					ui.Text(c, "S 统计").FontSize(11).TextColor(muted).SingleLine()
					mono(c, wishPoolStatValue(stats, fmt.Sprintf("%d 条", stats.SCount)), 17).FontWeight(700).TextColor(poolAura.Mix(pureWhite, .22))
				})
			})

			// Secondary Metrics Row (累计 / 最欧 / 最非)
			ui.Row(c).FillWidth().Gap(8).Padding(0, 2).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "累计").FontSize(11).TextColor(muted).SingleLine()
					mono(c, wishPoolStatValue(stats, fmt.Sprintf("%d 抽", stats.SumPity)), 12).FontWeight(600).TextColor(paper)
				})
				ui.Box(c).Grow(1)
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "最欧 / 最非").FontSize(11).TextColor(muted).SingleLine()
					mono(c, wishPoolSpread(stats), 12).FontWeight(600).TextColor(paper)
				})
			})

			ui.Box(c).FillWidth().Height(wishHairlineWidth).PassThrough().LinearGradient(ui.LinearGradient{
				Angle: 90,
				Stops: []ui.GradientStop{
					{Color: poolAura.Alpha(.30), At: 0},
					{Color: pureWhite.Alpha(.10), At: .45},
					{Color: ui.Transparent, At: 1},
				},
			})

			ui.Row(c).FillWidth().Height(20).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "出货记录").FontSize(12).FontWeight(600).TextColor(paper).SingleLine()
				ui.Box(c).Grow(1)
				ui.Text(c, fmt.Sprintf("%d 条", stats.SCount)).FontSize(wishTextFootnote).TextColor(muted).SingleLine()
			})

			poolIdx := wishPoolIdx(pool)
			prepared := s.ensureWishPoolRows(data)[poolIdx]
			if len(prepared) == 0 {
				ui.Scroll(c.Key("wish-records-" + string(pool))).FillWidth().Grow(1).MinHeight(wishRecordsMinHeight).Scrollbars(true).Children(func() {
					ui.Text(c, "尚无 S 级出货记录").FontSize(wishTextBody).TextColor(muted).Padding(8, 0)
				})
			} else {
				ls := &s.wish.view.lists[poolIdx]
				ls.Key = func(rowIdx int) any {
					if rowIdx >= 0 && rowIdx < len(prepared) {
						return prepared[rowIdx].index
					}
					return rowIdx
				}
				ui.List(c.Key("wish-records-"+string(pool)), ls, len(prepared), func(rowIdx int) {
					if rowIdx < 0 || rowIdx >= len(prepared) {
						return
					}
					ui.Box(c).FillWidth().Height(wishRowHeight+wishRowGap).Padding(0, 0, wishRowGap, 0).Children(func() {
						s.wishPreparedRecord(c, data, &prepared[rowIdx], highlight, nextHighlight)
					})
				}).FillWidth().Grow(1).MinHeight(wishRecordsMinHeight).Scrollbars(true)
			}

			now := data.Now
			if now.IsZero() {
				now = s.now
			}
			if !now.IsZero() && !stats.Earliest.IsZero() && stats.Earliest.Before(now.AddDate(0, -6, 0)) {
				ui.Text(c, "更早的记录来自本地档案").FontSize(wishTextFootnote).TextColor(muted)
			}
			if stats.Anomalous > 0 {
				ui.Text(c, fmt.Sprintf("! %d 条异常抽数未计入平均", stats.Anomalous)).FontSize(wishTextFootnote).TextColor(s.wishWarningColor())
			}
			if data.Stats.Tajiduo != nil {
				for _, meta := range data.Stats.Tajiduo.Pools {
					if meta.Pool == pool {
						s.wishSnapshot(c, meta, data.Stats.Tajiduo.LuckTitle)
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

func wishPityBarColor(pool gacha.Pool, pity int) ui.Color {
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

func (s *Shell) wishPreparedRecord(c *ui.Context, data wishPageData, pr *wishPreparedRow, highlight string, nextHighlight *string) {
	toneText := s.toneText()
	prefs := c.Preferences()
	opaque := prefs.HighContrast || prefs.ReduceTransparency
	bandColor := toneText
	if pr.band == gacha.Boosted || pr.band == gacha.Abnormal {
		bandColor = s.wishWarningColor()
	}
	row := ui.Row(c.Key(pr.rowKey)).Height(wishRowHeight).FillWidth().
		Padding(0, 4).Gap(6).AlignItems(ui.Center).Radius(8).TextColor(paper)
	var record ui.Element
	row.Children(func() {
		var img *ui.Bitmap
		if data.Image != nil {
			img = data.Image(pr.itemID)
		}
		iconKey := c.Key(pr.iconKey)
		if img != nil {
			ui.Image(iconKey, img).Size(wishIconSize, wishIconSize).Shrink(0).Radius(wishIconRadius).Fit(ui.Contain).Label(pr.name)
		} else {
			ui.Box(iconKey).Size(wishIconSize, wishIconSize).Shrink(0).Radius(wishIconRadius).
				Background(ui.RGBA(255, 255, 255, .07)).Border(1, ui.RGBA(255, 255, 255, .08)).
				Role(ui.RoleImage).Label(pr.name + "，图片不可用").Children(func() {
				ui.Text(c, pr.initial).FontSize(wishTextIcon).TextColor(muted).Absolute().Left(wishIconInitialLeft).Top(wishIconInitialTop).PassThrough()
				if pr.isArc {
					ui.Text(c, "◇").FontSize(wishTextIndex).TextColor(muted).Absolute().Right(wishIconCornerRight).Bottom(wishIconCornerBottom).PassThrough()
				}
			})
		}
		record = ui.ButtonBase(c.Key(pr.btnKey)).Label(pr.label).Tooltip(pr.label).Grow(1).MinWidth(0).Height(wishRowHeight).TextColor(paper)
		record.OnClick(func() { record.Focus() }).Children(func() {
			ui.Row(c).FillWidth().Height(wishRowHeight).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Box(c).Grow(1).MinWidth(0).Height(wishRowHeight).Children(func() {
					fill := pr.barFill
					bar := ui.Box(c.Key(pr.barKey)).Absolute().Left(0).Top(wishRecordBarInsetTop).Bottom(wishRecordBarInsetBottom).
						WidthPercent(pr.barPct).Radius(wishRecordBarRadius).PassThrough()
					if opaque {
						bar.Background(fill.Mix(ink, wishOpaqueBarMix))
					} else {
						bar.LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
							{Color: fill.Alpha(.36), At: 0},
							{Color: fill.Alpha(.13), At: .68},
							{Color: fill.Alpha(0), At: 1},
						}})
						// Luminous leading spine anchors each S-rank spectrum ribbon.
						ui.Box(c).Absolute().Left(0).Top(wishRecordBarInsetTop + 2).Bottom(wishRecordBarInsetBottom + 2).
							Width(2.5).Radius(1.25).Background(fill.Mix(pureWhite, .20)).PassThrough()
					}
					ui.Row(c).FillWidth().Height(wishRowHeight).Padding(0, 8).Gap(6).AlignItems(ui.Center).Children(func() {
						title := ui.Text(c, pr.name).FontSize(wishTextBody).FontWeight(600).SingleLine().Grow(1).Shrink(1)
						if !pr.known {
							title.Font(wishMonospace)
							ui.Row(c).Height(16).Padding(0, 5).Radius(5).AlignItems(ui.Center).
								Background(ui.RGBA(255, 255, 255, .06)).Border(1, ui.RGBA(255, 255, 255, .08)).Children(func() {
								ui.Text(c, "未收录").FontSize(10).TextColor(muted).SingleLine()
							})
						}
					})
				})
				ui.Column(c).Width(wishRecordPityWidth).Shrink(0).AlignItems(ui.End).Children(func() {
					ui.Row(c).FillWidth().Justify(ui.End).AlignItems(ui.Center).Gap(4).Children(func() {
						if pr.featured {
							ui.Row(c).Height(16).Padding(0, 4).Radius(5).AlignItems(ui.Center).
								Background(wishUpAccent.Alpha(.18)).Children(func() {
								ui.Text(c, "up!").FontSize(10).FontWeight(700).TextColor(wishUpAccent).SingleLine()
							})
						}
						ui.Text(c, pr.pityText).Font(monoFont).FontSize(wishTextNumber).FontWeight(600).TextColor(bandColor).SingleLine()
					})
				})
			})
		})
	})
	if row.Hovered() || record.Focused() {
		*nextHighlight = pr.itemID
	}
	fill := ui.Transparent
	if highlight == pr.itemID {
		fill = toneText.Alpha(wishHighlightOpacity)
		if opaque {
			fill = toneText.Mix(ink, wishOpaqueHighlightMix)
		}
	}
	row.Background(fill)
}

func (s *Shell) wishSnapshot(c *ui.Context, meta gacha.PoolMeta, luckTitle string) {
	summary := fmt.Sprintf("塔吉多统计 · %d 抽 · 平均 %s · 超过 %s", meta.DrawCount, meta.Average, meta.PlayerOver)
	summaryColor := muted
	if meta.RuleMismatch {
		summary += " · 规则表可能过期"
		summaryColor = s.wishWarningColor()
	}
	ui.Row(c.Key("wish-snapshot-"+string(meta.Pool))).FillWidth().Padding(6, 10).Radius(wishSnapshotRadius).
		Background(ui.RGBA(255, 255, 255, .05)).Border(wishHairlineWidth, ui.RGBA(255, 255, 255, .09)).
		AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, summary).Font(monoFont).FontSize(wishTextIndex).TextColor(summaryColor).SingleLine().Grow(1).Shrink(1).Tooltip(summary)
		if luckTitle != "" {
			aura := wishPoolAura(meta.Pool)
			ui.Row(c).Height(21).Padding(0, 9).Radius(10.5).AlignItems(ui.Center).
				Background(aura.Alpha(.18)).Border(1, aura.Alpha(.42)).Children(func() {
				ui.Text(c, luckTitle).FontSize(wishTextIndex).FontWeight(700).TextColor(aura.Mix(pureWhite, .32)).SingleLine()
			})
		}
	})
}

func (s *Shell) wishConfirmation(c *ui.Context, confirmation wishPageConfirmation) {
	ui.Overlay(c, func() {
		backdrop := ink.Alpha(wishBackdropOpacity)
		if prefs := c.Preferences(); prefs.HighContrast || prefs.ReduceTransparency {
			backdrop = ink
		}
		back := ui.Box(c.Key("wish-confirm-backdrop")).Fill().Background(backdrop).Modal()
		back.Children(func() {
			ui.Column(c.Key("wish-confirm")).Absolute().LeftPercent(50).TopPercent(50).
				Translate(-wishConfirmWidth/2, -wishConfirmOffsetY).Width(wishConfirmWidth).
				Padding(wishConfirmPadding).Gap(wishSpaceHero).Radius(sheetRadius).Clip().
				Material(liquidGlass{Tint: ui.RGBA(14, 16, 24, .76), OpaqueFill: s.theme.Surface}).
				Shadow(0, 22, 56, 0, ui.RGBA(0, 0, 0, .50)).
				Role(ui.RoleDialog).Label(confirmation.Title).Children(func() {
				ui.Text(c, confirmation.Title).FontSize(wishTextDialog).FontWeight(700)
				ui.Text(c, confirmation.Body).FontSize(wishTextHelp).TextColor(muted).LineHeight(wishBodyLineHeight)
				ui.Row(c).FillWidth().Gap(wishSpaceXL).Children(func() {
					s.wishQuietButton(c, "wish-cancel", "取消", false).Grow(1).AutoFocus().OnClick(func() { wishInvoke(confirmation.OnCancel) })
					s.wishQuietButton(c, "wish-accept", confirmation.Accept, false).Grow(1).OnClick(func() { wishInvoke(confirmation.OnAccept) })
				})
			})
		})
		if back.OverlayShortcut(0, ui.KeyEscape) {
			wishInvoke(confirmation.OnCancel)
		}
	})
}
