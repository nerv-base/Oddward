// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

var (
	playTimeModalTransition = &ui.Transition{
		Pose:         true,
		Opacity:      true,
		Animation:    ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.08}},
		ExitDuration: 160 * time.Millisecond,
		ExitEase:     ui.EaseOut,
	}
	playTimeSlideTransition = &ui.Transition{
		Pose:         true,
		Opacity:      true,
		Animation:    ui.Animation{Duration: 210 * time.Millisecond, Ease: pageEaseOut},
		ExitDuration: 120 * time.Millisecond,
		ExitEase:     ui.EaseOut,
	}
	playTimeBannerTransition = &ui.Transition{
		Pose:         true,
		Opacity:      true,
		Animation:    ui.Animation{Duration: 200 * time.Millisecond, Ease: pageEaseOut},
		ExitDuration: 130 * time.Millisecond,
		ExitEase:     ui.EaseOut,
	}
)

func playTimeCalendarKey(pt state.PlayTimeState) string {
	return fmt.Sprintf("%d:%d:%d", pt.CalendarMode, pt.SelectedYear, pt.SelectedMonth)
}

func (s *Shell) playTimeModalMotionAttrs() []style.Attr {
	if !s.motion() {
		return nil
	}
	return []style.Attr{
		style.Enter(style.Y(18), style.Scale(0.94), style.Opacity(0)),
		style.Exit(style.Y(10), style.Scale(0.97), style.Opacity(0)),
		ui.Animate(playTimeModalTransition),
	}
}

func (s *Shell) playTimeSlideMotionAttrs(dir int8) []style.Attr {
	if !s.motion() {
		return nil
	}
	if dir == 0 {
		return []style.Attr{
			style.Enter(style.Y(8), style.Scale(0.985), style.Opacity(0)),
			style.Exit(style.Y(-4), style.Opacity(0)),
			ui.Animate(playTimeSlideTransition),
		}
	}
	dx := float32(dir) * 20
	return []style.Attr{
		style.Enter(style.X(dx), style.Opacity(0)),
		style.Exit(style.X(-dx*0.5), style.Opacity(0)),
		ui.Animate(playTimeSlideTransition),
	}
}

func (s *Shell) playTimeBannerMotionAttrs() []style.Attr {
	if !s.motion() {
		return nil
	}
	return []style.Attr{
		style.Enter(style.Y(10), style.Scale(0.98), style.Opacity(0)),
		style.Exit(style.Y(8), style.Opacity(0)),
		ui.Animate(playTimeBannerTransition),
	}
}

func (s *Shell) playTimeDialogMount() {
	c := ui.Current()
	sig := s.ensureSignals()

	ui.Overlay(func() {
		ui.Box().Key("playtime-backdrop").Style(
			style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			style.Background(style.RGBA(5, 7, 14, .48)),
			style.Dynamic(func() style.Attr {
				prefs := c.Preferences()
				return style.Of(s.overlayBackdropMotionAttrs(prefs.HighContrast || prefs.ReduceTransparency)...)
			}),
		)

		wrapAttrs := []style.Attr{
			style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			style.Justify(style.Center), style.Align(style.Center),
			style.Padding(sheetInset),
		}
		if s.stationTheme() {
			wrapAttrs = append(wrapAttrs, style.Padding(0, 0, 0, railWidth))
		}
		wrapAttrs = append(wrapAttrs, s.playTimeModalMotionAttrs()...)
		wrap := ui.Row().Key("playtime-modal-wrap").Style(wrapAttrs...).PassThrough(true).Modal()
		wrap.OverlayShortcut(0, ui.KeyEscape, func() {
			s.Dispatch(state.Event{Kind: state.Dismiss})
		})
		wrap.Children(func() {
			panel := ui.Column().Key("playtime-panel").
				Role(ui.RoleDialog).Label(Localize("游戏时长统计")).
				Style(
					style.Width(func() style.Length { return style.Px(min(playTimeDialogWidth, c.Size().Get().Width-2*sheetInset)) }),
					style.Height(func() style.Length { return style.Px(min(playTimeDialogHeight, c.Size().Get().Height-2*sheetInset)) }),
					style.Padding(18, 24, 14, 24), style.Gap(10),
					style.Radius(playTimeDialogRadius), style.Overflow(style.Clip),
					style.Shadow(style.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: -2, Color: style.RGBA(0, 0, 0, .56)}),
				).
				Style(style.Background(albumBase)).
				OnPressOutside(func() {
					if s.Model.PlayTime.ConfirmDeleteID == 0 {
						s.Dispatch(state.Event{Kind: state.Dismiss})
					}
				})

			if s.stationTheme() {
				panel.Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(0), style.Padding(stationHeadingTop, stationInset, 14, stationInset), style.Dynamic(func() style.Attr {
					if c.Size().Get().Height < 680 {
						return style.Gap(11)
					}
					return style.Gap(15)
				}), style.Background(bezel))
			}
			panel.Children(func() {
				if s.stationTheme() {
					canvas("time-base").Style(stationSurface(s.tone())).PassThrough(true)
				} else {
					// Ambient orbital tint in top-left corner.
					ui.Box().Style(
						style.Position(style.Absolute), style.Left(-140), style.Top(-170), style.Width(380), style.Height(320),
						style.Dynamic(func() style.Attr {
							tone := sig.tone.Get()
							return ui.GradientFill(ui.RadialGradient{
								Radius: 190,
								Stops: []ui.GradientStop{
									{Color: tone.Alpha(.15), At: 0},
									{Color: style.Transparent, At: 1},
								},
							})
						}),
					).PassThrough(true)

				}
				// 页眉和切换栏保持在滚动区域之外。
				ui.Dynamic(func() {
					_ = sig.overlayContent.Get()
					_ = sig.tone.Get()
					s.playTimeHeaderRow()
				})

				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.RGBA(255, 255, 255, .10)))

				if s.stationTheme() {
					ui.Dynamic(func() {
						_ = sig.overlayContent.Get()
						_ = sig.tone.Get()
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(4, 0)).Children(func() {
							s.playTimeTabs()
							ui.Box().Style(style.Grow(1))
							if s.Model.PlayTime.Tab == state.PlayTimeTabOverview && s.Model.PlayTime.CalendarMode != state.PlayTimeCalMonth {
								s.playTimeRanges(sig)
							}
						})
					})
				}
				// Animated inline notice bar.
				ui.Show(sig.playtimeNoticeShown, func() {
					wrapNotice := ui.Box().Key("playtime-notice-wrap").Style(append([]style.Attr{style.Width(style.Fill)}, s.playTimeBannerMotionAttrs()...)...)
					wrapNotice.Children(func() {
						ui.Dynamic(func() {
							_ = sig.overlayContent.Get()
							_ = sig.tone.Get()
							s.playTimeNoticeBar()
						})
					})
				})

				// Scrollable content area with smooth animated tab switching.
				ui.ScrollView().Key("playtime-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Scrollbars(true).Children(func() {
					ui.DynamicOn(sig.playtimeTab.Get, func(tab state.PlayTimeTab) {
						dir := ui.Untrack(sig.playtimeTabDir.Get)
						paneAttrs := []style.Attr{style.Width(style.Fill), style.Gap(10), style.Padding(0, 4, 2, 0)}
						paneAttrs = append(paneAttrs, s.playTimeSlideMotionAttrs(dir)...)
						key := "playtime-pane-overview"
						if tab == state.PlayTimeTabRecords {
							key = "playtime-pane-records"
						}
						ui.Column().Key(key).Style(paneAttrs...).Children(func() {
							if tab == state.PlayTimeTabRecords {
								ui.Dynamic(func() {
									_ = sig.overlayContent.Get()
									_ = sig.tone.Get()
									s.playTimeRecordsTab(s.playtime.snapshot, s.Model.PlayTime, s.toneText())
								})
							} else {
								ui.DynamicOn(func() bool {
									_ = sig.playtimeCalKey.Get()
									return s.stationTheme() && s.Model.PlayTime.CalendarMode == state.PlayTimeCalMonth
								}, func(month bool) {
									if month {
										s.playTimeActivityCardMount(sig)
									} else {
										s.playTimeOverviewMount(sig)
									}
								})
							}
						})
					})
				})

				ui.Show(sig.playtimeConfirmDel, func() {
					ui.Dynamic(func() {
						_ = sig.overlayContent.Get()
						s.playTimeDeleteDialog(s.Model.PlayTime.ConfirmDeleteID, s.playtime.snapshot.Sessions)
					})
				})

				// Footer row.
				ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
					mono("ESC", 10).Style(style.Padding(2, 7), style.Radius(6), style.Background(style.RGBA(255, 255, 255, .07)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .10)), style.TextColor(muted))
					ui.Text(Localize("关闭当前面板")).Style(style.FontSize(11.5), style.TextColor(muted), style.SingleLine(true))
					ui.Box().Style(style.Grow(1))
					ui.Text(Localize("仅统计通过 Oddward 启动的会话 · 跨零点按本地自然日拆分 · 数据仅保存在本地")).
						Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
				})
			})
		})
	})
}

