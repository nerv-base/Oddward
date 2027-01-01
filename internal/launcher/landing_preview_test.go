// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// 与 TestRenderStation、TestRenderLibrary 一起生成落地页的原生截图。
// 使用同一套电台外观和示例账号，进度样本只经过界面事件，不创建下载任务。
func TestRenderLandingHome(t *testing.T) {
	out := os.Getenv("ODDWARD_STATION_OUT")
	if out == "" {
		t.Skip("指定预览目录")
	}
	now := time.Date(2026, 12, 16, 18, 0, 0, 0, time.Local)
	for _, name := range []string{"station", "accounts", "preload"} {
		t.Run(name, func(t *testing.T) {
			m := gameDataFixtureModel()
			m.AccentFollow = false
			m.ReducedMotion = true
			m.Station.HideNews = true
			if name == "preload" {
				m.Download = downloadFixture(state.DownloadRunning, state.StageNetwork).Download
				m.Download.Kind = state.DownloadPreload
				m.Download.Preload = state.PreloadStateDownloading
				m.Download.PreloadVersion = "1.6.8"
				m.Download.Total = 18 << 30
			}
			s := NewShell(m)
			defer s.Dispose()
			s.Dispatch(state.Event{Kind: state.HomeAccountsLoaded, Path: "acct", Accounts: []state.SavedAccount{
				{ID: "acct", Label: "夜航星"}, {ID: "second", Label: "晴空"},
			}})
			s.SetPlayTimeSnapshot(samplePlayTimeSnapshot(now, false))
			tt := ui.NewTesterWith(s.View, 1280, 720, ui.TesterOptions{Now: now})
			tt.Frame()
			switch name {
			case "accounts":
				if clickFailed(tt, "当前账号 夜航星") || !tt.HasText("下次使用的账号") {
					t.Fatal("账号选择器未展开")
				}
			case "preload":
				var done int64 = 11 << 30
				for _, rate := range []int64{12, 20, 24, 22, 32, 25, 21, 26, 13, 22, 16} {
					tt.Advance(time.Second)
					done += rate << 20
					s.Dispatch(state.Event{
						Kind: state.DownloadProgress, Token: m.Download.Request, Stage: state.StageNetwork,
						Downloaded: done, Total: m.Download.Total, Rate: rate << 20, ETASecs: int32((m.Download.Total - done) / (rate << 20)),
					})
					tt.Frame()
				}
				if !tt.HasText("近 30 秒速率") || !tt.HasText("预下载中") {
					t.Fatal("预下载速率曲线未显示")
				}
			}
			tt.MoveTo(ui.Point{X: 860, Y: 9})
			tt.Frame()
			file, err := os.Create(filepath.Join(out, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(file, tt.Image())
			if closeErr := file.Close(); closeErr != nil {
				t.Fatal(closeErr)
			}
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
