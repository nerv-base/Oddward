// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"context"
	"image"
	"log"
	"runtime"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

// BackgroundAssets is the official artwork already available on disk.
type BackgroundAssets struct {
	Video  []byte
	Poster image.Image
}

// BackgroundRefresh carries only the assets a refresh replaced.
type BackgroundRefresh struct {
	Assets        BackgroundAssets
	VideoChanged  bool
	PosterChanged bool
}

// BackgroundSource reads cached artwork without touching the UI thread and
// checks the official manifest separately.
type BackgroundSource interface {
	Cached() (BackgroundAssets, error)
	Refresh(context.Context) (BackgroundRefresh, error)
}

type backgroundResult struct {
	assets BackgroundAssets
	tone   style.Color
	err    error
	final  bool
}

type videoLoad uint8

const (
	noVideo videoLoad = iota
	refreshVideo
	cachedVideo
)

// stagedBackgroundSource is an optional optimization implemented by the
// production background backend so the small poster preview paints immediately
// without waiting for a multi-tens-of-MiB video read.
type stagedBackgroundSource interface {
	CachedPoster() (image.Image, error)
	CachedVideo() []byte
}

// 官方源可独立刷新海报。电台和静态模式无需读取、校验或下载视频。
type posterRefreshSource interface {
	RefreshPoster(context.Context) (BackgroundRefresh, error)
}

func (s *Shell) resetBackgroundLoad() {
	if s.backgroundCancel != nil {
		s.backgroundCancel()
	}
	s.backgroundCancel = nil
	s.deferredVideo = noVideo
	s.activeBackground = nil
	s.backgroundOut = nil
}

func (s *Shell) wantsBackgroundVideo() bool {
	return !s.rx.suspended && s.backgroundVisible() && s.Model.Motion && s.motion()
}