func (s *Shell) playTimeTabs() {
	pt := s.Model.PlayTime
	snap := s.playtime.snapshot
	toneText := s.toneText()
	tabs := ui.Row().Key("playtime-tabs").Style(style.Height(34), style.Gap(3), style.Align(style.Center))
	if s.stationTheme() {
		tabs.Style(style.Height(38), style.Gap(12))
	}
	tabs.Children(func() {
		overview := pt.Tab == state.PlayTimeTabOverview
		selectCalendar := func(mode state.PlayTimeCalendarMode) {
			s.ensureSignals().playtimeHoverCal.Set("")
			s.Dispatch(state.Event{Kind: state.PlayTimeSelectTab, PlayTime: state.PlayTimePayload{Tab: state.PlayTimeTabOverview}})
			if s.stationTheme() && pt.CalendarMode != mode {
				s.Dispatch(state.Event{Kind: state.PlayTimeSelectCalendarMode, Now: s.now, PlayTime: state.PlayTimePayload{CalendarMode: mode}})
			}
		}
		month := s.stationTheme() && pt.CalendarMode == state.PlayTimeCalMonth
		s.playTimeChoice("playtime-tab-overview", Localize("统计概览"), overview && !month, toneText, s.stationTheme(), func() { selectCalendar(state.PlayTimeCalHeatmap) })
		if s.stationTheme() {
			s.playTimeChoice("playtime-cal-month", Localize("月度日历"), overview && month, toneText, s.stationTheme(), func() { selectCalendar(state.PlayTimeCalMonth) })
		}
		recLabel := Localize("游玩记录")
		if len(snap.Sessions) > 0 {
			recLabel = fmt.Sprintf(Localize("游玩记录 (%d)"), len(snap.Sessions))
		}
		s.playTimeChoice("playtime-tab-records", recLabel, pt.Tab == state.PlayTimeTabRecords, toneText, s.stationTheme(), func() {
			s.Dispatch(state.Event{Kind: state.PlayTimeSelectTab, PlayTime: state.PlayTimePayload{Tab: state.PlayTimeTabRecords}})
		})
	})
}

func (s *Shell) playTimeHeaderRow() {
	toneText := s.toneText()
	pt := s.Model.PlayTime
	snap := s.playtime.snapshot
	sum, live := s.playTimeLiveSummary()

	header := ui.Row().Key("playtime-header").Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12))
	if s.stationTheme() {
		header.Style(style.Height(stationHeadingHeight), style.NoShrink(true))
	}
	header.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {

			ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
				if s.stationTheme() {
					stationTitle(Localize("游戏时长"), toneText)
				} else {
					ui.Text(Localize("游戏时长统计")).Style(style.FontSize(28), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true))
					stationWave(toneText)
				}
				if sum.ActiveRunning {
					ui.Row().Style(style.Height(22), style.Padding(0, 9), style.Gap(5), style.Radius(11), style.Align(style.Center), style.Background(wishPityGreen.Alpha(.16)), style.BorderWidth(1), style.BorderColor(wishPityGreen.Alpha(.42))).Children(func() {
						ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(wishPityGreen))
						mono(Localize("游玩中 ")+state.FormatPlayTimeLive(live), 11).Style(style.FontWeight(700), style.TextColor(wishPityGreen))
					})
				}
			})
		})

		if !s.stationTheme() {
			s.playTimeTabs()
		}

		exportHeight := float32(30)
		if s.stationTheme() {
			exportHeight = 40
		}
		noData := len(snap.Sessions) == 0 || pt.Busy
		s.quietIconButton("playtime-export-json", Localize("导出 JSON"), "export", noData).Style(style.Height(exportHeight)).OnClick(func() {
			s.Dispatch(state.Event{Kind: state.PlayTimeRequestExport, PlayTime: state.PlayTimePayload{ExportFormat: state.PlayTimeExportJSON}})
		})
		s.quietIconButton("playtime-export-csv", Localize("导出 CSV"), "export", noData).Style(style.Height(exportHeight)).OnClick(func() {
			s.Dispatch(state.Event{Kind: state.PlayTimeRequestExport, PlayTime: state.PlayTimePayload{ExportFormat: state.PlayTimeExportCSV}})
		})

		if s.stationTheme() {
			s.quietIconButton("playtime-close", Localize("返回主页"), "\uE80F", false).Label(Localize("关闭面板")).OnClick(func() { s.Dispatch(state.Event{Kind: state.Dismiss}) })
			return
		}
		s.iconButton("playtime-close", Localize("关闭面板"), "\uE8BB", 32, func() {
			s.Dispatch(state.Event{Kind: state.Dismiss})
		})
	})
}

func (s *Shell) playTimeNoticeBar() {
	pt := s.Model.PlayTime
	msg := pt.Notice
	isErr := pt.NoticeIsError
	if msg == "" {
		msg = pt.Error
		isErr = true
	}
	if msg == "" {
		return
	}
	toneText := s.toneText()
	bg := toneText.Alpha(.14)
	border := toneText.Alpha(.36)
	fg := paper
	if isErr {
		bg = homeTransferNoteFill
		border = warning.Alpha(.42)
		fg = s.wishWarningColor()
	}
	ui.Row().Key("playtime-notice").Style(style.Width(style.Fill), style.Padding(7, 12), style.Radius(12), style.Background(bg), style.BorderWidth(1), style.BorderColor(border), style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Text(Localize(msg)).Style(style.FontSize(12), style.TextColor(fg), style.Grow(1), style.SingleLine(true), style.Shrink(1))
		if pt.UndoID != 0 {
			s.quietButton("playtime-undo", Localize("撤销删除"), pt.Busy).Style(style.Height(28)).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.PlayTimeUndo, Now: time.Now()})
			})
		}
		s.iconButton("playtime-notice-close", Localize("关闭提示"), "\uE8BB", 22, func() {
			s.Dispatch(state.Event{Kind: state.PlayTimeClearNotice})
		})
	})
}

