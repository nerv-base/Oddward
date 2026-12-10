// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

func (s *Shell) confirmDownloadCancel() {
	s.Dispatch(state.Event{Kind: state.OpenOverlay, Overlay: state.ConfirmDownloadCancel})
}

func (s *Shell) downloadCancelPanel() {
	ui.Text("取消后，当前任务的未完成进度无法继续。想稍后接着下载，可以返回并暂停任务。").
		Style(style.FontSize(downloadBodySize), style.TextColor(muted), style.LineHeight(1.6))
	ui.Box().Style(style.Grow(1))
	ui.Row().Style(style.Width(style.Fill), style.Gap(downloadGap), style.Justify(style.End)).Children(func() {
		s.quietButton("keep-download", "返回任务", false).Style(style.Height(downloadButtonHeight), style.Radius(18)).
			OnClick(func() { s.Dispatch(state.Event{Kind: state.Dismiss}) })
		s.quietButton("confirm-cancel-download", "确认取消", !state.PresentDownload(s.Model).CanCancel).
			Style(style.Height(downloadButtonHeight), style.Radius(18), style.TextColor(warning)).
			OnClick(func() { s.Dispatch(state.Event{Kind: state.DownloadCancel}) })
	})
}
