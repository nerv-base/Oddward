// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

const (
	galleryZoomMin  float32 = 0.1
	galleryZoomMax  float32 = 8.0
	galleryZoomStep float32 = 1.2
)

type galleryViewerKey struct {
	open   bool
	id     int64
	opaque bool
}

func (s *Shell) galleryViewerOverlayMount() {
	c := ui.Current()
	sig := s.ensureSignals()
	ui.DynamicOn(func() galleryViewerKey {
		_ = sig.gallery.Get()
		prefs := c.Preferences()
		g := s.Model.Gallery
		return galleryViewerKey{
			open:   g.ViewerOpen,
			id:     g.ViewerID,
			opaque: prefs.HighContrast || prefs.ReduceTransparency,
		}
	}, func(cur galleryViewerKey) {
		if !cur.open || cur.id <= 0 {
			if s.gallery.viewer.videoPlayer != nil || s.gallery.viewer.videoAssetID != 0 {
				s.closeGalleryVideo()
				s.rescheduleTimers()
			}
			return
		}
		s.galleryViewerOverlay(cur.id, cur.opaque)
	})
}

func (s *Shell) galleryViewerOverlay(assetID int64, opaque bool) {
	sig := s.ensureSignals()
	asset, ok := s.galleryAssetByID(assetID)
	if !ok {
		return
	}
	v := &s.gallery.viewer
	if v.assetID != asset.ID {
		v.reset(asset.ID)
	}
	if asset.IsVideo() {
		s.ensureGalleryVideo(asset)
		s.rescheduleTimers()
	} else if v.videoPlayer != nil || v.videoAssetID != 0 {
		s.closeGalleryVideo()
		s.rescheduleTimers()
	}

	backdrop := style.RGBA(6, 7, 10, .96)
	barBg := style.RGBA(14, 16, 22, .86)
	if opaque {
		backdrop = ink
		barBg = s.theme.Surface
	}

	// While an organization modal sits on top of the viewer, pause viewer
	// shortcuts so Enter/Space/Escape go to the foreground dialog.
	subModalOpen := func() bool {
		g := s.Model.Gallery
		return g.AlbumModalOpen || g.TagModalOpen || g.ConfirmDeleteID != 0
	}

	dialogLabel := "图片查看器：" + asset.FileName
	if asset.IsVideo() {
		dialogLabel = "视频播放器：" + asset.FileName
	}

	ui.Overlay(func() {
		viewerAttrs := []style.Attr{style.Width(style.Fill), style.Height(style.Fill), style.Background(backdrop)}
		viewerAttrs = append(viewerAttrs, s.overlayBackdropMotionAttrs(opaque)...)
		back := ui.Box().Key("gallery-viewer-backdrop").
			Style(viewerAttrs...).
			Focusable().TabStop(false).FocusRing(false).AutoFocus().
			Modal().
			Role(ui.RoleDialog).Label(dialogLabel)

		back.OverlayShortcut(0, ui.KeyEscape, func() {
			if subModalOpen() {
				return
			}
			s.closeGalleryVideo()
			s.rescheduleTimers()
			s.Dispatch(state.Event{Kind: state.GalleryCloseViewer})
		})
		back.OverlayShortcut(0, ui.KeyLeft, func() {
			if subModalOpen() {
				return
			}
			s.Dispatch(state.Event{Kind: state.GalleryViewerStep, Gallery: state.GalleryPayload{Step: -1}})
		})
		back.OverlayShortcut(0, ui.KeyRight, func() {
			if subModalOpen() {
				return
			}
			s.Dispatch(state.Event{Kind: state.GalleryViewerStep, Gallery: state.GalleryPayload{Step: 1}})
		})
		back.OverlayShortcut(ui.Ctrl, ui.KeyC, func() {
			if subModalOpen() {
				return
			}
			if cur, ok := s.galleryAssetByID(assetID); ok && !cur.IsVideo() {
				s.Dispatch(state.Event{Kind: state.GalleryCopyImage, Gallery: state.GalleryPayload{AssetID: cur.ID}})
			}
		})
		back.OverlayShortcut(ui.Ctrl, ui.KeyS, func() {
			if subModalOpen() {
				return
			}
			s.Dispatch(state.Event{Kind: state.GalleryExportSingle, Gallery: state.GalleryPayload{AssetID: assetID}})
		})
		back.OverlayShortcut(0, ui.KeySpace, func() {
			if subModalOpen() || !asset.IsVideo() {
				return
			}
			if p := v.videoPlayer; p != nil {
				if p.Playing() {
					p.Pause()
				} else {
					if p.Ended() {
						p.Seek(0)
					}
					p.Play()
				}
				s.markDirty(dirtyGalleryViewer)
				s.rescheduleTimers()
			}
		})
		back.OverlayShortcut(0, ui.KeyM, func() {
			if subModalOpen() || !asset.IsVideo() {
				return
			}
			v.videoMuted = !v.videoMuted
			if p := v.videoPlayer; p != nil {
				p.SetMuted(v.videoMuted)
			}
			s.markDirty(dirtyGalleryViewer)
		})
		back.OverlayShortcut(0, ui.Key0, func() {
			if subModalOpen() || asset.IsVideo() {
				return
			}
			v.fit, v.panX, v.panY = true, 0, 0
			s.markDirty(dirtyGalleryViewer)
		})
		back.OverlayShortcut(0, ui.Key1, func() {
			if subModalOpen() || asset.IsVideo() {
				return
			}
			v.fit, v.zoom, v.panX, v.panY = false, 1, 0, 0
			s.markDirty(dirtyGalleryViewer)
		})
		back.OverlayShortcut(0, ui.KeyEqual, func() {
			if subModalOpen() || asset.IsVideo() {
				return
			}
			galleryAdjustZoom(v, galleryZoomStep)
			s.markDirty(dirtyGalleryViewer)
		})
		back.OverlayShortcut(0, ui.KeyMinus, func() {
			if subModalOpen() || asset.IsVideo() {
				return
			}
			galleryAdjustZoom(v, 1/galleryZoomStep)
			s.markDirty(dirtyGalleryViewer)
		})

		back.Children(func() {
			if asset.IsVideo() {
				s.galleryVideoStage(assetID, barBg, opaque)
			} else {
				s.galleryImageStage(assetID)
			}

			// Keep navigation orbs, topbar and footer stably mounted across 100ms
			// video playhead ticks and image zoom/pan updates so presses never drop.
			ui.Dynamic(func() {
				_ = sig.gallery.Get()
				tone := sig.tone.Get()
				g := s.Model.Gallery
				cur, ok := s.galleryAssetByID(assetID)
				if !ok {
					return
				}
				idx := s.galleryAssetIndex(cur.ID)
				total := len(s.gallery.assets)

				// Floating Left / Right Liquid Glass navigation orbs.
				if idx > 0 {
					ui.Box().Style(style.Position(style.Absolute), style.Left(18), style.Top(style.Percent(50)), style.Y(-22)).Children(func() {
						ui.ButtonBase().Key("gallery-viewer-prev").Label("上一项").Tooltip("上一项 (Left)").
							Style(
								style.Width(44), style.Height(44), style.Radius(22),
								style.Justify(style.Center), style.Align(style.Center),
								style.TextColor(paper),
								style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 30, Spread: -2, Color: style.RGBA(0, 0, 0, .38)}),
								style.FocusVisible(style.BorderWidth(1), style.BorderColor(tone)),
							).
							Material(liquidGlass{Tint: style.RGBA(12, 16, 28, .36), Interactive: s.motion(), Accent: s.toneText(), OpaqueFill: s.theme.Surface}).
							Children(func() { glyph("\uE72B", 18) }).
							OnClick(func() {
								s.Dispatch(state.Event{Kind: state.GalleryViewerStep, Gallery: state.GalleryPayload{Step: -1}})
							})
					})
				}
				if idx >= 0 && idx+1 < total {
					ui.Box().Style(style.Position(style.Absolute), style.Right(18), style.Top(style.Percent(50)), style.Y(-22)).Children(func() {
						ui.ButtonBase().Key("gallery-viewer-next").Label("下一项").Tooltip("下一项 (Right)").
							Style(
								style.Width(44), style.Height(44), style.Radius(22),
								style.Justify(style.Center), style.Align(style.Center),
								style.TextColor(paper),
								style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 30, Spread: -2, Color: style.RGBA(0, 0, 0, .38)}),
								style.FocusVisible(style.BorderWidth(1), style.BorderColor(tone)),
							).
							Material(liquidGlass{Tint: style.RGBA(12, 16, 28, .36), Interactive: s.motion(), Accent: s.toneText(), OpaqueFill: s.theme.Surface}).
							Children(func() { glyph("\uE76C", 18) }).
							OnClick(func() {
								s.Dispatch(state.Event{Kind: state.GalleryViewerStep, Gallery: state.GalleryPayload{Step: 1}})
							})
					})
				}

				// Floating Prismatic Liquid Glass top bar.
				ui.Row().Key("gallery-viewer-topbar").Style(
					style.Position(style.Absolute),
					style.Left(18), style.Right(18), style.Top(12),
					style.Height(galleryViewerBarHeight-6),
					style.Padding(0, 16), style.Radius(24),
					style.Align(style.Center), style.Gap(10),
					style.Shadow(style.BoxShadow{X: 0, Y: 14, Blur: 34, Spread: -2, Color: style.RGBA(0, 0, 0, .42)}),
				).Material(liquidGlass{Tint: style.RGBA(12, 16, 28, .44), Clarity: .30, Accent: s.toneText(), OpaqueFill: s.theme.Surface}).
					Children(func() {
						if cur.IsVideo() {
							ui.Box().Style(style.TextColor(tone)).Children(func() { glyph("\uE714", 16) })
						}
						ui.Text(cur.FileName).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(paper), style.SingleLine(true), style.Grow(1), style.Shrink(1)).Tooltip(cur.FileName)
						if idx >= 0 && total > 0 {
							mono(fmt.Sprintf("%d / %d", idx+1, total), 12).Style(style.TextColor(muted))
						}
						if cur.IsVideo() {
							pill := galleryVideoCodecPill(cur)
							ui.Row().Style(style.Height(26), style.Padding(0, 10), style.Radius(8), style.Align(style.Center), style.Background(style.RGBA(255, 255, 255, .06)), style.BorderWidth(1), style.BorderColor(hairline)).Children(func() {
								mono(pill, 11).Style(style.TextColor(paper))
							})
						} else {
							ui.Dynamic(func() {
								_ = sig.galleryViewer.Get()
								_, isFull, loading, _ := s.galleryViewerBitmap(cur.ID)
								if loading && !isFull {
									ui.Text("原图加载中…").Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
								}
							})
							s.gallerySmallButton("gallery-zoom-out", "−", false).Label("缩小").Style(style.Width(32), style.Padding(0)).OnClick(func() {
								galleryAdjustZoom(v, 1/galleryZoomStep)
								s.markDirty(dirtyGalleryViewer)
							})
							ui.Dynamic(func() {
								_ = sig.galleryViewer.Get()
								zoomPct := int(math.Round(float64(v.zoom * 100)))
								if zoomPct <= 0 {
									zoomPct = 100
								}
								mono(fmt.Sprintf("%d%%", zoomPct), 12).Style(style.TextColor(paper), style.Width(48), style.TextAlign(style.Center))
							})
							s.gallerySmallButton("gallery-zoom-in", "+", false).Label("放大").Style(style.Width(32), style.Padding(0)).OnClick(func() {
								galleryAdjustZoom(v, galleryZoomStep)
								s.markDirty(dirtyGalleryViewer)
							})
							s.gallerySmallButton("gallery-zoom-fit", "适应窗口", false).OnClick(func() {
								v.fit, v.panX, v.panY = true, 0, 0
								s.markDirty(dirtyGalleryViewer)
							})
							s.gallerySmallButton("gallery-zoom-actual", "实际尺寸", false).OnClick(func() {
								v.fit, v.zoom, v.panX, v.panY = false, 1, 0, 0
								s.markDirty(dirtyGalleryViewer)
							})
						}
						iconButton("gallery-viewer-close", "关闭查看器", "\uE8BB", 32, func() {
							s.closeGalleryVideo()
							s.rescheduleTimers()
							s.Dispatch(state.Event{Kind: state.GalleryCloseViewer})
						})
					})

				// Floating Prismatic Liquid Glass bottom dock.
				ui.Row().Key("gallery-viewer-footer").Style(
					style.Position(style.Absolute),
					style.Left(18), style.Right(18), style.Bottom(12),
					style.Height(galleryViewerFootHeight-8),
					style.Padding(0, 16), style.Radius(24),
					style.Align(style.Center), style.Gap(8),
					style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 38, Spread: -2, Color: style.RGBA(0, 0, 0, .44)}),
				).Material(liquidGlass{Tint: style.RGBA(12, 16, 28, .46), Clarity: .30, Accent: s.toneText(), OpaqueFill: s.theme.Surface}).
					Children(func() {
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
							metaLine := galleryViewerMetaLine(cur, s.WishLocation)
							ui.Text(metaLine).Style(style.FontSize(12), style.TextColor(paper), style.SingleLine(true)).Tooltip(metaLine)
							srcLine := galleryViewerSourceLine(cur)
							ui.Text(srcLine).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true)).Tooltip(srcLine)
						})

						// Favorite toggle.
						favLabel := "收藏"
						favIcon := "\uEB51"
						favBorder := hairline
						favColor := paper
						if cur.Favorited {
							favLabel = "取消收藏"
							favIcon = "\uEB52"
							favBorder = tone.Alpha(.55)
							favColor = tone
						}
						ui.ButtonBase().Key("gallery-viewer-fav").Label(favLabel).Tooltip(favLabel).
							Style(
								style.Width(galleryControlHeight), style.Height(galleryControlHeight),
								style.Radius(10), style.Justify(style.Center),
								style.Background(style.RGBA(255, 255, 255, .06)),
								style.BorderWidth(1), style.BorderColor(favBorder),
								style.TextColor(favColor),
							).Disabled(g.Busy).
							Children(func() { glyph(favIcon, 15) }).
							OnClick(func() {
								s.Dispatch(state.Event{Kind: state.GalleryToggleFavorite, Enabled: !cur.Favorited, Gallery: state.GalleryPayload{AssetID: cur.ID}})
							})

						s.gallerySmallButton("gallery-viewer-album", "相册", g.Busy).OnClick(func() {
							s.Dispatch(state.Event{Kind: state.GalleryOpenAlbumModal, Gallery: state.GalleryPayload{AssetID: cur.ID}})
						})
						s.gallerySmallButton("gallery-viewer-tag", "标签", g.Busy).OnClick(func() {
							s.Dispatch(state.Event{Kind: state.GalleryOpenTagModal, Gallery: state.GalleryPayload{AssetID: cur.ID}})
						})

						if !cur.IsVideo() {
							s.gallerySmallButton("gallery-viewer-set-bg", "设为背景", g.Busy || !cur.Available || cur.Invalid).OnClick(func() {
								s.Dispatch(state.Event{Kind: state.GallerySetAsBackground, Gallery: state.GalleryPayload{AssetID: cur.ID}})
							})
							s.gallerySmallButton("gallery-viewer-copy", "复制", !cur.Available || cur.Invalid).Label("复制图片").OnClick(func() {
								s.Dispatch(state.Event{Kind: state.GalleryCopyImage, Gallery: state.GalleryPayload{AssetID: cur.ID}})
							})
						}

						s.gallerySmallButton("gallery-viewer-export", "导出", g.Busy || !cur.Available || cur.Invalid).OnClick(func() {
							s.Dispatch(state.Event{Kind: state.GalleryExportSingle, Gallery: state.GalleryPayload{AssetID: cur.ID}})
						})
						s.gallerySmallButton("gallery-viewer-reveal", "位置", !cur.Available).Label("打开文件位置").OnClick(func() {
							s.Dispatch(state.Event{Kind: state.GalleryRevealAsset, Gallery: state.GalleryPayload{AssetID: cur.ID}})
						})
						if !cur.HasArchived && cur.Available && !cur.Invalid {
							s.accentButton("gallery-viewer-archive", "归档").Label("归档副本").Style(style.Height(galleryControlHeight), style.Radius(10), style.Padding(0, 12)).Disabled(g.Busy).OnClick(func() {
								s.Dispatch(state.Event{Kind: state.GalleryArchiveAsset, Gallery: state.GalleryPayload{AssetID: cur.ID}})
							})
						}
					})
			})
		})
	})
}