func (s *Shell) playTimeOverviewMount(sig *shellSignals) {
	if s.stationTheme() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(24), style.Align(style.Stretch)).Children(func() {
			ui.Dynamic(func() {
				_ = sig.overlayContent.Get()
				_ = sig.tone.Get()
				sum, _ := s.playTimeLiveSummary()
				s.playTimeAlbum(sum)
			})
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(12)).Children(func() {
				ui.Dynamic(func() {
					_ = sig.overlayContent.Get()
					sum, _ := s.playTimeLiveSummary()
					ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Padding(8, 0, 0, 0)).Children(func() {
						for _, v := range []struct {
							label string
							d     time.Duration
						}{{Localize("今天"), sum.TodayDuration}, {Localize("本周"), sum.WeekDuration}, {Localize("本月"), sum.MonthDuration}, {Localize("单次最长"), sum.LongestSession}} {
							ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(6)).Children(func() {
								ui.Text(v.label).Style(style.TextColor(muted), style.FontSize(13))
								mono(state.FormatPlayTimeShort(v.d), 21).Style(style.FontWeight(700), style.SingleLine(true)).Tooltip(state.FormatPlayTimeFull(v.d, Localize))
							})
						}
					})
				})
				s.playTimeTrendCardMount(sig)
			})
		})
		hairlineRule()
		s.playTimeActivityCardMount(sig)
		return
	}
	// 1) Overview KPI row (updates smoothly on live ticks without remounting charts).
	ui.Dynamic(func() {
		_ = sig.overlayContent.Get()
		_ = sig.tone.Get()
		sum, _ := s.playTimeLiveSummary()
		s.playTimeKPIRow(sum, s.tone(), s.toneText())
	})

	// 2) Daily trend card with animated 7d <-> 30d transitions.
	s.playTimeTrendCardMount(sig)

	// 3) Activity heatmap / monthly calendar card with animated mode & period transitions.
	s.playTimeActivityCardMount(sig)
}

func (s *Shell) playTimeKPIRow(sum PlayTimeSummary, tone, toneText style.Color) {
	ui.Row().Key("playtime-kpi-row").Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Stretch)).Children(func() {
		ui.Column().Key("playtime-kpi-total").Style(style.Grow(1.2), style.Basis(0), style.MinWidth(0), style.Padding(10, 14), style.Radius(15), style.Gap(4)).
			Style(style.Background(albumBase)).Children(func() {
			ui.Text(Localize("累计游玩")).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
			mono(state.FormatPlayTimeFull(sum.TotalDuration, Localize), 19).Style(style.FontWeight(700), style.TextColor(paper), style.SingleLine(true))
			ui.Textf(Localize("共启动 %d 次"), sum.LaunchCount).Style(style.FontSize(11), style.TextColor(toneText), style.SingleLine(true))
		})

		kpiCard := func(key, title, val, sub string) {
			ui.Column().Key(key).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(10, 14), style.Radius(15), style.Gap(4)).
				Style(style.Background(albumBase)).Children(func() {
				ui.Text(title).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
				mono(val, 17.5).Style(style.FontWeight(700), style.TextColor(paper), style.SingleLine(true))
				ui.Text(sub).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true), style.Shrink(1))
			})
		}

		kpiCard("playtime-kpi-today", Localize("今日游玩"),
			state.FormatPlayTimeFull(sum.TodayDuration, Localize),
			Localize("上次：")+formatPlayTimeRelative(sum.LastPlayedAt, sum.ActiveRunning, s.playTimeRefNow()))

		kpiCard("playtime-kpi-period", Localize("本周 / 本月"),
			state.FormatPlayTimeShort(sum.WeekDuration)+" / "+state.FormatPlayTimeShort(sum.MonthDuration),
			fmt.Sprintf(Localize("本周 %s"), state.FormatPlayTimeFull(sum.WeekDuration, Localize)))

		avgText := Localize("平均 0 分钟")
		if sum.LaunchCount > 0 {
			avgText = Localize("平均 ") + state.FormatPlayTimeFull(sum.AverageSession, Localize)
		}
		kpiCard("playtime-kpi-longest", Localize("单次最长"),
			state.FormatPlayTimeFull(sum.LongestSession, Localize),
			avgText)
	})
}

func (s *Shell) playTimeRanges(sig *shellSignals) {
	pt := s.Model.PlayTime
	toneText := s.toneText()
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		s.playTimeChoice("playtime-range-7", Localize("近 7 天"), pt.ChartRange == state.PlayTimeRange7Days, toneText, s.stationTheme(), func() {
			sig.playtimeHoverBar.Set(-1)
			s.Dispatch(state.Event{Kind: state.PlayTimeSelectChartRange, PlayTime: state.PlayTimePayload{ChartRange: state.PlayTimeRange7Days}})
		})
		s.playTimeChoice("playtime-range-30", Localize("近 30 天"), pt.ChartRange == state.PlayTimeRange30Days, toneText, s.stationTheme(), func() {
			sig.playtimeHoverBar.Set(-1)
			s.Dispatch(state.Event{Kind: state.PlayTimeSelectChartRange, PlayTime: state.PlayTimePayload{ChartRange: state.PlayTimeRange30Days}})
		})
	})

}

func (s *Shell) playTimeSection(key string) ui.Element {
	section := ui.Column().Key(key).Style(style.Width(style.Fill), style.Gap(7))
	if s.stationTheme() {
		return section.Style(style.Padding(6, 0))
	}
	return section.Style(style.Padding(11, 15), style.Radius(16)).Style(style.Background(albumBase))
}

func (s *Shell) playTimeTrendCardMount(sig *shellSignals) {
	s.playTimeSection("playtime-trend-card").Children(func() {
		// 悬停或选中日期时显示当天的实际时长。
		ui.Dynamic(func() {
			_ = sig.overlayContent.Get()
			_ = sig.tone.Get()
			toneText := s.toneText()
			pt := s.Model.PlayTime
			days, rangeLabel := s.playTimeTrendDays(pt.ChartRange)
			var rangeTotal time.Duration
			for _, d := range days {
				rangeTotal += d.Duration
			}
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
				ui.Text(Localize("每日趋势")).Style(style.FontSize(14), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true))
				if !s.stationTheme() {
					s.playTimeRanges(sig)
				}
				ui.Box().Style(style.Grow(1))
				ui.Dynamic(func() {
					hIdx := sig.playtimeHoverBar.Get()
					var activeDay *PlayTimeDay
					if hIdx >= 0 && hIdx < len(days) {
						d := days[hIdx]
						activeDay = &d
					} else if pt.SelectedDate != "" {
						for i := range days {
							if days[i].Date == pt.SelectedDate {
								d := days[i]
								activeDay = &d
								break
							}
						}
					}
					if activeDay != nil {
						readout := fmt.Sprintf(Localize("%s · %s · %d 次启动"), activeDay.Date, state.FormatPlayTimeFull(activeDay.Duration, Localize), activeDay.Sessions)
						mono(readout, 11.5).Style(style.FontWeight(600), style.TextColor(toneText), style.SingleLine(true))
					} else {
						readout := fmt.Sprintf(Localize("%s合计 %s"), rangeLabel, state.FormatPlayTimeFull(rangeTotal, Localize))
						mono(readout, 11.5).Style(style.TextColor(muted), style.SingleLine(true))
					}
				})
			})
		})

		// 近 7 天和近 30 天共用折线图。
		ui.DynamicOn(sig.playtimeChartRange.Get, func(rng state.PlayTimeChartRange) {
			attrs := []style.Attr{style.Width(style.Fill), style.Gap(5)}
			attrs = append(attrs, s.playTimeSlideMotionAttrs(0)...)
			key := "playtime-trend-7"
			if rng == state.PlayTimeRange30Days {
				key = "playtime-trend-30"
			}
			ui.Column().Key(key).Style(attrs...).Children(func() {
				ui.Dynamic(func() {
					_ = sig.overlayContent.Get()
					_ = sig.tone.Get()
					days, _ := s.playTimeTrendDays(rng)
					s.playTimeTrendLineBody(days, s.Model.PlayTime.SelectedDate, s.toneText(), sig)
				})
			})
		})
	})
}

