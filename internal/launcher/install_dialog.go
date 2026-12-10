// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

const (
	installDialogWidth     float32 = 524
	installDialogHeight    float32 = 342
	installDialogEmpty     float32 = 280
	installDialogInset     float32 = 24
	installDialogGap       float32 = 16
	installPathHeight      float32 = 40
	installCloseSize       float32 = 32
	installDialogTitleSize float32 = 22
)

func (s *Shell) installPathDialog() {
	c := ui.Current()
	const title = "选择安装路径"
	p := state.PresentDownload(s.Model)
	root := s.Model.Managed.Root
	path := root
	chooseLabel := "更改目录"
	if path == "" {
		path, chooseLabel = "尚未选择目录", "选择目录"
	}
	height := installDialogEmpty
	if p.AwaitingConfirmation || root != "" && p.Error != "" {
		height = installDialogHeight
	}
	ui.Overlay(func() {
		ui.Row().Key("install-backdrop").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Justify(style.Center), style.Align(style.Center), style.Background(style.RGBA(5, 7, 12, .48))).Modal().Children(func() {
			ui.Column().Key("install-dialog").Role(ui.RoleDialog).Label(title).
				Style(
					style.Width(func() style.Length { return style.Px(min(installDialogWidth, c.Size().Get().Width-2*sheetInset)) }),
					style.Height(func() style.Length { return style.Px(min(height, c.Size().Get().Height-2*sheetInset)) }),
					style.Padding(installDialogInset), style.Gap(installDialogGap), style.Radius(sheetRadius), style.Overflow(style.Clip),
					style.Shadow(style.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: 0, Color: style.RGBA(0, 0, 0, .50)}),
				).Material(liquidGlass{Tint: style.RGBA(14, 16, 24, .76), OpaqueFill: s.theme.Surface}).
				Children(func() {
					ui.Row().Style(style.Height(installCloseSize), style.Width(style.Fill), style.Align(style.Center)).Children(func() {
						ui.Text(title).Style(style.FontSize(installDialogTitleSize), style.FontWeight(700), style.Grow(1))
						iconButton("install-close", "关闭安装路径", "\uE8BB", installCloseSize, func() { s.Dispatch(state.Event{Kind: state.Dismiss}) })
					})
					ui.Column().Style(style.Gap(6), style.Width(style.Fill)).Children(func() {
						ui.Text("安装目录").Style(style.FontSize(downloadCaptionSize), style.TextColor(muted))
						ui.Row().Style(style.Gap(8), style.Width(style.Fill), style.Align(style.Center)).Children(func() {
							ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Height(installPathHeight), style.Padding(0, 12), style.Radius(12), style.Background(style.RGBA(255, 255, 255, .05)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .12)), style.Align(style.Center), style.Overflow(style.Clip)).Tooltip(root).Children(func() {
								ui.Text(path).Style(style.SingleLine(true), style.TextColor(paper), style.FontSize(downloadBodySize))
							})
							s.quietButton("install-choose", chooseLabel, !state.CanSelectInstallPath(s.Model)).Style(style.Height(installPathHeight), style.Radius(12), style.NoShrink(true)).OnClick(func() {
								s.Dispatch(state.Event{Kind: state.InstallLocateRequest, Enabled: true})
							})
						})
					})
					if p.AwaitingConfirmation {
						ui.Row().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
							installMetric("下载量", p.Total)
							installMetric(p.BudgetVolume+"可用空间", p.Free)
							installMetric(p.BudgetVolume+"所需空间", p.Needed)
						})
						ui.Text("下载时会一并安装运行组件（约 30 MB），不需要官方启动器。").Style(style.FontSize(downloadCaptionSize), style.TextColor(muted), style.Width(style.Fill))
					}
					note := p.Error
					if note == "" {
						switch {
						case p.SpaceShort:
							note = p.Note
						case p.StorageNote != "":
							note = p.StorageNote
						case root == "":
							note = "请选择空目录。确认前会检查下载量和磁盘空间。"
						case !p.AwaitingConfirmation:
							note = p.Note
							if note == "" {
								note = "正在检查下载量和磁盘空间…"
							}
						case !p.CanConfirm && state.DownloadNetworkBlocked(s.Model) != "":
							note = state.DownloadNoteText(state.DownloadNetworkBlocked(s.Model))
						}
					}
					if note != "" {
						color := muted
						if p.Error != "" || p.SpaceShort {
							color = s.toneText()
						}
						ui.Text(note).Style(style.FontSize(downloadCaptionSize), style.TextColor(color), style.Width(style.Fill))
					}
					ui.Box().Style(style.Grow(1))
					ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
						if p.CanSelectCache {
							s.quietButton("install-cache", "选择下载暂存目录", false).Style(style.Radius(19)).OnClick(func() {
								s.Dispatch(state.Event{Kind: state.DownloadCacheSelect})
							})
						}
						ui.Box().Style(style.Grow(1))
						if root != "" && state.CanSelectInstallPath(s.Model) && (p.SpaceShort || !p.AwaitingConfirmation) {
							s.quietButton("install-retry", "重新规划", state.DownloadNetworkBlocked(s.Model) != "").Style(style.Radius(19)).OnClick(func() {
								s.Dispatch(state.Event{Kind: state.DownloadRequest, Enabled: true})
							})
						}
						if p.CanConfirm {
							s.accentButton("install-start", "开始下载").OnClick(func() { s.Dispatch(state.Event{Kind: state.DownloadConfirm}) })
						} else {
							s.quietButton("install-start", "开始下载", true).Style(style.Radius(19))
						}
					})
				})
		})
	})
}

func installMetric(label string, bytes int64) {
	ui.Column().Style(style.Grow(1), style.Basis(0), style.Padding(10, 12), style.Radius(12), style.Background(style.RGBA(255, 255, 255, .05)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .09)), style.Gap(4)).Children(func() {
		ui.Text(label).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
		mono(installSize(bytes), 18).Style(style.FontWeight(700), style.TextColor(paper))
	})
}

func installSize(bytes int64) string {
	switch {
	case bytes >= 1<<30:
		return fmt.Sprintf("%.1f GiB", float64(bytes)/(1<<30))
	case bytes >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(bytes)/(1<<20))
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}