func (s *Shell) galleryImageStage(assetID int64) {
	sig := s.ensureSignals()
	v := &s.gallery.viewer

	canvasBox := ui.Box().Key("gallery-viewer-canvas").Style(
		style.Position(style.Absolute),
		style.Left(0), style.Right(0),
		style.Top(galleryViewerBarHeight), style.Bottom(galleryViewerFootHeight),
		style.Overflow(style.Clip),
		style.Cursor(func() style.CursorShape {
			_ = sig.galleryViewer.Get()
			if v.dragging {
				return style.CursorGrabbing
			}
			if !v.fit && v.zoom > 1 {
				return style.CursorGrab
			}
			return style.CursorDefault
		}),
	)
	ui.Watch(sig.galleryViewer.Get, func(_, _ uint64) {
		canvasBox.Repaint()
	})
	ui.Watch(sig.gallery.Get, func(_, _ uint64) {
		canvasBox.Repaint()
	})

	canvasBox.OnScroll(func(ev ui.ScrollEvent) bool {
		if ev.DY == 0 {
			return false
		}
		if ev.DY < 0 {
			galleryAdjustZoom(v, galleryZoomStep)
		} else {
			galleryAdjustZoom(v, 1/galleryZoomStep)
		}
		s.markDirty(dirtyGalleryViewer)
		canvasBox.Repaint()
		return true
	}).OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			if ev.Clicks >= 2 {
				if v.fit {
					v.fit, v.zoom, v.panX, v.panY = false, 1, 0, 0
				} else {
					v.fit, v.panX, v.panY = true, 0, 0
				}
				v.dragging = false
				s.markDirty(dirtyGalleryViewer)
				canvasBox.Repaint()
				return
			}
			v.dragging = true
			v.dragLastX, v.dragLastY = ev.X, ev.Y
			s.markDirty(dirtyGalleryViewer)
		case ui.PointerMove:
			if !v.dragging {
				return
			}
			v.panX += ev.X - v.dragLastX
			v.panY += ev.Y - v.dragLastY
			v.dragLastX, v.dragLastY = ev.X, ev.Y
			canvasBox.Repaint()
		case ui.PointerRelease, ui.PointerCancel:
			if v.dragging {
				v.dragging = false
				s.markDirty(dirtyGalleryViewer)
			}
		}
	}).Draw(func(p *ui.Painter, r ui.Rect) {
		asset, ok := s.galleryAssetByID(assetID)
		if !ok {
			return
		}
		bmp, _, _, loadErr := s.galleryViewerBitmap(asset.ID)
		if bmp == nil {
			msg := "正在加载图片…"
			if loadErr != "" {
				msg = "无法加载图片：" + loadErr
			} else if asset.Invalid {
				msg = "图片已损坏或格式不受支持"
			} else if !asset.Available {
				msg = "源文件不存在且没有可用归档副本"
			}
			lay := p.ShapeText(msg, style.FontSize(14), max(r.W-48, 32))
			p.Text(lay, r.X+(r.W-lay.Width)/2, r.Y+(r.H-lay.Height)/2, muted)
			return
		}
		bw, bh := bmp.Size()
		if bw <= 0 || bh <= 0 || r.W <= 0 || r.H <= 0 {
			return
		}
		natW, natH := float32(bw), float32(bh)
		if asset.Width > 0 && asset.Height > 0 {
			natW, natH = float32(asset.Width), float32(asset.Height)
		}
		pad := float32(28)
		availW := max(r.W-2*pad, 32)
		availH := max(r.H-2*pad, 32)
		fitScale := min(availW/natW, availH/natH)
		if fitScale <= 0 {
			fitScale = 1
		}
		scale := v.zoom
		if v.fit {
			scale = fitScale
			v.zoom = fitScale
		}
		dstW := natW * scale
		dstH := natH * scale
		maxPanX := max((dstW-r.W)/2+48, 0)
		maxPanY := max((dstH-r.H)/2+48, 0)
		v.panX = clampFloat32(v.panX, -maxPanX, maxPanX)
		v.panY = clampFloat32(v.panY, -maxPanY, maxPanY)

		dst := ui.Rect{
			X: r.X + (r.W-dstW)/2 + v.panX,
			Y: r.Y + (r.H-dstH)/2 + v.panY,
			W: dstW,
			H: dstH,
		}
		p.Clip(r, 0, func() {
			p.Shadow(dst, 2, 0, 12, 36, 0, style.RGBA(0, 0, 0, .55))
			p.ImageRegion(bmp, ui.Rect{}, dst, ui.ImageOptions{})
			p.Border(dst, style.RGBA(255, 255, 255, .10), 1, 0)
		})
	})
}