func (s *Shell) playTimeTrendDays(rng state.PlayTimeChartRange) ([]PlayTimeDay, string) {
	if rng == state.PlayTimeRange30Days {
		return s.playTimeLiveDays(s.playtime.snapshot.Recent30), Localize("近 30 天")
	}
	return s.playTimeLiveDays(s.playtime.snapshot.Recent7), Localize("近 7 天")
}

func (s *Shell) playTimeTrendLineBody(days []PlayTimeDay, selectedDate string, toneText style.Color, sig *shellSignals) {
	var maxDur time.Duration
	for _, d := range days {
		if d.Duration > maxDur {
			maxDur = d.Duration
		}
	}

	// Chart plot row: Y-axis ticks + trend canvas.
	ui.Row().Style(style.Width(style.Fill), style.Height(func() style.Length {
		if s.stationTheme() && ui.Current().Size().Get().Height >= 700 {
			return style.Px(122)
		}
		return style.Px(playTimeBarPlotHeight)
	}), style.Gap(8), style.Align(style.Stretch)).Children(func() {
		ui.Column().Style(style.Width(42), style.Height(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.End)).PassThrough(true).Children(func() {
			topLbl := "1h"
			midLbl := "30m"
			if maxDur > 0 {
				topLbl = state.FormatPlayTimeShort(maxDur)
				midLbl = state.FormatPlayTimeShort(maxDur / 2)
			}
			mono(topLbl, 10).Style(style.TextColor(muted), style.SingleLine(true))
			mono(midLbl, 10).Style(style.TextColor(muted), style.SingleLine(true))
			mono("0", 10).Style(style.TextColor(muted), style.SingleLine(true))
		})

		plotWrap := ui.Box().Key("playtime-bar-plot").Style(style.Grow(1), style.Height(style.Fill)).
			DrawOver(func(ptPaint *ui.Painter, r ui.Rect) {
				if r.W <= 0 || r.H <= 12 {
					return
				}
				prefs := ptPaint.Preferences()
				gridCol := style.RGBA(255, 255, 255, .07)
				baseCol := style.RGBA(255, 255, 255, .14)
				topY := r.Y + 5
				midY := r.Y + r.H/2
				baseY := r.Y + r.H - 4
				ptPaint.Line(r.X, topY, r.X+r.W, topY, 1, gridCol)
				ptPaint.Line(r.X, midY, r.X+r.W, midY, 1, gridCol)
				ptPaint.Line(r.X, baseY, r.X+r.W, baseY, 1, baseCol)

				n := len(days)
				if n == 0 {
					return
				}
				hIdx := sig.playtimeHoverBar.Peek()
				plotH := baseY - topY
				slotW := r.W / float32(n)
				var lastX, lastY float32
				area := s.stationTheme() && !prefs.HighContrast && !prefs.ReduceTransparency
				for i, d := range days {
					x := r.X + slotW*(float32(i)+.5)
					y := baseY
					if maxDur > 0 {
						y -= plotH * float32(d.Duration) / float32(maxDur)
					}
					if i > 0 {
						if area {
							var region ui.Path
							region.MoveTo(lastX, baseY).LineTo(lastX, lastY).LineTo(x, y).LineTo(x, baseY).Close()
							ptPaint.FillPath(&region, toneText.Alpha(.08))
						}
						strokeSegment(ptPaint, lastX, lastY, x, y, 2, toneText)
					}
					lastX, lastY = x, y
					if d.Date == selectedDate || i == hIdx {
						ptPaint.Line(x, topY, x, baseY, 1, toneText.Alpha(.55))
						if !prefs.HighContrast && !prefs.ReduceTransparency {
							cityCircle(ptPaint, x, y, 8, toneText.Alpha(.23))
						}
						cityCircle(ptPaint, x, y, 5, paper)
					}
					if area {
						cityCircle(ptPaint, x, y, 4, stationApricot)
					} else {
						cityCircle(ptPaint, x, y, 3, toneText)
					}
				}
			})

		plotWrap.Children(func() {
			ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0)).Children(func() {
				for i, d := range days {
					i, d := i, d
					label := fmt.Sprintf(Localize("趋势 %s，%s"), d.Date, state.FormatPlayTimeFull(d.Duration, Localize))
					tip := fmt.Sprintf("%s，%s", d.Date, state.FormatPlayTimeFull(d.Duration, Localize))
					ui.ButtonBase().Key(fmt.Sprintf("pt-bar-%d-%s", i, d.Date)).Label(label).Tooltip(tip).
						Style(style.Grow(1), style.Basis(0), style.Height(style.Fill), style.Background(style.Transparent), style.FocusVisible(style.Background(hairline))).
						OnHover(func(in bool) {
							if in {
								sig.playtimeHoverBar.Set(i)
							} else if sig.playtimeHoverBar.Peek() == i {
								sig.playtimeHoverBar.Set(-1)
							}
						}).
						OnClick(func() {
							s.Dispatch(state.Event{Kind: state.PlayTimeSelectDate, PlayTime: state.PlayTimePayload{Date: d.Date}})
						})
				}
			})
		})
	})

	// X-axis date ticks aligned pixel-for-pixel with bar centers.
	ui.Row().Style(style.Width(style.Fill), style.Height(14), style.Padding(0, 0, 0, 50), style.Align(style.Center)).PassThrough(true).Children(func() {
		n := len(days)
		if n == 0 {
			return
		}
		step := 1
		if n > 10 {
			step = 5
		}
		for i, d := range days {
			show := n <= 10 || i == 0 || i == n-1 || i%step == 0
			text := ""
			if show {
				if i == n-1 {
					text = Localize("今天")
				} else {
					text = fmt.Sprintf("%d/%d", int(d.Month), d.Day)
				}
			}
			col := muted
			if d.Date == selectedDate || i == n-1 {
				col = toneText
			}
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Justify(style.Center)).Children(func() {
				if text != "" {
					mono(text, 10).Style(style.TextColor(col), style.SingleLine(true))
				}
			})
		}
	})
}