func (s *Shell) startBackgroundLoad(source BackgroundSource, mode videoLoad) {
	s.resetBackgroundLoad()
	s.activeBackground = source
	if mode == noVideo {
		s.deferredVideo = refreshVideo
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.backgroundCancel = cancel
	out := make(chan backgroundResult, 3)
	s.backgroundOut = out
	wake := s.wake
	go func() {
		// 最多发送缓存海报、缓存视频和一次刷新。旧请求使用独立通道，切换后不会覆盖新结果。
		send := func(assets BackgroundAssets, err error, final bool) {
			if mode == noVideo {
				assets.Video = nil
			}
			if ctx.Err() != nil {
				return
			}
			out <- backgroundResult{assets: assets, tone: artworkAccent(assets.Poster), err: err, final: final}
			wake()
		}
		// 恢复时只重读本地视频，沿用已有海报和取色，不重复请求清单。
		if mode == cachedVideo {
			if staged, ok := source.(stagedBackgroundSource); ok {
				send(BackgroundAssets{Video: staged.CachedVideo()}, nil, true)
			} else {
				cached, err := source.Cached()
				send(BackgroundAssets{Video: cached.Video}, err, true)
			}
			return
		}
		if staged, ok := source.(stagedBackgroundSource); ok {
			poster, err := staged.CachedPoster()
			if poster != nil || err != nil {
				send(BackgroundAssets{Poster: poster}, err, false)
			}
			if mode == refreshVideo && ctx.Err() == nil {
				if data := staged.CachedVideo(); len(data) > 0 {
					send(BackgroundAssets{Video: data}, nil, false)
				}
			}
		} else {
			cached, err := source.Cached()
			send(cached, err, false)
		}
		if ctx.Err() != nil {
			return
		}
		var update BackgroundRefresh
		var err error
		if refresh, ok := source.(posterRefreshSource); ok && mode == noVideo {
			update, err = refresh.RefreshPoster(ctx)
		} else {
			update, err = source.Refresh(ctx)
		}
		if !update.PosterChanged {
			update.Assets.Poster = nil
		}
		if !update.VideoChanged {
			update.Assets.Video = nil
		}
		send(update.Assets, err, true)
	}()
}

func (s *Shell) syncBackground() {
	if s.ctx.Err() != nil || s.Model.Closed {
		return
	}
	if s.BackgroundSource != nil {
		mode := noVideo
		if s.wantsBackgroundVideo() {
			mode = refreshVideo
		}
		s.startBackgroundLoad(s.BackgroundSource, mode)
		s.BackgroundSource = nil
	}
	for {
		select {
		case result := <-s.backgroundOut:
			if result.final {
				s.backgroundCancel()
				s.backgroundCancel = nil
				s.backgroundOut = nil
			}
			if s.Model.CustomBackground {
				continue
			}
			if result.err != nil {
				log.Printf("official background: %v", result.err)
			}
			if result.assets.Poster != nil {
				s.Poster = ui.NewBitmap(result.assets.Poster)
				if result.tone.A != 0 {
					s.Accent = result.tone
				}
				s.markDirty(dirtyAll)
			}
			if len(result.assets.Video) > 0 {
				if !s.wantsBackgroundVideo() {
					// 请求期间若切回电台或隐藏，只保留来源，后续按需重读已验证缓存。
					s.deferredVideo = cachedVideo
					continue
				}
				s.deferredVideo = noVideo
				s.openBackgroundVideo(result.assets.Video)
				s.markDirty(dirtyStage)
			}
		default:
			s.resumeBackgroundVideo()
			return
		}
	}
}

func (s *Shell) resumeBackgroundVideo() {
	if s.deferredVideo == noVideo || !s.wantsBackgroundVideo() {
		return
	}
	// 首次切换可打断海报刷新。已有视频刷新仍在写缓存时，等它送回最终结果。
	if s.deferredVideo == cachedVideo && s.backgroundOut != nil {
		return
	}
	if s.Player == nil {
		s.Dispatch(state.Event{Kind: state.MediaRetry})
	}
	if s.localVideoPath != "" {
		s.deferredVideo = noVideo
		if err := s.OpenLocalBackground(s.localVideoPath); err != nil {
			log.Printf("background unavailable: %v", err)
		}
		s.markDirty(dirtyStage)
		return
	}
	s.startBackgroundLoad(s.activeBackground, s.deferredVideo)
}

// OpenLocalBackground 打开命令行指定的本地视频，休眠后可按原路径重新打开。
func (s *Shell) OpenLocalBackground(path string) error {
	player, err := video.Open(path)
	if err != nil {
		return err
	}
	s.localVideoPath = path
	s.Player = player.SetMuted(true)
	return nil
}

func (s *Shell) mountBackgroundLoop(player *ui.VideoPlayer) {
	// GStreamer 按帧唤醒窗口。Windows 的 Media Foundation 另有每秒 60 次的帧定时器。
	player.SetLoop(runtime.GOOS != "windows")
	if player.Loop() {
		return
	}
	c, sig := ui.Current(), s.rx.sig
	ui.Watch(player.Ended, func(ended, wasEnded bool) {
		if s.Player != player || s.ctx.Err() != nil {
			return
		}
		switch {
		case ended:
			// 片尾唤醒和上一轮已排队的取帧回调可能同时存在。让旧回调在停止
			// 状态下跑完，再按当前窗口和动效设置决定是否重播。
			sig.videoReplayCancel = c.After(time.Second/60, func() {
				sig.videoReplayCancel = nil
				if s.Player == player {
					s.syncMediaPlayState()
				}
			})
		case wasEnded && player.Playing() && player.Duration() <= time.Second:
			// MyGo 在重播定位后还会取帧一秒。极短片在此期间用原生循环，
			// 避免每次片尾都重新延长取帧时间，导致上轮回调始终无法退出。
			player.SetLoop(true)
			ui.OnCleanup(c.After(time.Second, func() {
				if s.Player == player {
					player.SetLoop(false)
				}
			}))
		}
	})
	ui.OnCleanup(func() { cancelTimer(&sig.videoReplayCancel) })
}

func (s *Shell) closeBackgroundPlayers() {
	if sig := s.rx.sig; sig != nil {
		cancelTimer(&sig.videoReleaseCancel)
		cancelTimer(&sig.videoReplayCancel)
	}
	if s.Player != nil {
		s.Player.Close()
		s.Player = nil
	}
	if s.nextPlayer != nil {
		s.nextPlayer.Close()
		s.nextPlayer = nil
	}
}

// 将相册照片设为静态背景，清除待恢复的视频来源。
func (s *Shell) applyCustomStaticBackgroundWithTone(img image.Image, tone style.Color) {
	if img == nil {
		return
	}
	s.closeBackgroundPlayers()
	s.localVideoPath = ""
	s.resetBackgroundLoad()
	s.BackgroundSource = nil
	s.Poster = ui.NewBitmap(img)
	if tone.A != 0 {
		s.Accent = tone
	}
	if !s.Model.MediaPreview {
		s.Dispatch(state.Event{Kind: state.MediaFailed})
	}
	s.Dispatch(state.Event{Kind: state.GalleryCustomBackgroundLoaded, Enabled: true})
}

// restoreOfficialBackground clears a custom gallery background and restarts the
// official background source live without requiring a launcher restart.
func (s *Shell) restoreOfficialBackground() {
	s.Dispatch(state.Event{Kind: state.GalleryCustomBackgroundLoaded, Enabled: false})
	if s.NewBackgroundSource != nil {
		s.BackgroundSource = s.NewBackgroundSource()
		if !s.Model.MediaPreview {
			s.Dispatch(state.Event{Kind: state.MediaRetry})
		}
		return
	}
	s.Poster = nil
	s.Accent = style.Color{}
	s.markDirty(dirtyAll)
}

func artworkAccent(poster image.Image) style.Color {
	if poster == nil {
		return style.Color{}
	}
	tone, _ := ArtAccent(poster)
	return tone
}

// openBackgroundVideo queues a replacement player. The new player must be
// mounted before it can produce its first frame, so the old one stays visible
// until tick observes Ready; only then is it closed.
func (s *Shell) openBackgroundVideo(data []byte) {
	player, err := video.OpenData(data)
	if err != nil {
		log.Printf("official background video unavailable: %v", err)
		return
	}
	player.SetMuted(true)
	if s.Player == nil {
		s.Player = player
		if !s.Model.MediaPreview && s.Model.Media == state.MediaUnavailable {
			s.Dispatch(state.Event{Kind: state.MediaRetry})
		}
		return
	}
	if s.nextPlayer != nil {
		s.nextPlayer.Close()
	}
	s.nextPlayer = player
	s.rescheduleTimers()
}