func (s *Shell) galleryVideoStage(assetID int64, barBg style.Color, opaque bool) {
	_ = barBg
	_ = opaque
	sig := s.ensureSignals()
	v := &s.gallery.viewer

	stageBottom := galleryViewerFootHeight + galleryVideoBarHeight + 16
	ui.Box().Key("gallery-video-stage").Style(
		style.Position(style.Absolute),
		style.Left(64), style.Right(64),
		style.Top(galleryViewerBarHeight+16), style.Bottom(stageBottom),
		style.Radius(12), style.Overflow(style.Clip),
		style.Background(ink),
		style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .08)),
	).Children(func() {
		// Keep ui.Video stably mounted across 100ms playhead ticks; only re-evaluate
		// when gallery assets/thumbs/tone change or player readiness changes.
		ui.Dynamic(func() {
			_ = sig.gallery.Get()
			tone := sig.tone.Get()
			asset, ok := s.galleryAssetByID(assetID)
			if !ok {
				return
			}
			p := v.videoPlayer
			poster := s.galleryThumb(asset, galleryThumbEdge(s.gallery.dpiScale))
			switch {
			case p != nil && p.Err() == nil:
				ui.Video(p).Fit(ui.Contain).Key(fmt.Sprintf("gallery-video-view-%d", asset.ID)).Style(style.Width(style.Fill), style.Height(style.Fill))
			case poster != nil:
				ui.Image(poster).Fit(ui.Contain).Key(fmt.Sprintf("gallery-video-poster-%d", asset.ID)).Style(style.Width(style.Fill), style.Height(style.Fill)).Label(asset.FileName)
				ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(18), style.Justify(style.Center)).PassThrough(true).Children(func() {
					msg := v.videoErr
					if msg == "" {
						msg = "视频准备中…"
					}
					ui.Row().Style(style.Padding(6, 14), style.Radius(14), style.Background(style.RGBA(10, 11, 15, .82)), style.BorderWidth(1), style.BorderColor(hairline)).Children(func() {
						ui.Text(msg).Style(style.FontSize(12), style.TextColor(paper), style.SingleLine(true))
					})
				})
			default:
				msg := v.videoErr
				if asset.Invalid {
					msg = "视频文件已损坏或格式不受支持"
				} else if !asset.Available {
					msg = "视频源文件不存在且没有可用归档副本"
				} else if p != nil && p.Err() != nil {
					msg = "无法播放视频：" + state.BriefError(p.Err())
				} else if msg == "" {
					msg = "正在打开视频…"
				}
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Justify(style.Center), style.Align(style.Center), style.Gap(10)).Children(func() {
					ui.Box().Style(style.TextColor(tone)).Children(func() { glyph("\uE714", 34) })
					ui.Text(msg).Style(style.FontSize(14), style.TextColor(muted), style.SingleLine(true))
				})
			}
		})
	})

	// Floating glass video playback transport bar. Keep interactive controls
	// stably mounted across 100ms playhead ticks; only re-render time readouts
	// and repaint the scrubber track on tick updates.
	ui.Dynamic(func() {
		_ = sig.gallery.Get()
		tone := sig.tone.Get()
		asset, ok := s.galleryAssetByID(assetID)
		if !ok {
			return
		}
		readPlayback := func() (curDur, totalDur time.Duration, progress float32, playing, unavailable bool) {
			p := v.videoPlayer
			unavailable = p == nil
			if p != nil {
				if p.Err() != nil {
					unavailable = true
				} else {
					playing = p.Playing()
					curDur = p.Position()
					totalDur = p.Duration()
				}
			}
			if totalDur <= 0 && asset.DurationMS > 0 {
				totalDur = time.Duration(asset.DurationMS) * time.Millisecond
			}
			if totalDur > 0 && curDur > 0 {
				progress = clampFloat32(float32(curDur)/float32(totalDur), 0, 1)
			}
			return curDur, totalDur, progress, playing, unavailable
		}

		ui.Row().Key("gallery-video-controls").Style(
			style.Position(style.Absolute),
			style.Left(84), style.Right(84),
			style.Bottom(galleryViewerFootHeight+12),
			style.Height(galleryVideoBarHeight),
			style.Padding(0, 16), style.Gap(12),
			style.Radius(galleryVideoBarHeight/2),
			style.Align(style.Center),
			style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: 0, Color: style.RGBA(0, 0, 0, .42)}),
		).Material(liquidGlass{Tint: style.RGBA(12, 14, 22, .64), OpaqueFill: s.theme.Surface}).
			Children(func() {
				type playBtnKey struct {
					playing     bool
					unavailable bool
				}
				ui.DynamicOn(func() playBtnKey {
					_ = sig.galleryViewer.Get()
					_, _, _, playing, unavailable := readPlayback()
					return playBtnKey{playing: playing, unavailable: unavailable}
				}, func(st playBtnKey) {
					playLabel := "播放视频"
					playGlyph := "\uE768"
					if st.playing {
						playLabel = "暂停视频"
						playGlyph = "\uE769"
					}
					ui.ButtonBase().Key("gallery-video-play").Label(playLabel).Tooltip(playLabel+" (Space)").
						Style(style.Width(32), style.Height(32), style.Radius(16), style.Justify(style.Center), style.Background(tone), style.TextColor(ink)).
						Disabled(st.unavailable).
						Children(func() { glyph(playGlyph, 14) }).
						OnClick(func() {
							p := v.videoPlayer
							if p == nil {
								return
							}
							if p.Playing() {
								p.Pause()
							} else {
								if p.Ended() {
									p.Seek(0)
								}
								p.Play()
							}
							s.markDirty(dirtyGalleryViewer)
							s.rescheduleTimers()
						})
				})

				ui.Dynamic(func() {
					_ = sig.galleryViewer.Get()
					curDur, _, _, _, _ := readPlayback()
					mono(formatGalleryDuration(curDur.Milliseconds()), 12).Style(style.TextColor(paper), style.Width(46))
				})

				// Clickable seek scrubber.
				var trackRect ui.Rect
				scrubber := ui.Box().Key("gallery-video-scrubber").
					Style(style.Grow(1), style.Height(22), style.Cursor(style.CursorPointer)).
					Role(ui.RoleSlider).Label("播放进度").
					Draw(func(pt *ui.Painter, r ui.Rect) {
						trackRect = r
						_, _, progress, _, _ := readPlayback()
						midY := r.Y + r.H/2
						bar := ui.Rect{X: r.X, Y: midY - 3, W: r.W, H: 6}
						pt.Fill(bar, style.RGBA(255, 255, 255, .14), 3)
						fillW := r.W * progress
						if fillW > 0 {
							pt.Fill(ui.Rect{X: r.X, Y: midY - 3, W: fillW, H: 6}, tone, 3)
						}
						knobX := r.X + fillW
						pt.Fill(ui.Rect{X: knobX - 6, Y: midY - 6, W: 12, H: 12}, paper, 6)
					}).
					OnPointer(func(ev ui.PointerEvent) {
						_, totalDur, _, _, unavailable := readPlayback()
						p := v.videoPlayer
						if unavailable || p == nil || totalDur <= 0 || trackRect.W <= 0 {
							return
						}
						if ev.Kind == ui.PointerPress && ev.Button == 0 {
							ratio := clampFloat32(ev.X/trackRect.W, 0, 1)
							p.Seek(time.Duration(float64(totalDur) * float64(ratio)))
							s.markDirty(dirtyGalleryViewer)
							s.rescheduleTimers()
						}
					})
				ui.Watch(sig.galleryViewer.Get, func(_, _ uint64) {
					scrubber.Repaint()
				})

				ui.Dynamic(func() {
					_ = sig.galleryViewer.Get()
					_, totalDur, _, _, _ := readPlayback()
					mono(formatGalleryDuration(totalDur.Milliseconds()), 12).Style(style.TextColor(muted), style.Width(46), style.TextAlign(style.End))
				})

				type muteBtnKey struct {
					muted       bool
					unavailable bool
				}
				ui.DynamicOn(func() muteBtnKey {
					_ = sig.galleryViewer.Get()
					_, _, _, _, unavailable := readPlayback()
					return muteBtnKey{muted: v.videoMuted, unavailable: unavailable}
				}, func(st muteBtnKey) {
					muteLabel := "静音"
					muteGlyph := "\uE767"
					if st.muted {
						muteLabel = "取消静音"
						muteGlyph = "\uE74F"
					}
					ui.ButtonBase().Key("gallery-video-mute").Label(muteLabel).Tooltip(muteLabel+" (M)").
						Style(
							style.Width(30), style.Height(30), style.Radius(8),
							style.Justify(style.Center), style.TextColor(paper),
							style.Hover(style.Background(style.RGBA(255, 255, 255, .08))),
							style.FocusVisible(style.Background(style.RGBA(255, 255, 255, .08))),
						).Disabled(st.unavailable).
						Children(func() { glyph(muteGlyph, 15) }).
						OnClick(func() {
							v.videoMuted = !v.videoMuted
							if p := v.videoPlayer; p != nil {
								p.SetMuted(v.videoMuted)
							}
							s.markDirty(dirtyGalleryViewer)
						})
				})
			})
	})
}