func (s *Shell) playTimeActivityCardMount(sig *shellSignals) {
	s.playTimeSection("playtime-activity-card").Children(func() {
		// 日历标题与周期切换。
		ui.Dynamic(func() {
			_ = sig.overlayContent.Get()
			_ = sig.tone.Get()
			toneText := s.toneText()
			pt := s.Model.PlayTime
			snap := s.playtime.snapshot
			year := snap.HeatmapYear
			if pt.SelectedYear > 0 {
				year = pt.SelectedYear
			}
			month := snap.CalendarMonth
			if pt.SelectedMonth >= 1 && pt.SelectedMonth <= 12 {
				month = pt.SelectedMonth
			}
			periodLabel := fmt.Sprintf(Localize("%d 年"), year)
			if pt.CalendarMode == state.PlayTimeCalMonth {
				periodLabel = fmt.Sprintf(Localize("%d 年 %d 月"), year, month)
			}

			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
				activitySize := float32(14)
				if s.stationTheme() {
					activitySize = 18
				}
				title := Localize("游玩活跃度")
				if s.stationTheme() {
					title = Localize("年度热力图")
					if pt.CalendarMode == state.PlayTimeCalMonth {
						title = Localize("月度日历")
					}
				}
				ui.Text(title).Style(style.FontSize(activitySize), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true))
				if !s.stationTheme() {
					ui.Row().Style(style.Height(26), style.Padding(2), style.Gap(2), style.Radius(13), style.Background(style.RGBA(255, 255, 255, .06)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .10)), style.Align(style.Center)).Children(func() {
						s.playTimeChoice("playtime-cal-heatmap", Localize("年度热力图"), pt.CalendarMode == state.PlayTimeCalHeatmap, toneText, false, func() {
							sig.playtimeHoverCal.Set("")
							s.Dispatch(state.Event{Kind: state.PlayTimeSelectCalendarMode, Now: s.now, PlayTime: state.PlayTimePayload{CalendarMode: state.PlayTimeCalHeatmap}})
						})
						s.playTimeChoice("playtime-cal-month", Localize("月度日历"), pt.CalendarMode == state.PlayTimeCalMonth, toneText, false, func() {
							sig.playtimeHoverCal.Set("")
							s.Dispatch(state.Event{Kind: state.PlayTimeSelectCalendarMode, Now: s.now, PlayTime: state.PlayTimePayload{CalendarMode: state.PlayTimeCalMonth}})
						})
					})

				}
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					s.iconButton("playtime-period-prev", Localize("上一周期"), "\uE72B", 22, func() {
						sig.playtimeHoverCal.Set("")
						s.Dispatch(state.Event{Kind: state.PlayTimeStepPeriod, Now: s.now, PlayTime: state.PlayTimePayload{Step: -1}})
					})
					mono(periodLabel, 11.5).Style(style.FontWeight(600), style.TextColor(paper), style.Padding(0, 4), style.SingleLine(true))
					s.iconButton("playtime-period-next", Localize("下一周期"), "\uE76C", 22, func() {
						sig.playtimeHoverCal.Set("")
						s.Dispatch(state.Event{Kind: state.PlayTimeStepPeriod, Now: s.now, PlayTime: state.PlayTimePayload{Step: 1}})
					})
				})

				ui.Box().Style(style.Grow(1))

				ui.Dynamic(func() {
					target := sig.playtimeHoverCal.Get()
					if target == "" {
						target = pt.SelectedDate
					}
					if target != "" {
						if d, ok := s.findPlayTimeDay(target); ok {
							mono(fmt.Sprintf("%s · %s", d.Date, state.FormatPlayTimeFull(d.Duration, Localize)), 11).
								Style(style.FontWeight(600), style.TextColor(toneText), style.SingleLine(true))
							return
						}
					}
					s.playTimeHeatmapLegend(toneText)
				})
			})
		})

		// Animated body for heatmap <-> calendar switch and prev/next period transitions.
		ui.DynamicOn(sig.playtimeCalKey.Get, func(calKey string) {
			dir := ui.Untrack(sig.playtimeCalDir.Get)
			attrs := []style.Attr{style.Width(style.Fill), style.Gap(5)}
			attrs = append(attrs, s.playTimeSlideMotionAttrs(dir)...)
			ui.Column().Key("playtime-cal-" + calKey).Style(attrs...).Children(func() {
				ui.Dynamic(func() {
					_ = sig.overlayContent.Get()
					_ = sig.tone.Get()
					pt := s.Model.PlayTime
					snap := s.playtime.snapshot
					if pt.CalendarMode == state.PlayTimeCalMonth {
						s.playTimeMonthCalendar(s.playTimeLiveDays(snap.MonthDays), pt.SelectedDate, s.toneText(), sig)
					} else {
						days := s.playTimeLiveDays(snap.YearHeatmap)
						ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
							if !s.stationTheme() {
								playTimeRecord(days, s.toneText())
							}
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Basis(0), style.Gap(5)).Children(func() {
								s.playTimeYearHeatmapView(days, pt.SelectedDate, s.toneText(), sig)
							})
						})
					}
				})
			})
		})
	})
}

// 从一月起沿顺时针绘制每日音轨。内圈显示实际有记录的天数。
func playTimeRecord(days []PlayTimeDay, tone style.Color) {
	var active int
	var peak, total time.Duration
	for _, day := range days {
		if day.Duration > 0 {
			active++
		}
		total += day.Duration
		peak = max(peak, day.Duration)
	}
	size := float32(playTimeHeatmapGridHeight + 19)
	ui.Box().Role(ui.RoleGroup).Label(Localize("年度唱盘")).Tooltip(fmt.Sprintf(Localize("活跃 %d 天 · %s"), active, state.FormatPlayTimeFull(total, Localize))).
		Style(style.Width(size), style.Height(size), style.Align(style.Center), style.Justify(style.Center)).Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy, radius := r.X+r.W/2, r.Y+r.H/2, r.W/2
		cityCircle(p, cx, cy, radius, ink)
		for i, d := range days {
			angle := math.Pi*2*float64(i)/float64(len(days)) - math.Pi/2
			x, y := float32(math.Cos(angle)), float32(math.Sin(angle))
			start, end := radius*.57, radius*.66
			col := muted.Alpha(.28)
			if d.Duration > 0 {
				end += .32 * radius * float32(d.Duration) / float32(peak)
				col = tone
			}
			if d.Day == 1 {
				end = radius
				col = paper
			}
			strokeSegment(p, cx+x*start, cy+y*start, cx+x*end, cy+y*end, 1, col)
		}
		cityCircle(p, cx, cy, radius*.48, tone)
	}).Children(func() {
		mono(fmt.Sprintf(Localize("%d天"), active), 11).Style(style.TextColor(ink), style.FontWeight(700))
	})
}

func (s *Shell) playTimeHeatmapLegend(toneText style.Color) {
	ui.Row().Style(style.Gap(4), style.Align(style.Center)).PassThrough(true).Children(func() {
		ui.Text(Localize("少")).Style(style.FontSize(10), style.TextColor(muted), style.SingleLine(true))
		for lvl := uint8(0); lvl <= 4; lvl++ {
			col := playTimeLevelColor(lvl, toneText, false)
			ui.Box().Style(style.Width(10), style.Height(10), style.Radius(2.5), style.Background(col), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .08)))
		}
		ui.Text(Localize("多")).Style(style.FontSize(10), style.TextColor(muted), style.SingleLine(true))
	})
}