func galleryVideoCodecPill(a GalleryAsset) string {
	var parts []string
	if strings.EqualFold(a.MIMEType, "video/quicktime") {
		parts = append(parts, "MOV")
	} else {
		parts = append(parts, "MP4")
	}
	switch {
	case a.VideoCodec != "" && a.AudioCodec != "":
		parts = append(parts, a.VideoCodec+"/"+a.AudioCodec)
	case a.VideoCodec != "":
		parts = append(parts, a.VideoCodec)
	}
	if a.DurationMS > 0 {
		parts = append(parts, formatGalleryDuration(a.DurationMS))
	}
	return strings.Join(parts, " · ")
}

func galleryAdjustZoom(v *galleryViewerState, factor float32) {
	if v.zoom <= 0 {
		v.zoom = 1
	}
	v.fit = false
	v.zoom = clampFloat32(v.zoom*factor, galleryZoomMin, galleryZoomMax)
}

func clampFloat32(x, lo, hi float32) float32 {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

func galleryViewerMetaLine(a GalleryAsset, loc *time.Location) string {
	if loc == nil {
		loc = time.Local
	}
	var parts []string
	if a.Width > 0 && a.Height > 0 {
		parts = append(parts, fmt.Sprintf("%d × %d", a.Width, a.Height))
	}
	if a.IsVideo() && a.DurationMS > 0 {
		parts = append(parts, formatGalleryDuration(a.DurationMS))
	}
	if a.ByteSize > 0 {
		parts = append(parts, formatGalleryBytes(a.ByteSize))
	}
	if a.IsVideo() {
		container := "MP4"
		if strings.EqualFold(a.MIMEType, "video/quicktime") {
			container = "MOV"
		}
		switch {
		case a.VideoCodec != "" && a.AudioCodec != "":
			parts = append(parts, fmt.Sprintf("%s (%s / %s)", container, a.VideoCodec, a.AudioCodec))
		case a.VideoCodec != "":
			parts = append(parts, fmt.Sprintf("%s (%s)", container, a.VideoCodec))
		default:
			parts = append(parts, container)
		}
	} else if a.MIMEType != "" {
		parts = append(parts, strings.ToUpper(strings.TrimPrefix(a.MIMEType, "image/")))
	}
	if !a.CapturedAt.IsZero() {
		parts = append(parts, "拍摄时间 "+a.CapturedAt.In(loc).Format("2006-01-02 15:04:05"))
	} else if !a.ModifiedAt.IsZero() {
		parts = append(parts, "修改时间 "+a.ModifiedAt.In(loc).Format("2006-01-02 15:04:05"))
	}
	if len(parts) == 0 {
		return "无可用媒体属性"
	}
	return strings.Join(parts, " · ")
}

func galleryViewerSourceLine(a GalleryAsset) string {
	var tags []string
	if a.HasCached {
		tags = append(tags, "游戏缓存")
	}
	if a.HasExported {
		tags = append(tags, "已保存目录")
	}
	if a.HasCustom {
		tags = append(tags, "自定义目录")
	}
	if a.HasArchived {
		tags = append(tags, "已归档")
	}
	if !a.Available {
		tags = append(tags, "源文件不存在")
	}
	if a.Invalid {
		tags = append(tags, "文件损坏")
	}
	uidText := "UID 未知"
	if len(a.UIDs) > 0 {
		uidText = "UID " + strings.Join(a.UIDs, " / ")
	}
	line := fmt.Sprintf("来源：%s · %s", strings.Join(tags, " + "), uidText)
	if len(a.Tags) > 0 {
		line += " · #" + strings.Join(a.Tags, " #")
	}
	return line
}