func (s *Shell) playTimeYearHeatmapView(days []PlayTimeDay, selectedDate string, toneText style.Color, sig *shellSignals) {
	if len(days) == 0 {
		ui.Text(Localize("该年份暂无日期数据")).Style(style.FontSize(12), style.TextColor(muted))
		return
	}
	leadEmpty := (int(days[0].Weekday) + 6) % 7
	totalSlots := leadEmpty + len(days)
	cols := (totalSlots + 6) / 7
	if cols < 1 {
		cols = 1
	}

	// Compute the exact week-column index where each month begins so labels
	// sit dead-aligned above each month's first week column.
	monthCols := make([]int, 12)
	for i := range monthCols {
		monthCols[i] = -1
	}
	for i, d := range days {
		mIdx := int(d.Month) - 1
		if mIdx >= 0 && mIdx < 12 && monthCols[mIdx] < 0 {
			monthCols[mIdx] = (leadEmpty + i) / 7
		}
	}

	// Month labels header row: proportional column spans matching the matrix slots 1:1.
	ui.Row().Style(style.Width(style.Fill), style.Height(14), style.Padding(0, 0, 0, 26), style.Align(style.Center)).PassThrough(true).Children(func() {
		prevCol := 0
		for m := 0; m < 12; m++ {
			startCol := monthCols[m]
			if startCol < 0 {
				continue
			}
			if startCol > prevCol {
				ui.Box().Style(style.Grow(float32(startCol-prevCol)), style.Basis(0), style.MinWidth(0))
			}
			endCol := cols
			for next := m + 1; next < 12; next++ {
				if monthCols[next] >= 0 {
					endCol = monthCols[next]
					break
				}
			}
			span := max(endCol-startCol, 1)
			ui.Row().Style(style.Grow(float32(span)), style.Basis(0), style.MinWidth(0), style.Justify(style.Start)).Children(func() {
				monthLabel := fmt.Sprintf(Localize("%d月"), m+1)
				if i18n.Locale() == "en" {
					monthLabel = time.Month(m + 1).String()[:3]
				}
				mono(monthLabel, 11).Style(style.TextColor(muted), style.SingleLine(true))
			})
			prevCol = endCol
		}
	})

	// Weekday column (7 equal-height rows) + matrix canvas (7 equal-height rows × cols equal-width columns).
	ui.Row().Style(style.Width(style.Fill), style.Height(func() style.Length {
		if s.stationTheme() {
			height := ui.Current().Size().Get().Height
			if height < 680 {
				return style.Px(84)
			}
			if height >= 720 {
				return style.Px(stationHeatmapHeight)
			}
		}
		return style.Px(playTimeHeatmapGridHeight)
	}), style.Gap(6), style.Align(style.Stretch)).Children(func() {
		ui.Column().Style(style.Width(20), style.Height(style.Fill)).PassThrough(true).Children(func() {
			labels := [7]string{Localize("一"), "", Localize("三"), "", Localize("五"), "", Localize("日")}
			for _, lbl := range labels {
				ui.Row().Style(style.Grow(1), style.Basis(0), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.End)).Children(func() {
					if lbl != "" {
						ui.Text(lbl).Style(style.FontSize(9.5), style.TextColor(muted), style.SingleLine(true))
					}
				})
			}
		})

		var matrixEl ui.Element
		hitCell := func(px, py float32) (PlayTimeDay, bool) {
			b := matrixEl.Bounds()
			if b.W <= 0 || b.H <= 0 || px < 0 || py < 0 || px >= b.W || py >= b.H {
				return PlayTimeDay{}, false
			}
			slotW := b.W / float32(cols)
			slotH := b.H / 7
			col := int(math.Floor(float64(px / slotW)))
			row := int(math.Floor(float64(py / slotH)))
			if col < 0 || col >= cols || row < 0 || row >= 7 {
				return PlayTimeDay{}, false
			}
			idx := col*7 + row - leadEmpty
			if idx < 0 || idx >= len(days) {
				return PlayTimeDay{}, false
			}
			return days[idx], true
		}

		matrix := ui.Box().Key("playtime-heatmap-matrix").
			Role(ui.RoleGroup).Label(Localize("年度活跃热力图")).
			Style(style.Grow(1), style.Height(style.Fill)).
			Ref(&matrixEl).
			OnPointerMove(func(px, py float32) {
				if d, ok := hitCell(px, py); ok {
					sig.playtimeHoverCal.Set(d.Date)
				} else if sig.playtimeHoverCal.Peek() != "" {
					sig.playtimeHoverCal.Set("")
				}
			}).
			OnHover(func(in bool) {
				if !in {
					sig.playtimeHoverCal.Set("")
				}
			}).
			OnClick(func() {
				if hovered := sig.playtimeHoverCal.Peek(); hovered != "" {
					s.Dispatch(state.Event{Kind: state.PlayTimeSelectDate, PlayTime: state.PlayTimePayload{Date: hovered}})
				}
			})

		matrix.DrawOver(func(ptPaint *ui.Painter, r ui.Rect) {
			if r.W <= 0 || r.H <= 0 {
				return
			}
			hc := ptPaint.Preferences().HighContrast
			slotW := r.W / float32(cols)
			slotH := r.H / 7
			cellH := max(float32(4), min(slotW, slotH)-2.6)
			cellW := cellH
			if s.stationTheme() {
				cellW = max(cellH, slotW-3)
			}
			rad := min(cellH*.24, 3)
			hoveredDate := sig.playtimeHoverCal.Peek()

			for i, d := range days {
				slot := leadEmpty + i
				col := slot / 7
				row := slot % 7
				x := r.X + float32(col)*slotW + (slotW-cellW)/2
				y := r.Y + float32(row)*slotH + (slotH-cellH)/2
				rect := ui.Rect{X: x, Y: y, W: cellW, H: cellH}
				ptPaint.Fill(rect, playTimeLevelColor(d.Level, toneText, hc), rad)
				if d.Date == selectedDate || d.Date == hoveredDate {
					ptPaint.Border(rect, paper, 1.3, rad)
				}
			}
		})
	})
}

func (s *Shell) playTimeMonthCalendar(days []PlayTimeDay, selectedDate string, toneText style.Color, sig *shellSignals) {
	if len(days) == 0 {
		ui.Text(Localize("该月份暂无日期数据")).Style(style.FontSize(12), style.TextColor(muted))
		return
	}
	todayStr := s.playTimeRefNow().Local().Format("2006-01-02")
	leadEmpty := (int(days[0].Weekday) + 6) % 7
	totalCells := leadEmpty + len(days)
	rows := (totalCells + 6) / 7
	cellH := float32(31)
	if rows >= 6 {
		cellH = 27
	}

	ui.Column().Key("playtime-month-calendar").Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
		// Weekday headers Mon..Sun aligned 1:1 with the 7 day columns.
		ui.Row().Style(style.Width(style.Fill), style.Height(15), style.Gap(4), style.Align(style.Center)).PassThrough(true).Children(func() {
			for _, w := range []string{Localize("周一"), Localize("周二"), Localize("周三"), Localize("周四"), Localize("周五"), Localize("周六"), Localize("周日")} {
				ui.Row().Style(style.Grow(1), style.Basis(0), style.Justify(style.Center)).Children(func() {
					ui.Text(w).Style(style.FontSize(10.5), style.TextColor(muted), style.SingleLine(true))
				})
			}
		})

		for r := 0; r < rows; r++ {
			r := r
			ui.Row().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
				for col := 0; col < 7; col++ {
					idx := r*7 + col - leadEmpty
					if idx < 0 || idx >= len(days) {
						// Match day-cell padding & border so flex widths stay 1:1 across partial rows.
						ui.Box().Style(
							style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(cellH),
							style.Padding(0, 9), style.BorderWidth(1), style.BorderColor(style.Transparent),
						)
						continue
					}
					d := days[idx]
					isToday := d.Date == todayStr
					isSel := d.Date == selectedDate
					bg := playTimeCalendarCellColor(d.Level, toneText)
					border := style.RGBA(255, 255, 255, .07)
					if d.Level >= 3 {
						border = toneText.Alpha(.40)
					}
					if isSel {
						border = paper
					} else if isToday {
						border = toneText.Alpha(.88)
					}
					label := fmt.Sprintf(Localize("日历 %s，%s"), d.Date, state.FormatPlayTimeFull(d.Duration, Localize))
					tip := fmt.Sprintf("%s，%s", d.Date, state.FormatPlayTimeFull(d.Duration, Localize))
					cellAttrs := []style.Attr{
						style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(cellH),
						style.Padding(0, 9), style.Radius(9), style.Overflow(style.Clip),
						style.Align(style.Center),
						style.Background(bg), style.BorderWidth(1), style.BorderColor(border),
						style.Hover(style.BorderColor(toneText.Alpha(.85))),
						style.FocusVisible(style.BorderColor(paper)),
					}
					if tr := s.colorTransition(); tr != (style.Attr{}) {
						cellAttrs = append(cellAttrs, tr)
					}
					cell := ui.ButtonBase().Key("pt-cal-" + d.Date).Label(label).Tooltip(tip).Style(cellAttrs...).
						OnHover(func(in bool) {
							if in {
								sig.playtimeHoverCal.Set(d.Date)
							} else if sig.playtimeHoverCal.Peek() == d.Date {
								sig.playtimeHoverCal.Set("")
							}
						}).OnClick(func() {
						s.Dispatch(state.Event{Kind: state.PlayTimeSelectDate, PlayTime: state.PlayTimePayload{Date: d.Date}})
					})
					cell.Children(func() {
						if d.Level >= 3 {
							ui.Box().Style(style.Position(style.Absolute), style.Left(8), style.Right(8), style.Top(0), style.Height(2), style.Radius(1), style.Background(toneText.Alpha(.85))).PassThrough(true)
						}
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).PassThrough(true).Children(func() {
							dayCol := paper.Alpha(.88)
							if d.Level == 0 {
								dayCol = muted
							}
							if isToday {
								dayCol = toneText
							}
							mono(fmt.Sprintf("%d", d.Day), 11.5).Style(style.FontWeight(700), style.TextColor(dayCol), style.SingleLine(true))
							if d.Duration > 0 {
								mono(state.FormatPlayTimeShort(d.Duration), 10.5).Style(style.FontWeight(700), style.TextColor(paper), style.SingleLine(true))
							}
						})
					})
				}
			})
		}
	})
}

func (s *Shell) playTimeRecordsTab(snap PlayTimeSnapshot, pt state.PlayTimeState, toneText style.Color) {
	if len(snap.Sessions) == 0 {
		ui.Column().Key("playtime-records-empty").Style(style.Width(style.Fill), style.Padding(36, 24), style.Radius(18), style.Align(style.Center), style.Gap(8)).
			Style(style.Background(albumBase)).Children(func() {
			if icon := lookupLauncherIcon("\uE895"); icon != nil {
				ui.Icon(icon).Style(style.FontSize(32), style.TextColor(muted))
			}
			ui.Text(Localize("还没有游戏时长记录")).Style(style.FontSize(16), style.FontWeight(700), style.TextColor(paper))
			ui.Text(Localize("通过 Oddward 启动《异环》后会自动开始计时并在退出时结算。")).
				Style(style.FontSize(12.5), style.TextColor(muted))
		})
		return
	}

	ui.Column().Key("playtime-records-list").Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		for _, sess := range snap.Sessions {
			sess := sess
			s.playTimeSessionRow(sess, pt, toneText)
		}
	})
}

func (s *Shell) playTimeSessionRow(sess PlayTimeSession, pt state.PlayTimeState, toneText style.Color) {
	startLocal := sess.StartedAt.Local()
	endStr := Localize("进行中")
	if !sess.EndedAt.IsZero() {
		endLocal := sess.EndedAt.Local()
		if endLocal.Format("2006-01-02") == startLocal.Format("2006-01-02") {
			endStr = endLocal.Format("15:04")
		} else {
			endStr = endLocal.Format("01-02 15:04")
		}
	}
	timeRange := fmt.Sprintf("%s  %s — %s", startLocal.Format("2006-01-02"), startLocal.Format("15:04"), endStr)

	statusText, statusCol := Localize("正常结束"), muted
	switch sess.Status {
	case PlayTimeRunning:
		statusText, statusCol = Localize("游玩中"), wishPityGreen
	case PlayTimeCrashed:
		statusText, statusCol = Localize("异常退出"), homeTransferCancelText
		if sess.ExitCode != nil {
			statusText = fmt.Sprintf(Localize("异常退出 (%d)"), *sess.ExitCode)
		}
	case PlayTimeInterrupted:
		statusText, statusCol = Localize("记录中断"), warning
	}

	dur := sess.Duration
	if sess.Status == PlayTimeRunning && !sess.StartedAt.IsZero() {
		liveDur := max(s.playTimeRefNow().Sub(sess.StartedAt), 0)
		if liveDur > dur {
			dur = liveDur
		}
	}

	ui.Row().Key(fmt.Sprintf("playtime-row-%d", sess.ID)).
		Style(style.Width(style.Fill), style.Padding(11, 14), style.Radius(14), style.Align(style.Center), style.Gap(12)).
		Style(style.Background(albumBase)).Children(func() {
		ui.Box().Style(style.Width(8), style.Height(8), style.Radius(4), style.Background(statusCol))

		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			mono(timeRange, 13).Style(style.FontWeight(600), style.TextColor(paper), style.SingleLine(true))
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Row().Style(style.Height(19), style.Padding(0, 7), style.Radius(9.5), style.Background(statusCol.Alpha(.15)), style.BorderWidth(1), style.BorderColor(statusCol.Alpha(.34)), style.Align(style.Center)).Children(func() {
					ui.Text(statusText).Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(statusCol), style.SingleLine(true))
				})
				if sess.GameVersion != "" {
					mono("v"+sess.GameVersion, 10.5).Style(style.TextColor(muted), style.SingleLine(true))
				}
				if sess.Status == PlayTimeInterrupted {
					ui.Text(Localize("启动器中断观察，仅计入已确认运行时间")).Style(style.FontSize(10.5), style.TextColor(muted), style.SingleLine(true))
				}
			})
		})

		mono(state.FormatPlayTimeFull(dur, Localize), 14.5).Style(style.FontWeight(700), style.TextColor(toneText), style.SingleLine(true))

		delDisabled := pt.Busy || sess.Status == PlayTimeRunning
		delBtn := s.iconButton(fmt.Sprintf("playtime-del-%d", sess.ID), fmt.Sprintf(Localize("删除 %s 的游玩记录"), startLocal.Format("2006-01-02 15:04")), "\uE74D", 30, func() {
			s.Dispatch(state.Event{Kind: state.PlayTimeRequestDelete, PlayTime: state.PlayTimePayload{SessionID: sess.ID}})
		})
		delBtn.Disabled(delDisabled).DimDisabled(true)
	})
}

func (s *Shell) playTimeDeleteDialog(id int64, sessions []PlayTimeSession) {
	desc := Localize("删除后 10 秒内可撤销，并会重新计算统计时长。")
	for _, sess := range sessions {
		if sess.ID == id {
			desc = fmt.Sprintf(Localize("将删除 %s（%s）的游玩记录，删除后 10 秒内可撤销。"),
				sess.StartedAt.Local().Format("2006-01-02 15:04"), state.FormatPlayTimeFull(sess.Duration, Localize))
			break
		}
	}
	cancel := func() { s.Dispatch(state.Event{Kind: state.PlayTimeCancelDelete}) }
	s.secondaryDialog(Localize("确认删除游玩记录"), ui.RoleAlertDialog, cancel, func() {
		ui.Text(desc).Style(style.Width(style.Fill), style.TextColor(muted))
		s.confirmActions(Localize("确认删除"), cancel, func() { s.Dispatch(state.Event{Kind: state.PlayTimeConfirmDelete}) })
	})
}

func (s *Shell) playTimeChoice(key, label string, active bool, toneText style.Color, large bool, fn func()) {
	height, pad, size := float32(24), float32(9), float32(11)
	if large {
		height, pad, size = 38, 20, 15
	}
	b := ui.ButtonBase().Key(key).Label(label).Style(style.Height(height), style.Padding(0, pad), style.Radius(stationButtonRadius), style.Align(style.Center), style.Justify(style.Center), style.TextColor(muted), style.Hover(style.TextColor(paper)), style.FocusVisible(style.BorderWidth(2), style.BorderColor(toneText)))
	if active {
		b.Current(ui.CurrentPage).Style(style.TextColor(toneText), style.Background(toneText.Mix(bezel, .86)))
	}
	b.Children(func() {
		ui.Text(label).Style(style.FontSize(size), style.FontWeight(600), style.SingleLine(true)).PassThrough(true)
	}).OnClick(fn)
}

func playTimeLevelColor(level uint8, toneText style.Color, highContrast bool) style.Color {
	if highContrast {
		switch level {
		case 0:
			return style.Hex("#202432")
		case 1:
			return toneText.Alpha(.38)
		case 2:
			return toneText.Alpha(.58)
		case 3:
			return toneText.Alpha(.80)
		default:
			return toneText
		}
	}
	switch level {
	case 0:
		return style.RGBA(255, 255, 255, .055)
	case 1:
		return toneText.Alpha(.24)
	case 2:
		return toneText.Alpha(.48)
	case 3:
		return toneText.Alpha(.72)
	default:
		return toneText.Alpha(.96)
	}
}

// playTimeCalendarCellColor keeps monthly calendar cells translucent enough
// that paper foreground text remains high-contrast across every version accent.
func playTimeCalendarCellColor(level uint8, toneText style.Color) style.Color {
	switch level {
	case 0:
		return style.RGBA(255, 255, 255, .04)
	case 1:
		return toneText.Alpha(.12)
	case 2:
		return toneText.Alpha(.20)
	case 3:
		return toneText.Alpha(.28)
	default:
		return toneText.Alpha(.38)
	}
}

func (s *Shell) findPlayTimeDay(date string) (PlayTimeDay, bool) {
	snap := s.playtime.snapshot
	for _, list := range [][]PlayTimeDay{
		s.playTimeLiveDays(snap.YearHeatmap),
		s.playTimeLiveDays(snap.MonthDays),
		s.playTimeLiveDays(snap.Recent30),
		s.playTimeLiveDays(snap.Recent7),
	} {
		for _, d := range list {
			if d.Date == date {
				return d, true
			}
		}
	}
	return PlayTimeDay{}, false
}

func (s *Shell) playTimeAlbum(sum PlayTimeSummary) {
	tone := s.toneText()
	peak := -1
	for h, d := range sum.Hourly {
		if d > 0 && (peak < 0 || d > sum.Hourly[peak]) {
			peak = h
		}
	}
	label, period := "—", Localize("暂无记录")
	if peak >= 0 {
		label = fmt.Sprintf("%02d:00", peak)
		period = fmt.Sprintf("%s – %02d:00", label, (peak+1)%24)
	}
	width := min(float32(506), (ui.Current().Size().Get().Width-railWidth-96)*.44)
	size := min(width*.59, float32(290))
	ui.Box().Style(style.Width(width), style.MinHeight(size*.92), style.Radius(20), style.Overflow(style.Clip), ui.GradientFill(ui.LinearGradient{From: tone.Mix(bezel, .80), To: albumBase, Angle: 100})).Children(func() {
		ui.Box().Role(ui.RoleGroup).Label(Localize("游玩时段唱盘")).Style(style.Position(style.Absolute), style.Right(-6), style.Top(style.Percent(50)), style.Y(-size/2), style.Width(size), style.Height(size), style.Align(style.Center), style.Justify(style.Center)).Draw(func(p *ui.Painter, r ui.Rect) {
			cx, cy, rad := r.X+r.W/2, r.Y+r.H/2, r.W/2
			cityCircle(p, cx, cy, rad, ink)
			for h, d := range sum.Hourly {
				angle := 2*math.Pi*float64(h)/24 - math.Pi/2
				x, y := cityPoint(cx, cy, rad*.39, angle)
				u, v := cityPoint(cx, cy, rad*.91, angle)
				strokeSegment(p, x, y, u, v, 1.5, hairline)
				if d > 0 {
					col := tone
					if h == peak {
						col = warning
					}
					u, v = cityPoint(cx, cy, rad*(.42+.49*float32(d)/float32(sum.Hourly[peak])), angle)
					strokeSegment(p, x, y, u, v, 7, col)
				}
			}
			cityCircle(p, cx, cy, rad*.3, tone)
		}).Children(func() { mono(label, 18).Style(style.FontWeight(800), style.TextColor(ink)) })
		ui.Column().Style(style.Width(width-size+10), style.Padding(20, 0, 20, 20), style.Height(style.Fill), style.Gap(8)).Children(func() {
			ui.Text(Localize("累计游玩")).Style(style.TextColor(tone))
			hours := fmt.Sprintf("%.1f", sum.TotalDuration.Hours())
			ui.Row().Style(style.Width(style.Fill), style.Align(style.End), style.Gap(6)).Children(func() {
				fontSize := min(float32(52), (width-size-52)/(.61*float32(len(hours))))
				mono(hours, fontSize).Style(style.FontWeight(800), style.SingleLine(true)).Tooltip(state.FormatPlayTimeFull(sum.TotalDuration, Localize))
				ui.Text(Localize("小时")).Style(style.FontSize(14), style.Padding(0, 0, 6, 0))
			})
			ui.Textf(Localize("启动 %d 次"), sum.LaunchCount).Style(style.FontSize(13))
			ui.Text(Localize("平均 ")+state.FormatPlayTimeShort(sum.AverageSession)).Style(style.TextColor(muted), style.FontSize(12))
			ui.Box().Style(style.Grow(1))
			ui.Text(Localize("最常游玩时段")).Style(style.TextColor(muted), style.FontSize(13))
			mono(period, 16).Style(style.TextColor(warning), style.FontWeight(700))
		})
	})
}
