// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

type galleryBodyMode uint8

const (
	galleryBodyFailed galleryBodyMode = iota
	galleryBodyEmpty
	galleryBodyCanvas
	galleryBodyTimeline
	galleryBodyFilm
)

type galleryListItem struct {
	key      string
	kind     galleryRowKind
	date     string
	count    int
	cols     int
	tileW    float32
	imgH     float32
	tileH    float32
	assetIDs []int64
}

func (s *Shell) galleryPageMount() {
	c := ui.Current()
	sig := s.ensureSignals()

	canRunShortcut := func() bool {
		return !c.ShortcutRepeated() &&
			!s.Model.Gallery.ModalOpen() &&
			s.Model.Overlay == state.NoOverlay &&
			!s.gallery.searchFocused
	}
	ui.Shortcut(ui.Ctrl, ui.KeyA, func() {
		if !canRunShortcut() {
			return
		}
		s.Dispatch(state.Event{Kind: state.GallerySelectAll})
	})
	ui.Shortcut(ui.Ctrl, ui.KeyC, func() {
		if !canRunShortcut() {
			return
		}
		if id := s.galleryShortcutTargetID(); id > 0 {
			if a, ok := s.galleryAssetByID(id); ok && !a.IsVideo() {
				s.Dispatch(state.Event{Kind: state.GalleryCopyImage, Gallery: state.GalleryPayload{AssetID: id}})
			}
		}
	})
	ui.Shortcut(ui.Ctrl, ui.KeyS, func() {
		if !canRunShortcut() {
			return
		}
		g := s.Model.Gallery
		if g.SelectMode && g.SelectedCnt > 0 {
			s.Dispatch(state.Event{Kind: state.GalleryExportSelected})
		} else if id := s.galleryShortcutTargetID(); id > 0 {
			s.Dispatch(state.Event{Kind: state.GalleryExportSingle, Gallery: state.GalleryPayload{AssetID: id}})
		}
	})
	for key, step := range map[ui.Key]int{ui.KeyLeft: -1, ui.KeyRight: 1} {
		ui.Shortcut(0, key, func() {
			if canRunShortcut() && s.Model.Gallery.ViewMode == state.GalleryViewFilm {
				s.focusFilm(s.filmIndex() + step)
			}
		})
	}
	ui.Shortcut(0, ui.KeySpace, func() {
		if !canRunShortcut() {
			return
		}
		if id := s.galleryShortcutTargetID(); id > 0 {
			s.gallery.viewer.reset(id)
			s.Dispatch(state.Event{Kind: state.GalleryOpenViewer, Gallery: state.GalleryPayload{AssetID: id}})
		}
	})
	ui.Shortcut(0, ui.Key0, func() {
		if !canRunShortcut() || s.Model.Gallery.ViewMode != state.GalleryViewCanvas {
			return
		}
		viewW, viewH := s.galleryCanvasViewport(c)
		q := s.gallery.canvas.ensureQuilt(s.gallery.assets, s.gallery.rowsRev)
		s.gallery.canvas.recenter(q, viewW, viewH)
		s.markDirty(dirtyGalleryCanvas | dirtyGallery)
	})

	// When the fullscreen viewer covers the viewport (96% opaque), skip building
	// and blurring the hidden gallery wall, floating chrome, and header blurs.
	ui.DynamicOn(func() bool {
		_ = sig.gallery.Get()
		return s.Model.Gallery.ViewerOpen
	}, func(viewerOpen bool) {
		if viewerOpen {
			return
		}
		s.galleryWallMount()
	})

	// Centered gallery modals (viewer, organization dialogs, settings, delete confirmations).
	s.galleryViewerOverlayMount()
	s.galleryAlbumModalOverlayMount()
	s.galleryTagModalOverlayMount()
	s.gallerySettingsOverlayMount()
	s.galleryDeleteArchiveConfirmMount()
	s.galleryBatchDeleteArchiveConfirmMount()
}

func (s *Shell) galleryWallMount() {
	c := ui.Current()
	sig := s.ensureSignals()

	root := ui.Box().Key("gallery-wall-root").Style(style.Position(style.Absolute), style.Left(railWidth), style.Right(0), style.Top(0), style.Bottom(0))
	root.Draw(func(p *ui.Painter, _ ui.Rect) {
		if sc := p.Scale(); sc > 0 {
			s.gallery.dpiScale = sc
		}
	})
	root.Children(func() {
		// Surface + main body: switched only when moving between Failed / Empty /
		// Infinite Canvas / Date Timeline so the floating search header stays
		// mounted across filter changes.
		type galleryBodyKey struct {
			mode   galleryBodyMode
			opaque bool
		}
		ui.DynamicOn(func() galleryBodyKey {
			_ = sig.gallery.Get()
			prefs := c.Preferences()
			opaque := prefs.HighContrast || prefs.ReduceTransparency
			g := s.Model.Gallery
			var mode galleryBodyMode
			switch {
			case g.Phase == state.GalleryFailed && len(s.gallery.assets) == 0:
				mode = galleryBodyFailed
			case len(s.gallery.assets) == 0:
				mode = galleryBodyEmpty
			case g.ViewMode == state.GalleryViewFilm:
				mode = galleryBodyFilm
			case g.ViewMode == state.GalleryViewCanvas:
				mode = galleryBodyCanvas
			default:
				mode = galleryBodyTimeline
			}
			return galleryBodyKey{mode: mode, opaque: opaque}
		}, func(bk galleryBodyKey) {
			mode, opaque := bk.mode, bk.opaque
			surface := canvas("gallery-surface")
			if opaque {
				surface.Style(style.Background(s.theme.Surface))
			} else if mode == galleryBodyCanvas {
				// Let the atmospheric blurred backdrop soften any exposed canvas
				// edge when zoomed out or showing a small library — no harsh black bars.
				surface.Style(style.Background(style.RGBA(9, 11, 18, .28)))
			}
			if !opaque {
				if attrs := s.fadeTransitionAttrs(galleryFade); len(attrs) > 0 {
					surface.Style(attrs...)
				}
			}
			surface.Children(func() {
				switch mode {
				case galleryBodyFailed:
					ui.Dynamic(func() {
						_ = sig.gallery.Get()
						g := s.Model.Gallery
						gridTop := galleryGridTop
						if g.Notice != "" {
							gridTop = galleryGridTopNotice
						}
						s.galleryEmptyCard(gridTop, Localize("无法读取相册索引"), Localize(g.Error), true)
					})
				case galleryBodyEmpty:
					ui.Dynamic(func() {
						_ = sig.gallery.Get()
						g := s.Model.Gallery
						gridTop := galleryGridTop
						if g.Notice != "" {
							gridTop = galleryGridTopNotice
						}
						title, body := Localize("还没有发现摄影作品"), Localize("在《异环》中拍照或录屏，或保存到系统图片/视频目录后，海特洛相册会自动发现并整理你的作品。也可以手动添加自定义文件夹。")
						if g.Phase == state.GalleryScanning {
							title, body = Localize("正在扫描媒体目录"), Localize("正在读取游戏拍照、录像缓存与系统导出目录的元数据…")
						} else if g.TotalCount > 0 {
							title, body = Localize("当前筛选条件下没有媒体"), Localize("清空搜索词，或切换分类、相册、标签与 UID 筛选器可查看全部已索引作品。")
						}
						s.galleryEmptyCard(gridTop, title, body, false)
					})
				case galleryBodyCanvas:
					s.galleryInfiniteCanvasMount(opaque)
				case galleryBodyFilm:
					s.galleryFilmMount(opaque)
				case galleryBodyTimeline:
					s.galleryVirtualGridMount(opaque)
				}
			})
		})

		isCanvasWall := func() bool {
			_ = sig.gallery.Get()
			g := s.Model.Gallery
			return g.ViewMode == state.GalleryViewCanvas && len(s.gallery.assets) > 0 && g.Phase != state.GalleryFailed
		}

		ui.Dynamic(func() {
			if s.stationTheme() && !isCanvasWall() && ui.Current().Size().Get().Width >= 1180 {
				ui.Box().Style(style.Position(style.Absolute), style.Left(stationInset), style.Right(stationInset), style.Top(stationHeaderRule), style.Height(1), style.Background(hairline)).PassThrough(true)
			}
		})
		// 画布模式让工具栏悬浮在照片上，列表与空状态使用独立页眉。
		ui.Column().Key("gallery-header").Style(
			style.Position(style.Absolute),
			style.Left(func() style.Length {
				if s.stationTheme() && !isCanvasWall() {
					return style.Px(stationInset)
				}
				return style.Px(galleryInset)
			}), style.Right(galleryInset),
			style.Top(func() style.Length {
				if isCanvasWall() {
					return style.Px(galleryCanvasBarTop)
				}
				if s.stationTheme() && ui.Current().Size().Get().Width >= 1180 {
					return style.Px(stationHeadingTop + 10)
				}
				return style.Px(galleryHeaderTop)
			}),
			style.Gap(6),
		).PassThrough(true).Children(func() {
			s.galleryToolbarMount(isCanvasWall)
			ui.Dynamic(func() {
				if s.stationTheme() && !isCanvasWall() && ui.Current().Size().Get().Width >= 1180 {
					ui.Box().Style(style.Height(20))
				}
			})
			ui.Dynamic(func() {
				_ = sig.gallery.Get()
				_ = sig.tone.Get()
				g := s.Model.Gallery
				s.galleryScopeBar(g, s.toneText(), isCanvasWall())
				if g.Notice != "" {
					color := muted
					if g.NoticeWarn {
						color = s.wishWarningColor()
					}
					if isCanvasWall() {
						ui.Row().Style(style.AlignSelf(style.Start), style.Height(26), style.Padding(0, 12), style.Radius(13), style.Align(style.Center)).
							Style(style.Background(albumBase)).Children(func() {
							ui.Text(Localize(g.Notice)).Style(style.FontSize(12), style.TextColor(color), style.SingleLine(true)).Tooltip(Localize(g.Notice))
						})
					} else {
						ui.Text(Localize(g.Notice)).Style(style.FontSize(12), style.TextColor(color), style.SingleLine(true)).Tooltip(Localize(g.Notice))
					}
				}
			})
		})

		// 缩放和重置会同时更新相册信号，单纯平移不影响工具栏。
		ui.Dynamic(func() {
			_ = sig.gallery.Get()
			_ = sig.tone.Get()
			sz := c.Size().Get()
			surfaceW := max(sz.Width-railWidth, 480)
			surfaceH := max(sz.Height, 360)
			g := s.Model.Gallery
			isCanvas := g.ViewMode == state.GalleryViewCanvas
			s.galleryStatusBar(g, s.toneText(), surfaceW, surfaceH, isCanvas && len(s.gallery.assets) > 0)
		})
	})
}

func (s *Shell) galleryShortcutTargetID() int64 {
	if s.Model.Gallery.ViewMode == state.GalleryViewCanvas && s.gallery.canvas.hoveredID > 0 {
		if _, ok := s.galleryAssetByID(s.gallery.canvas.hoveredID); ok {
			return s.gallery.canvas.hoveredID
		}
	}
	if s.Model.Gallery.FocusedID > 0 {
		if _, ok := s.galleryAssetByID(s.Model.Gallery.FocusedID); ok {
			return s.Model.Gallery.FocusedID
		}
	}
	if len(s.gallery.selected) > 0 {
		for _, a := range s.gallery.assets {
			if s.gallery.selected[a.ID] {
				return a.ID
			}
		}
	}
	if len(s.gallery.assets) > 0 {
		return s.gallery.assets[0].ID
	}
	return 0
}

func (s *Shell) gallerySmallButton(key, label string, disabled bool) ui.Element {
	return s.quietButton(key, label, disabled).Style(style.Height(galleryControlHeight), style.Radius(17), style.Padding(0, 12))
}

func (s *Shell) galleryToolbarMount(isCanvasWall func() bool) {
	sig := s.ensureSignals()

	ui.Row().Key("gallery-toolbar").Style(
		style.Width(style.Fill), style.Dynamic(func() style.Attr {
			if s.stationTheme() && !isCanvasWall() && ui.Current().Size().Get().Width >= 1180 {
				return style.Padding(0, 116, 0, 0)
			}
			return style.Padding(0)
		}), style.Height(galleryToolbarHeight),
		style.Align(style.Center), style.Gap(8),
	).PassThrough(true).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(10), style.Grow(1), style.MinWidth(0)).PassThrough(true).Children(func() {
			ui.Dynamic(func() {
				_ = sig.gallery.Get()
				_ = sig.tone.Get()
				g := s.Model.Gallery
				if isCanvasWall() {
					if !g.SelectMode {
						s.galleryScopeTabsPill(g, s.toneText(), true)
					}
					return
				}
				if s.stationTheme() && ui.Current().Size().Get().Width >= 1180 {
					stationTitle(Localize("海特洛相册"), s.toneText())
				} else {
					ui.Text(Localize("海特洛相册")).Style(style.FontSize(26), style.FontWeight(700), style.SingleLine(true))
				}
				countText := fmt.Sprintf(Localize("%d 项"), g.TotalCount)
				if g.FilteredCount != g.TotalCount {
					countText = fmt.Sprintf("%d / %d", g.FilteredCount, g.TotalCount)
				}
				ui.Text(countText).Style(style.Font(monoFont), style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
			})
		})

		ui.DynamicOn(func() bool {
			_ = sig.gallery.Get()
			return s.Model.Gallery.SelectMode
		}, func(selectMode bool) {
			if selectMode {
				s.gallery.searchFocused = false
				ui.Dynamic(func() {
					_ = sig.gallery.Get()
					_ = sig.tone.Get()
					g := s.Model.Gallery
					toneText := s.toneText()
					selAssets := s.gallerySelectedAssets()
					allFav := len(selAssets) > 0
					hasArch := false
					hasUnarch := false
					for _, a := range selAssets {
						if !a.Favorited {
							allFav = false
						}
						if a.HasArchived {
							hasArch = true
						} else if a.Available && !a.Invalid {
							hasUnarch = true
						}
					}

					ui.Row().Style(style.Height(38), style.Padding(0, 6, 0, 12), style.Radius(19), style.Align(style.Center), style.Gap(6), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 26, Spread: -2, Color: style.RGBA(0, 0, 0, .34)})).
						Style(style.Background(albumBase)).Children(func() {
						ui.Textf(Localize("已选 %d"), g.SelectedCnt).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(toneText), style.SingleLine(true))
						s.gallerySmallButton("gallery-select-all", Localize("全选"), g.FilteredCount == 0).OnClick(func() {
							s.Dispatch(state.Event{Kind: state.GallerySelectAll})
						})
						favLabel := Localize("收藏")
						if allFav {
							favLabel = Localize("取消收藏")
						}
						s.gallerySmallButton("gallery-batch-fav", favLabel, g.Busy || g.SelectedCnt == 0).OnClick(func() {
							s.Dispatch(state.Event{Kind: state.GalleryBatchFavorite, Enabled: !allFav})
						})
						s.gallerySmallButton("gallery-batch-album", Localize("加入相册 ▾"), g.Busy || g.SelectedCnt == 0).Label(Localize("批量加入相册")).Menu(func(m *ui.Menu) {
							for _, al := range s.gallery.albums {
								al := al
								m.Item(fmt.Sprintf("%s (%d)", al.Name, al.Count)).OnClick(func() {
									s.Dispatch(state.Event{Kind: state.GalleryAddToAlbum, Gallery: state.GalleryPayload{AlbumID: al.ID}})
								})
							}
							if len(s.gallery.albums) > 0 {
								m.Separator()
							}
							m.Item(Localize("新建或管理相册…")).OnClick(func() {
								s.Dispatch(state.Event{Kind: state.GalleryOpenAlbumModal})
							})
						})
						s.gallerySmallButton("gallery-batch-tag", Localize("标签"), g.Busy || g.SelectedCnt == 0).OnClick(func() {
							s.Dispatch(state.Event{Kind: state.GalleryOpenTagModal})
						})
						s.gallerySmallButton("gallery-batch-archive", Localize("归档"), g.Busy || !hasUnarch).OnClick(func() {
							s.Dispatch(state.Event{Kind: state.GalleryArchiveSelected})
						})
						s.accentButton("gallery-batch-export", fmt.Sprintf(Localize("导出 (%d)"), g.SelectedCnt)).
							Style(style.Height(galleryControlHeight), style.Radius(16), style.Padding(0, 14)).Disabled(g.Busy || g.SelectedCnt == 0).
							OnClick(func() { s.Dispatch(state.Event{Kind: state.GalleryExportSelected}) })
						s.gallerySmallButton("gallery-batch-del-archive", Localize("删除归档"), g.Busy || !hasArch).OnClick(func() {
							s.Dispatch(state.Event{Kind: state.GalleryRequestBatchDeleteArchive})
						})
						s.gallerySmallButton("gallery-exit-select", Localize("取消多选"), false).OnClick(func() {
							s.Dispatch(state.Event{Kind: state.GalleryToggleSelectMode})
						})
					})
				})
				return
			}

			// 保持搜索输入框挂载，保留编辑状态。
			searchFocusedSig := ui.NewSignal(false)

			ui.Row().Key("gallery-tools-pill").Style(
				style.Height(galleryToolbarHeight), style.Padding(3, 5, 3, 10), style.Radius(galleryToolbarHeight/2),
				style.Align(style.Center), style.Gap(4),
				style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 28, Spread: -2, Color: style.RGBA(0, 0, 0, .34)}),
			).Style(style.Background(albumBase)).Children(func() {
				ui.Row().Key("gallery-search-box").Style(
					style.Width(gallerySearchWidth), style.Height(galleryControlHeight-2),
					style.Padding(0, 6), style.Radius(15),
					style.Align(style.Center), style.Gap(6),
					style.Background(func() style.Color {
						if searchFocusedSig.Get() {
							return style.RGBA(255, 255, 255, .10)
						}
						return style.Transparent
					}),
				).Children(func() {
					ui.Box().Style(style.TextColor(muted)).Children(func() { glyph("\uE721", 12) })
					inp := s.textField(sig.gallerySearch).
						Placeholder(Localize("搜索文件、标签、相册…")).
						OnSubmit(func() {
							s.gallery.searchInput = sig.gallerySearch.Peek()
							s.Dispatch(state.Event{Kind: state.GallerySetSearch, Gallery: state.GalleryPayload{Search: s.gallery.searchInput}})
						}).
						Key("gallery-search-input").
						Label(Localize("搜索相册")).
						Style(style.Grow(1), style.MinWidth(0), style.Height(galleryControlHeight-6), style.Padding(0, 2), style.FontSize(12), style.Background(style.Transparent), style.BorderWidth(0), style.BorderColor(style.Transparent), style.TextColor(paper)).
						OnChange(func() {
							s.gallery.searchInput = sig.gallerySearch.Peek()
							s.Dispatch(state.Event{Kind: state.GallerySetSearch, Gallery: state.GalleryPayload{Search: s.gallery.searchInput}})
						})
					ui.Watch(inp.Focused, func(focused, _ bool) {
						s.gallery.searchFocused = focused
						searchFocusedSig.Set(focused)
					})
					ui.Show(func() bool {
						return sig.gallerySearch.Get() != ""
					}, func() {
						ui.ButtonBase().Style(s.buttonMotion()).Key("gallery-search-clear").Label(Localize("清除搜索")).
							Style(
								style.Width(18), style.Height(18), style.Radius(9),
								style.Justify(style.Center), style.TextColor(muted),
								style.Hover(style.Background(style.RGBA(255, 255, 255, .12)), style.TextColor(paper)),
								style.FocusVisible(style.Background(style.RGBA(255, 255, 255, .12)), style.TextColor(paper)),
							).
							Children(func() { glyph("\uE8BB", 9) }).
							OnClick(func() {
								s.gallery.searchInput = ""
								s.syncFormSignals()
								s.Dispatch(state.Event{Kind: state.GallerySetSearch, Gallery: state.GalleryPayload{Search: ""}})
							})
					})
				})

				ui.Box().Style(style.Width(1), style.Height(16), style.Background(style.RGBA(255, 255, 255, .12))).PassThrough(true)

				ui.Dynamic(func() {
					_ = sig.gallery.Get()
					_ = sig.tone.Get()
					g := s.Model.Gallery

					pillBtn := func(key, label, accLabel, icon string, disabled bool) ui.Element {
						textColor := paper.Alpha(.88)
						if disabled {
							textColor = style.Hex("#6E7482")
						}
						attrs := []style.Attr{
							style.Height(galleryControlHeight - 2), style.Padding(0, 10), style.Radius(15),
							style.Gap(5), style.Justify(style.Center), style.Align(style.Center),
							style.Background(style.Transparent), style.TextColor(textColor),
						}
						if !disabled {
							hoverAttr := style.Of(style.Background(style.RGBA(255, 255, 255, .12)), style.TextColor(paper))
							attrs = append(attrs, style.Hover(hoverAttr), style.FocusVisible(hoverAttr), style.Pressed(style.Background(style.RGBA(255, 255, 255, .18))))
						}
						b := ui.ButtonBase().Style(s.buttonMotion()).Key(key).Label(accLabel).Tooltip(accLabel).Style(attrs...).Disabled(disabled).DimDisabled(false)
						b.Children(func() {
							if icon != "" {
								glyph(icon, 12.5)
							}
							ui.Text(label).Style(style.FontSize(12), style.FontWeight(500), style.SingleLine(true))
						})
						return b
					}

					ui.Row().Style(style.Align(style.Center), style.Gap(2)).Children(func() {
						toggleLabel := Localize("日期列表")
						toggleIcon := "\uE8FD"
						nextMode := state.GalleryViewTimeline
						if g.ViewMode != state.GalleryViewCanvas {
							toggleLabel = Localize("无限画廊")
							toggleIcon = "\uE80A"
							nextMode = state.GalleryViewCanvas
						}
						pillBtn("gallery-view-mode", toggleLabel, toggleLabel, toggleIcon, false).Tooltip(Localize("切换到") + toggleLabel).OnClick(func() {
							s.Dispatch(state.Event{Kind: state.GallerySetViewMode, Gallery: state.GalleryPayload{ViewMode: nextMode}})
						})

						filmLabel, mode := Localize("底片"), state.GalleryViewFilm
						if g.ViewMode == state.GalleryViewFilm {
							filmLabel, mode = Localize("日期列表"), state.GalleryViewTimeline
						}
						pillBtn("gallery-film", filmLabel, filmLabel, "", false).OnClick(func() {
							s.Dispatch(state.Event{Kind: state.GallerySetViewMode, Gallery: state.GalleryPayload{ViewMode: mode}})
						})
						refreshLabel := Localize("刷新")
						if g.Phase == state.GalleryScanning {
							refreshLabel = Localize("扫描中")
						}
						pillBtn("gallery-refresh", refreshLabel, refreshLabel, "", g.Phase == state.GalleryScanning || g.Busy).OnClick(func() {
							s.Dispatch(state.Event{Kind: state.GalleryRefresh})
						})

						pillBtn("gallery-multi-select", Localize("多选"), Localize("多选"), "", len(s.gallery.assets) == 0).OnClick(func() {
							s.Dispatch(state.Event{Kind: state.GalleryToggleSelectMode})
						})

						pillBtn("gallery-settings-btn", Localize("设置"), Localize("相册设置"), "", false).OnClick(func() {
							s.Dispatch(state.Event{Kind: state.GalleryOpenSettings})
						})
					})
				})
			})
		})
	})
}

func (s *Shell) galleryScopeTabsPill(g state.GalleryState, toneText style.Color, canvasWall bool) {
	tabs := []struct {
		key   string
		label string
		count int
		scope state.GalleryScope
	}{
		{"gallery-tab-all", Localize("全部媒体"), g.TotalCount, state.GalleryScopeAll},
		{"gallery-tab-fav", Localize("收藏"), g.FavoriteCount, state.GalleryScopeFavorites},
		{"gallery-tab-videos", Localize("视频"), g.VideoCount, state.GalleryScopeVideos},
		{"gallery-tab-cached", Localize("游戏缓存"), g.CachedCount, state.GalleryScopeCached},
		{"gallery-tab-exported", Localize("已保存"), g.ExportedCount, state.GalleryScopeExported},
		{"gallery-tab-archived", Localize("已归档"), g.ArchivedCount, state.GalleryScopeArchived},
	}
	ui.Row().Style(style.Height(34), style.Padding(3), style.Gap(2), style.Radius(17), style.Align(style.Center), style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -2, Color: style.RGBA(0, 0, 0, .34)})).
		Role(ui.RoleTabList).Label(Localize("相册分类筛选")).
		Style(style.Background(albumBase)).
		Children(func() {
			for _, tab := range tabs {
				tab := tab
				selected := g.Scope == tab.scope
				title := fmt.Sprintf("%s %d", tab.label, tab.count)
				tabAttrs := []style.Attr{
					style.Height(28), style.Padding(0, 9), style.Radius(14),
					style.Justify(style.Center), style.Align(style.Center),
				}
				if selected {
					tabAttrs = append(tabAttrs, style.Background(style.RGBA(255, 255, 255, .17)), style.TextColor(paper))
				} else {
					tabAttrs = append(tabAttrs,
						style.Background(style.Transparent),
						style.TextColor(paper.Alpha(.74)),
						style.Hover(style.Background(style.RGBA(255, 255, 255, .08)), style.TextColor(paper)),
						style.FocusVisible(style.Background(style.RGBA(255, 255, 255, .08)), style.TextColor(paper)),
					)
				}
				ui.ButtonBase().Style(s.buttonMotion()).Key(tab.key).Label(tab.label).Role(ui.RoleTab).Checked(selected).
					Style(tabAttrs...).
					Children(func() {
						ui.Text(title).Style(style.FontSize(11.5), style.FontWeight(600), style.SingleLine(true))
					}).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.GallerySetScope, Gallery: state.GalleryPayload{Scope: tab.scope}})
				})
			}
		})
}

func (s *Shell) galleryScopeBar(g state.GalleryState, toneText style.Color, canvasWall bool) {
	if canvasWall && g.SelectMode {
		return
	}
	ui.Row().Key("gallery-scope-tabs").Style(style.Width(style.Fill), style.Height(galleryTabsHeight), style.Align(style.Center), style.Gap(8)).
		PassThrough(true).Children(func() {
		if !canvasWall {
			s.galleryScopeTabsPill(g, toneText, false)
		}

		ui.Box().Style(style.Grow(1)).PassThrough(true)

		// 筛选项共用实色背景，避免亮色照片影响可读性。
		filterPill := func(key, label, accLabel string) ui.Element {
			b := ui.ButtonBase().Style(s.buttonMotion()).Key(key).Label(accLabel).Style(
				style.Height(26), style.Padding(0, 9), style.Radius(13),
				style.Justify(style.Center), style.Align(style.Center),
				style.TextColor(paper.Alpha(.88)),
				style.Background(style.Transparent),
				style.Hover(style.Background(style.RGBA(255, 255, 255, .12)), style.TextColor(paper)),
				style.FocusVisible(style.Background(style.RGBA(255, 255, 255, .12)), style.TextColor(paper)),
			)
			b.Children(func() { ui.Text(label).Style(style.FontSize(12), style.FontWeight(500), style.SingleLine(true)) })
			return b
		}

		if !g.SelectMode {
			ui.Row().Style(style.Height(32), style.Padding(3, 4), style.Gap(2), style.Radius(16), style.Align(style.Center), style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 22, Spread: -2, Color: style.RGBA(0, 0, 0, .32)})).
				Style(style.Background(albumBase)).Children(func() {
				albumLabel := Localize("相册 ▾")
				if g.AlbumID > 0 {
					if name := s.galleryAlbumName(g.AlbumID); name != "" {
						albumLabel = truncateRunes(name, 5) + " ▾"
					}
				}
				filterPill("gallery-album-filter", albumLabel, Localize("相册筛选")).Menu(func(m *ui.Menu) {
					m.Item(Localize("全部相册")).Radio(g.AlbumID == 0).OnClick(func() {
						s.Dispatch(state.Event{Kind: state.GallerySetAlbum, Gallery: state.GalleryPayload{AlbumID: 0}})
					})
					for _, al := range s.gallery.albums {
						al := al
						m.Item(fmt.Sprintf("%s (%d)", al.Name, al.Count)).Radio(g.AlbumID == al.ID).OnClick(func() {
							s.Dispatch(state.Event{Kind: state.GallerySetAlbum, Gallery: state.GalleryPayload{AlbumID: al.ID}})
						})
					}
					m.Separator()
					m.Item(Localize("管理 / 新建相册…")).OnClick(func() {
						s.Dispatch(state.Event{Kind: state.GalleryOpenAlbumModal})
					})
				})

				tagLabel := Localize("标签 ▾")
				if g.Tag != "" {
					tagLabel = "#" + truncateRunes(g.Tag, 4) + " ▾"
				}
				filterPill("gallery-tag-filter", tagLabel, Localize("标签筛选")).Menu(func(m *ui.Menu) {
					m.Item(Localize("全部标签")).Radio(g.Tag == "").OnClick(func() {
						s.Dispatch(state.Event{Kind: state.GallerySetTag, Gallery: state.GalleryPayload{Tag: ""}})
					})
					if len(s.gallery.tags) == 0 {
						m.Item(Localize("暂无已创建标签")).Disabled(true)
					}
					for _, t := range s.gallery.tags {
						t := t
						m.Item(fmt.Sprintf("#%s (%d)", t.Name, t.Count)).Radio(strings.EqualFold(g.Tag, t.Name)).OnClick(func() {
							s.Dispatch(state.Event{Kind: state.GallerySetTag, Gallery: state.GalleryPayload{Tag: t.Name}})
						})
					}
				})

				uidLabel := "UID ▾"
				switch g.UID {
				case "":
				case state.GalleryUIDUnknown:
					uidLabel = Localize("未知 ▾")
				default:
					uidLabel = shortUID(g.UID) + " ▾"
				}
				filterPill("gallery-uid-filter", uidLabel, Localize("UID 筛选")).Menu(func(m *ui.Menu) {
					m.Item(Localize("全部 UID")).Radio(g.UID == "").OnClick(func() {
						s.Dispatch(state.Event{Kind: state.GallerySetUID, Gallery: state.GalleryPayload{UID: ""}})
					})
					for _, u := range s.gallery.uids {
						u := u
						m.Item("UID " + u).Radio(g.UID == u).OnClick(func() {
							s.Dispatch(state.Event{Kind: state.GallerySetUID, Gallery: state.GalleryPayload{UID: u}})
						})
					}
					if s.gallery.hasUnknownUID {
						m.Item(Localize("未知归属（已保存 / 自定义）")).Radio(g.UID == state.GalleryUIDUnknown).OnClick(func() {
							s.Dispatch(state.Event{Kind: state.GallerySetUID, Gallery: state.GalleryPayload{UID: state.GalleryUIDUnknown}})
						})
					}
				})

				sortLabel := Localize("最新 ▾")
				switch g.Sort {
				case state.GallerySortOldest:
					sortLabel = Localize("最早 ▾")
				case state.GallerySortLargest:
					sortLabel = Localize("最大 ▾")
				}
				filterPill("gallery-sort", sortLabel, Localize("排序方式")).Menu(func(m *ui.Menu) {
					m.Item(Localize("按时间从新到旧")).Radio(g.Sort == state.GallerySortNewest).OnClick(func() {
						s.Dispatch(state.Event{Kind: state.GallerySetSort, Gallery: state.GalleryPayload{Sort: state.GallerySortNewest}})
					})
					m.Item(Localize("按时间从旧到新")).Radio(g.Sort == state.GallerySortOldest).OnClick(func() {
						s.Dispatch(state.Event{Kind: state.GallerySetSort, Gallery: state.GalleryPayload{Sort: state.GallerySortOldest}})
					})
					m.Item(Localize("按文件大小降序")).Radio(g.Sort == state.GallerySortLargest).OnClick(func() {
						s.Dispatch(state.Event{Kind: state.GallerySetSort, Gallery: state.GalleryPayload{Sort: state.GallerySortLargest}})
					})
				})
			})
		}

		// Active removable filter chips.
		chip := func(key, text string, onClear func()) {
			ui.ButtonBase().Style(s.buttonMotion()).Key(key).Label(Localize("清除筛选 ")+text).
				Style(style.Height(24), style.Padding(0, 8), style.Radius(12), style.Gap(4), style.Justify(style.Center), style.Background(toneText.Alpha(.18)), style.TextColor(paper)).
				Children(func() {
					ui.Text(text).Style(style.FontSize(11), style.FontWeight(600), style.SingleLine(true))
					ui.Text("×").Style(style.FontSize(12), style.TextColor(toneText))
				}).OnClick(onClear)
		}
		if g.AlbumID > 0 {
			if name := s.galleryAlbumName(g.AlbumID); name != "" {
				chip("gallery-chip-album", Localize("相册:")+truncateRunes(name, 6), func() {
					s.Dispatch(state.Event{Kind: state.GallerySetAlbum, Gallery: state.GalleryPayload{AlbumID: 0}})
				})
			}
		}
		if g.Tag != "" {
			chip("gallery-chip-tag", "#"+truncateRunes(g.Tag, 6), func() {
				s.Dispatch(state.Event{Kind: state.GallerySetTag, Gallery: state.GalleryPayload{Tag: ""}})
			})
		}
		if g.UID != "" {
			uText := "UID:" + shortUID(g.UID)
			if g.UID == state.GalleryUIDUnknown {
				uText = Localize("未知UID")
			}
			chip("gallery-chip-uid", uText, func() {
				s.Dispatch(state.Event{Kind: state.GallerySetUID, Gallery: state.GalleryPayload{UID: ""}})
			})
		}
	})
}

func (s *Shell) galleryEmptyCard(top float32, title, body string, failed bool) {
	if failed && body == "" {
		body = Localize("读取相册数据库或目录时发生错误，请检查目录权限后重试。")
	}
	g := s.Model.Gallery
	hasFilters := g.Scope != state.GalleryScopeAll || g.AlbumID > 0 || g.Tag != "" || g.UID != "" || g.Search != ""

	ui.Column().Key("gallery-empty").Style(style.Position(style.Absolute), style.Left(galleryInset), style.Right(galleryInset), style.Top(top), style.Padding(wishEmptyPadding), style.Gap(16), style.Radius(wishCardRadius), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 26, Spread: -4, Color: style.RGBA(0, 0, 0, .20)})).Style(style.Background(albumBase)).Children(func() {
		ui.Text(title).Style(style.FontSize(22), style.FontWeight(600))
		ui.Text(body).Style(style.FontSize(14), style.TextColor(muted), style.LineHeight(1.6))
		ui.Row().Style(style.Gap(10)).Children(func() {
			if failed {
				s.accentButton("gallery-empty-retry", Localize("重试扫描")).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.GalleryRefresh})
				})
			} else if g.TotalCount > 0 && hasFilters {
				s.accentButton("gallery-empty-reset-filters", Localize("清空筛选条件")).OnClick(func() {
					s.gallery.searchInput = ""
					s.syncFormSignals()
					s.Dispatch(state.Event{Kind: state.GallerySetScope, Gallery: state.GalleryPayload{Scope: state.GalleryScopeAll}})
					s.Dispatch(state.Event{Kind: state.GallerySetAlbum, Gallery: state.GalleryPayload{AlbumID: 0}})
					s.Dispatch(state.Event{Kind: state.GallerySetTag, Gallery: state.GalleryPayload{Tag: ""}})
					s.Dispatch(state.Event{Kind: state.GallerySetUID, Gallery: state.GalleryPayload{UID: ""}})
					s.Dispatch(state.Event{Kind: state.GallerySetSearch, Gallery: state.GalleryPayload{Search: ""}})
				})
			} else if g.Phase != state.GalleryScanning {
				s.accentButton("gallery-empty-scan", Localize("立即扫描")).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.GalleryRefresh})
				})
				if s.PickGalleryDirectory != nil {
					s.quietButton("gallery-empty-add", Localize("添加自定义文件夹"), g.Busy).OnClick(func() {
						s.Dispatch(state.Event{Kind: state.GalleryAddCustomSource})
					})
				}
				s.quietButton("gallery-empty-settings", Localize("相册设置"), false).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.GalleryOpenSettings})
				})
			}
		})
	})
}

func (s *Shell) filmIndex() int {
	id := s.galleryShortcutTargetID()
	for i, a := range s.gallery.assets {
		if a.ID == id {
			return i
		}
	}
	return 0
}

func (s *Shell) focusFilm(i int) {
	if i < 0 || i >= len(s.gallery.assets) {
		return
	}
	s.Dispatch(state.Event{Kind: state.GallerySelectionChanged, Gallery: state.GalleryPayload{
		FocusedID: s.gallery.assets[i].ID, SelectedCount: s.Model.Gallery.SelectedCnt,
	}})
}

func (s *Shell) galleryFilmMount(opaque bool) {
	sig := s.ensureSignals()
	c := ui.Current()
	ui.Dynamic(func() {
		_ = sig.gallery.Get()
		_ = sig.tone.Get()
		assets := s.gallery.assets
		if len(assets) == 0 {
			return
		}
		sz := c.Size().Get()
		top := galleryGridTop
		if s.Model.Gallery.Notice != "" {
			top = galleryGridTopNotice
		}
		bottom := galleryBottomInset + galleryStatusBarHeight + 12
		inset := galleryInset
		if s.stationTheme() {
			inset = stationInset
			top += 14
		}
		width := sz.Width - railWidth - 2*inset
		height := max(80, sz.Height-top-bottom-116)
		idx := s.filmIndex()
		count := min(len(assets), max(1, int(width-180)/112))
		first := min(max(0, idx-count/2), len(assets)-count)
		tone := s.toneText()
		ui.Column().Key("film-strip").Role(ui.RoleGroup).Label(Localize("相册底片")).Style(style.Position(style.Absolute), style.Left(inset), style.Right(inset), style.Top(top), style.Bottom(bottom), style.Gap(12)).Children(func() {
			asset := assets[idx]
			infoWidth := min(float32(304), width*.29)
			ui.Row().Style(style.Width(style.Fill), style.Height(height), style.Gap(28)).Children(func() {
				s.galleryTileMount(asset.ID, width-infoWidth-28, height-galleryTileFooterHeight, height, opaque)
				ui.Column().Role(ui.RoleGroup).Label(Localize("底片信息")).Style(style.Width(infoWidth), style.Height(style.Fill), style.Padding(8, 4), style.Gap(10)).Children(func() {
					mono(fmt.Sprintf("%02d  /  %02d", idx+1, len(assets)), 18).Style(style.TextColor(tone))
					ui.Text(asset.FileName).Style(style.FontWeight(700), style.FontSize(23), style.SingleLine(true), style.MinWidth(0)).Tooltip(asset.FileName)
					if !asset.DisplayTime.IsZero() {
						mono(asset.DisplayTime.Local().Format("2006.01.02   15:04"), 13).Style(style.TextColor(muted))
					}
					if asset.Width > 0 && asset.Height > 0 {
						mono(fmt.Sprintf("%d × %d", asset.Width, asset.Height), 14)
					}
					hairlineRule()
					ui.Box().Style(style.Grow(1))
					fav := Localize("收藏底片")
					if asset.Favorited {
						fav = Localize("取消收藏底片")
					}
					payload := state.GalleryPayload{AssetID: asset.ID}
					s.quietButton("film-favorite", fav, s.Model.Gallery.Busy).OnClick(func() {
						s.Dispatch(state.Event{Kind: state.GalleryToggleFavorite, Enabled: !asset.Favorited, Gallery: payload})
					})
					if !asset.IsVideo() {
						s.quietButton("film-background", Localize("设为背景"), s.Model.Gallery.Busy || !asset.Available || asset.Invalid).OnClick(func() { s.Dispatch(state.Event{Kind: state.GallerySetAsBackground, Gallery: payload}) })
					}
					s.quietButton("film-open", Localize("打开查看器"), false).OnClick(func() { s.Dispatch(state.Event{Kind: state.GalleryOpenViewer, Gallery: payload}) })
				})
			})
			ui.Row().Style(style.Width(style.Fill), style.Height(100), style.Background(ink), style.Gap(8), style.Align(style.Center), style.Justify(style.Center)).Draw(func(p *ui.Painter, r ui.Rect) {
				for x := r.X + 6; x < r.X+r.W-8; x += 14 {
					for _, y := range []float32{r.Y + 4, r.Y + r.H - 8} {
						p.Fill(ui.Rect{X: x, Y: y, W: 8, H: 4}, muted.Alpha(.45), 1)
					}
				}
			}).Children(func() {
				s.iconButton("film-prev", Localize("上一张底片"), "\uE76B", 32, func() { s.focusFilm(idx - 1) })
				for i := first; i < first+count; i++ {
					a := assets[i]
					edge := muted.Alpha(.18)
					if i == idx {
						edge = tone
					}
					ui.ButtonBase().Style(s.buttonMotion()).Key(fmt.Sprintf("film-%d", a.ID)).Label(fmt.Sprintf(Localize("底片 %d %s"), i+1, a.FileName)).Style(style.Width(104), style.Height(70), style.BorderWidth(2), style.BorderColor(edge), style.Radius(8), style.Overflow(style.Clip), style.Justify(style.Center), style.Align(style.Center), style.Hover(style.BorderColor(tone))).Children(func() {
						if bmp := s.galleryThumb(a, galleryThumbEdge(s.gallery.dpiScale)); bmp != nil {
							ui.Image(bmp).Fit(ui.Contain).Style(style.Width(style.Fill), style.Height(style.Fill)).PassThrough(true)
						} else {
							mono(fmt.Sprintf("%02d", i+1), 13).Style(style.TextColor(paper))
						}
					}).OnClick(func() { s.focusFilm(i) })
				}
				s.iconButton("film-next", Localize("下一张底片"), "\uE76C", 32, func() { s.focusFilm(idx + 1) })
				mono(fmt.Sprintf("%d / %d", idx+1, len(assets)), 12).Style(style.TextColor(tone))
			})
		})
	})
}

func (s *Shell) galleryVirtualGridMount(opaque bool) {
	c := ui.Current()
	sig := s.ensureSignals()
	gridBottom := galleryBottomInset + galleryStatusBarHeight + 12

	listItems := func() []galleryListItem {
		_ = sig.gallery.Get()
		sz := c.Size().Get()
		surfaceW := max(sz.Width-railWidth, 480)
		available := max(surfaceW-2*galleryInset, 420)
		cols := int((available + galleryTileGap) / (galleryTileMinWidth + galleryTileGap))
		if cols < 2 {
			cols = 2
		}
		if cols > 6 {
			cols = 6
		}
		tileW := (available - float32(cols-1)*galleryTileGap) / float32(cols)
		imgH := tileW * 9 / 16
		tileH := imgH + galleryTileFooterHeight

		rows := s.galleryDateRows(cols, s.WishLocation)
		out := make([]galleryListItem, len(rows))
		for i, r := range rows {
			item := galleryListItem{
				kind:  r.kind,
				date:  r.date,
				count: r.count,
				cols:  cols,
				tileW: tileW,
				imgH:  imgH,
				tileH: tileH,
			}
			if r.kind == galleryRowHeader {
				item.key = fmt.Sprintf("date:%d:%s", i, r.date)
			} else {
				ids := make([]int64, 0, len(r.items))
				for _, idx := range r.items {
					if idx >= 0 && idx < len(s.gallery.assets) {
						ids = append(ids, s.gallery.assets[idx].ID)
					}
				}
				item.assetIDs = ids
				if len(ids) > 0 {
					item.key = fmt.Sprintf("row:%d:%d:%d", cols, int(math.Round(float64(tileW))), ids[0])
				} else {
					item.key = fmt.Sprintf("row:%d:%d", cols, i)
				}
			}
			out[i] = item
		}
		return out
	}

	ui.List(
		listItems,
		func(item galleryListItem) string { return item.key },
		func(row galleryListItem, _ ui.ListRow) {
			if row.kind == galleryRowHeader {
				ui.Row().Key("gallery-hdr-"+row.key).Style(
					style.Width(style.Fill), style.Height(galleryDateHeaderHeight),
					style.Padding(0, 2),
					style.Align(style.Center), style.Gap(10),
				).Children(func() {
					ui.Text(row.date).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(paper), style.SingleLine(true))
					mono(fmt.Sprintf(Localize("%d 项"), row.count), 11.5).Style(style.TextColor(muted))
					ui.Box().Style(style.Grow(1), style.Height(1), style.Background(style.RGBA(255, 255, 255, .08)))
				})
				return
			}
			ui.Row().Style(
				style.Width(style.Fill),
				style.Height(row.tileH+galleryTileGap),
				style.Padding(0, 0, galleryTileGap, 0),
				style.Gap(galleryTileGap),
				style.Align(style.Start),
			).Children(func() {
				for col := 0; col < row.cols; col++ {
					if col < len(row.assetIDs) {
						s.galleryTileMount(row.assetIDs[col], row.tileW, row.imgH, row.tileH, opaque)
					} else {
						ui.Box().Style(style.Width(row.tileW), style.Height(row.tileH))
					}
				}
			})
		},
	).Header(func(r galleryListItem) bool {
		return r.kind == galleryRowHeader
	}).Overscan(2).
		Style(
			style.Position(style.Absolute),
			style.Left(galleryInset), style.Right(galleryInset),
			style.Top(func() style.Length {
				_ = sig.gallery.Get()
				if s.Model.Gallery.Notice != "" {
					return style.Px(galleryGridTopNotice)
				}
				return style.Px(galleryGridTop)
			}),
			style.Bottom(gridBottom),
		).
		Label(Localize("摄影作品网格")).
		Key("gallery-grid").
		Scrollbars(true)
}

func (s *Shell) galleryTileMount(assetID int64, w, imgH, totalH float32, opaque bool) {
	sig := s.ensureSignals()
	ui.Box().Key(fmt.Sprintf("gallery-tile-wrap-%d", assetID)).
		Style(style.Width(w), style.Height(totalH), style.Radius(galleryTileRadius), style.Overflow(style.Clip)).
		Children(func() {
			ui.Dynamic(func() {
				_ = sig.gallery.Get()
				_ = sig.tone.Get()
				asset, ok := s.galleryAssetByID(assetID)
				if !ok {
					return
				}
				thumbEdge := galleryThumbEdge(s.gallery.dpiScale)
				if s.Model.Gallery.ViewMode == state.GalleryViewFilm {
					thumbEdge = galleryThumbEdgeL2
				}
				s.galleryTile(asset, imgH, thumbEdge, opaque, s.toneText())
			})
		})
}

func (s *Shell) galleryTile(asset GalleryAsset, imgH float32, thumbEdge int, opaque bool, tone style.Color) {
	selected := s.gallery.selected[asset.ID]
	focused := s.Model.Gallery.FocusedID == asset.ID
	label := galleryAssetAccessibleLabel(asset)

	cardBg := style.RGBA(20, 22, 29, .86)
	if opaque {
		cardBg = s.theme.Surface
	}
	tileAttrs := []style.Attr{
		style.Width(style.Fill), style.Height(style.Fill),
		style.Radius(galleryTileRadius), style.Overflow(style.Clip),
		style.TextColor(paper), style.Background(cardBg),
	}
	if selected {
		tileAttrs = append(tileAttrs, style.BorderWidth(2), style.BorderColor(tone))
	} else if focused {
		tileAttrs = append(tileAttrs, style.BorderWidth(1.5), style.BorderColor(tone.Alpha(.78)))
	} else {
		tileAttrs = append(tileAttrs,
			style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .09)),
			style.Hover(style.BorderWidth(1.5), style.BorderColor(tone.Alpha(.78))),
			style.FocusVisible(style.BorderWidth(1.5), style.BorderColor(tone.Alpha(.78))),
		)
	}

	tile := ui.ButtonBase().Key(fmt.Sprintf("gallery-tile-%d", asset.ID)).
		Label(label).Tooltip(label).Style(tileAttrs...)

	tile.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			stageBg := style.RGBA(10, 11, 15, .95)
			ui.Box().Style(style.Width(style.Fill), style.Height(imgH), style.Background(stageBg), style.Overflow(style.Clip)).Children(func() {
				bmp := s.galleryThumb(asset, thumbEdge)
				if bmp != nil {
					ui.Image(bmp).
						Fit(ui.Contain).Key(fmt.Sprintf("gallery-img-%d", asset.ID)).
						Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0)).Label(asset.FileName).PassThrough(true)
				} else if asset.IsVideo() && asset.Available && !asset.Invalid {
					ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Justify(style.Center), style.Align(style.Center), style.Gap(6)).PassThrough(true).Children(func() {
						ui.Box().Style(style.TextColor(tone.Alpha(.85))).Children(func() { glyph("\uE714", 24) })
						sub := Localize("MP4 录像")
						if asset.VideoCodec != "" {
							sub = asset.VideoCodec + Localize(" 录像")
						}
						ui.Text(sub).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
					})
				} else {
					placeholder := Localize("加载中…")
					if asset.Invalid {
						placeholder = Localize("媒体已损坏")
					} else if !asset.Available {
						placeholder = Localize("源文件不存在")
					}
					ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Justify(style.Center), style.Align(style.Center)).PassThrough(true).Children(func() {
						ui.Text(placeholder).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
					})
				}

				badgeText, badgeBg, badgeFg := galleryStatusBadge(asset, tone, opaque, s.wishWarningColor())
				if badgeText != "" {
					ui.Row().Style(style.Position(style.Absolute), style.Left(8), style.Top(8), style.Height(20), style.Padding(0, 7), style.Radius(6), style.Align(style.Center), style.Background(badgeBg)).PassThrough(true).Children(func() {
						ui.Text(badgeText).Style(style.FontSize(10), style.FontWeight(600), style.TextColor(badgeFg), style.SingleLine(true))
					})
				}

				if len(asset.Tags) > 0 {
					tagTxt := "#" + truncateRunes(asset.Tags[0], 6)
					if len(asset.Tags) > 1 {
						tagTxt += fmt.Sprintf(" +%d", len(asset.Tags)-1)
					}
					ui.Row().Style(style.Position(style.Absolute), style.Left(8), style.Bottom(8), style.Height(20), style.Padding(0, 7), style.Radius(6), style.Align(style.Center), style.Background(style.RGBA(12, 14, 20, .82))).PassThrough(true).Children(func() {
						ui.Text(tagTxt).Style(style.FontSize(10), style.FontWeight(600), style.TextColor(paper), style.SingleLine(true))
					})
				}

				if asset.IsVideo() {
					durText := Localize("视频")
					if asset.DurationMS > 0 {
						durText = formatGalleryDuration(asset.DurationMS)
					}
					ui.Row().Style(style.Position(style.Absolute), style.Right(8), style.Bottom(8), style.Height(20), style.Padding(0, 7), style.Radius(6), style.Gap(4), style.Align(style.Center), style.Background(style.RGBA(10, 11, 15, .86))).PassThrough(true).Children(func() {
						ui.Box().Style(style.TextColor(tone)).Children(func() { glyph("\uE768", 9) })
						mono(durText, 10).Style(style.TextColor(paper))
					})
				}

				if s.Model.Gallery.SelectMode {
					checkBg := style.RGBA(12, 13, 16, .72)
					checkBorder := style.RGBA(255, 255, 255, .45)
					if selected {
						checkBg = tone
						checkBorder = tone
					}
					ui.Row().Style(style.Position(style.Absolute), style.Right(8), style.Top(8), style.Width(22), style.Height(22), style.Radius(11), style.Justify(style.Center), style.Align(style.Center), style.Background(checkBg), style.BorderWidth(1.5), style.BorderColor(checkBorder)).PassThrough(true).Children(func() {
						if selected {
							ui.Box().Style(style.TextColor(ink)).Children(func() { glyph("\uE73E", 12) })
						}
					})
				}
			})

			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.RGBA(255, 255, 255, .07))).PassThrough(true)

			ui.Row().Style(style.Width(style.Fill), style.Height(galleryTileFooterHeight-1), style.Padding(0, 10), style.Align(style.Center), style.Gap(6)).PassThrough(true).Children(func() {
				name := asset.FileName
				if name == "" {
					name = Localize("未命名作品")
				}
				ui.Text(name).Style(style.FontSize(12), style.TextColor(paper), style.SingleLine(true), style.Grow(1), style.Shrink(1))
				if asset.Width > 0 && asset.Height > 0 {
					mono(fmt.Sprintf("%dx%d", asset.Width, asset.Height), 10).Style(style.TextColor(muted))
				}
			})
		})
	}).OnClick(func() {
		if s.Model.Gallery.SelectMode {
			s.toggleGallerySelect(asset.ID)
			return
		}
		s.gallery.viewer.reset(asset.ID)
		s.Dispatch(state.Event{Kind: state.GalleryOpenViewer, Gallery: state.GalleryPayload{AssetID: asset.ID}})
	}).ContextMenu(func(m *ui.Menu) {
		s.galleryAssetContextMenu(m, asset)
	})

	if !s.Model.Gallery.SelectMode && !asset.Invalid {
		favLabel := Localize("收藏 ") + asset.FileName
		iconKey := "\uEB51"
		iconColor := paper.Alpha(.80)
		btnBg := style.RGBA(12, 14, 20, .62)
		if asset.Favorited {
			favLabel = Localize("取消收藏 ") + asset.FileName
			iconKey = "\uEB52"
			iconColor = tone
			btnBg = style.RGBA(12, 14, 20, .82)
		}
		ui.ButtonBase().Style(s.buttonMotion()).Key(fmt.Sprintf("gallery-fav-%d", asset.ID)).
			Label(favLabel).Tooltip(favLabel).
			Style(
				style.Position(style.Absolute), style.Right(8), style.Top(8),
				style.Width(26), style.Height(26), style.Radius(13),
				style.Justify(style.Center),
				style.Background(btnBg), style.TextColor(iconColor),
				style.Hover(style.BorderWidth(1), style.BorderColor(tone), style.Background(style.RGBA(12, 14, 20, .90))),
				style.FocusVisible(style.BorderWidth(1), style.BorderColor(tone), style.Background(style.RGBA(12, 14, 20, .90))),
			).
			Children(func() { glyph(iconKey, 13) }).
			OnClick(func() {
				s.Dispatch(state.Event{Kind: state.GalleryToggleFavorite, Enabled: !asset.Favorited, Gallery: state.GalleryPayload{AssetID: asset.ID}})
			})
	}
}

func (s *Shell) galleryStatusBar(g state.GalleryState, tone style.Color, surfaceW, surfaceH float32, showCanvasControls bool) {
	statusText := Localize("空闲")
	dot := muted
	switch {
	case g.Phase == state.GalleryScanning:
		statusText = Localize("正在扫描…")
		dot = tone
	case g.Watching:
		statusText = Localize("实时监听中")
		dot = wishPityGreen
	}
	summary := fmt.Sprintf(Localize("共 %d 项（%d 照片 · %d 视频）· 已归档 %d 项 (%s)"),
		g.TotalCount, g.PhotoCount, g.VideoCount, g.ArchivedCount, formatGalleryBytes(g.ArchiveBytes))
	if g.ArchiveFreeBytes > 0 {
		summary += fmt.Sprintf(Localize(" · 剩余 %s"), formatGalleryBytes(g.ArchiveFreeBytes))
	}
	if g.MissingCount > 0 {
		summary += fmt.Sprintf(Localize(" · 缺失 %d"), g.MissingCount)
	}
	if g.InvalidCount > 0 {
		summary += fmt.Sprintf(Localize(" · 损坏 %d"), g.InvalidCount)
	}

	ui.Row().Key("gallery-status-bar").Style(style.Position(style.Absolute), style.Left(galleryInset), style.Right(galleryInset), style.Bottom(galleryBottomInset), style.Height(galleryStatusBarHeight), style.Align(style.Center), style.Gap(10)).PassThrough(true).Children(func() {
		// 左侧状态栏。
		ui.Row().Style(style.Height(galleryStatusBarHeight), style.Padding(0, 14), style.Radius(galleryStatusBarHeight/2), style.Align(style.Center), style.Gap(8), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 28, Spread: -2, Color: style.RGBA(0, 0, 0, .34)})).Style(style.Background(albumBase)).
			Children(func() {
				ui.Box().Style(style.Width(6.5), style.Height(6.5), style.Radius(3.25), style.Background(dot), style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 8, Spread: 0, Color: dot.Alpha(.80)}))
				ui.Text(statusText).Style(style.FontSize(12), style.FontWeight(500), style.TextColor(paper), style.SingleLine(true))
				ui.Text("·").Style(style.FontSize(12), style.TextColor(muted))
				ui.Text(summary).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true)).Tooltip(summary)
				if s.OpenFolder != nil && (g.EffectiveArchive != "" || len(s.gallery.sources) > 0) {
					ui.ButtonBase().Style(s.buttonMotion()).Key("gallery-open-folder").Label(Localize("打开文件夹")).Tooltip(Localize("打开归档目录")).
						Style(
							style.Height(22), style.Padding(0, 6), style.Radius(11), style.Gap(4),
							style.Justify(style.Center), style.TextColor(muted),
							style.Hover(style.Background(style.RGBA(255, 255, 255, .12)), style.TextColor(paper)),
							style.FocusVisible(style.Background(style.RGBA(255, 255, 255, .12)), style.TextColor(paper)),
						).
						Children(func() {
							glyph("\uE8B7", 12)
						}).
						OnClick(func() {
							target := g.EffectiveArchive
							if target == "" && len(s.gallery.sources) > 0 {
								target = s.gallery.sources[0].RootPath
							}
							s.Dispatch(state.Event{Kind: state.GalleryOpenFolder, Path: target})
						})
				}
			})

		ui.Box().Style(style.Grow(1)).PassThrough(true)

		// 画布或时间线的快捷操作。
		if showCanvasControls {
			quilt := s.gallery.canvas.ensureQuilt(s.gallery.assets, s.gallery.rowsRev)
			zoomPct := int(math.Round(float64(max(s.gallery.canvas.zoom, 0.1) * 100)))
			ui.Row().Key("gallery-canvas-hud").Style(style.Height(galleryStatusBarHeight), style.Padding(0, 8), style.Radius(galleryStatusBarHeight/2), style.Align(style.Center), style.Gap(2), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 28, Spread: -2, Color: style.RGBA(0, 0, 0, .34)})).Style(style.Background(albumBase)).
				Children(func() {
					ui.Text(Localize("左键拖拽 · Ctrl+滚轮缩放")).Style(style.FontSize(11), style.TextColor(muted), style.Padding(0, 8, 0, 6), style.SingleLine(true))
					zoomBtn := func(key, label, text string, onClick func()) {
						ui.ButtonBase().Style(s.buttonMotion()).Key(key).Label(label).Tooltip(label).
							Style(
								style.Height(24), style.Padding(0, 7), style.Radius(12),
								style.Justify(style.Center), style.TextColor(paper),
								style.Hover(style.Background(style.RGBA(255, 255, 255, .12))),
								style.FocusVisible(style.Background(style.RGBA(255, 255, 255, .12))),
							).
							Children(func() { mono(text, 11) }).
							OnClick(onClick)
					}
					zoomBtn("gallery-canvas-zoom-out", Localize("缩小画廊"), "−", func() {
						s.adjustGalleryCanvasZoom(quilt, surfaceW, surfaceH, 1/1.15, surfaceW/2, surfaceH/2)
						s.markDirty(dirtyGalleryCanvas | dirtyGallery)
					})
					ui.ButtonBase().Style(s.buttonMotion()).Key("gallery-canvas-reset").Label(Localize("重置画廊视角")).Tooltip(Localize("重置视角与缩放 (0)")).
						Style(
							style.Height(24), style.Padding(0, 8), style.Radius(12), style.Gap(5),
							style.Justify(style.Center), style.TextColor(paper),
							style.Hover(style.Background(style.RGBA(255, 255, 255, .12))),
							style.FocusVisible(style.Background(style.RGBA(255, 255, 255, .12))),
						).
						Children(func() {
							ui.Box().Style(style.TextColor(muted)).Children(func() { glyph("\uE72A", 11) })
							mono(fmt.Sprintf("%d%%", zoomPct), 11)
						}).
						OnClick(func() {
							s.gallery.canvas.recenter(quilt, surfaceW, surfaceH)
							s.markDirty(dirtyGalleryCanvas | dirtyGallery)
						})
					zoomBtn("gallery-canvas-zoom-in", Localize("放大画廊"), "+", func() {
						s.adjustGalleryCanvasZoom(quilt, surfaceW, surfaceH, 1.15, surfaceW/2, surfaceH/2)
						s.markDirty(dirtyGalleryCanvas | dirtyGallery)
					})
				})
		} else {
			ui.Row().Style(style.Height(galleryStatusBarHeight), style.Padding(0, 14), style.Radius(galleryStatusBarHeight/2), style.Align(style.Center), style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 30, Spread: -2, Color: style.RGBA(0, 0, 0, .34)})).Style(style.Background(albumBase)).
				Children(func() {
					ui.Text(Localize("Space 预览 · Ctrl+A 全选 · Ctrl+S 导出")).Style(style.FontSize(11), style.TextColor(muted), style.SingleLine(true))
				})
		}
	})
}

func galleryStatusBadge(a GalleryAsset, tone style.Color, opaque bool, warn style.Color) (text string, bg, fg style.Color) {
	if a.Invalid {
		return Localize("已损坏"), style.RGBA(40, 18, 22, .90), warn
	}
	if !a.Available {
		return Localize("源文件不存在"), style.RGBA(40, 26, 16, .90), warn
	}
	if a.HasArchived {
		if opaque {
			return Localize("已归档"), tone, ink
		}
		return Localize("已归档"), tone.Alpha(.88), ink
	}
	if a.HasExported || a.HasCustom {
		return Localize("已保存"), style.RGBA(14, 16, 22, .84), paper
	}
	if a.HasCached {
		return Localize("游戏缓存"), style.RGBA(14, 16, 22, .84), muted
	}
	return "", style.Transparent, paper
}

func galleryAssetAccessibleLabel(a GalleryAsset) string {
	parts := []string{a.FileName}
	if a.IsVideo() {
		if a.DurationMS > 0 {
			parts = append(parts, Localize("视频 ")+formatGalleryDuration(a.DurationMS))
		} else {
			parts = append(parts, Localize("视频"))
		}
	}
	if a.Width > 0 && a.Height > 0 {
		parts = append(parts, fmt.Sprintf("%d×%d", a.Width, a.Height))
	}
	if a.Favorited {
		parts = append(parts, Localize("已收藏"))
	}
	var tags []string
	if a.Invalid {
		tags = append(tags, Localize("已损坏"))
	} else if !a.Available {
		tags = append(tags, Localize("源文件不存在"))
	} else {
		if a.HasArchived {
			tags = append(tags, Localize("已归档"))
		}
		if a.HasCached {
			tags = append(tags, Localize("游戏缓存"))
		}
		if a.HasExported || a.HasCustom {
			tags = append(tags, Localize("已保存"))
		}
	}
	if len(tags) > 0 {
		parts = append(parts, strings.Join(tags, "、"))
	}
	return strings.Join(parts, "，")
}

func shortUID(uid string) string {
	if len(uid) <= 8 {
		return uid
	}
	return "…" + uid[len(uid)-6:]
}

func truncateRunes(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "…"
}

func formatGalleryDuration(ms int64) string {
	if ms <= 0 {
		return "00:00"
	}
	totalSec := (ms + 500) / 1000
	h := totalSec / 3600
	m := (totalSec % 3600) / 60
	sec := totalSec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%02d:%02d", m, sec)
}

func formatGalleryBytes(n int64) string {
	if n <= 0 {
		return "0 B"
	}
	const (
		kib = 1024
		mib = 1024 * kib
		gib = 1024 * mib
	)
	switch {
	case n >= gib:
		return fmt.Sprintf("%.2f GB", float64(n)/float64(gib))
	case n >= mib:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(mib))
	case n >= kib:
		return fmt.Sprintf("%.1f KB", float64(n)/float64(kib))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
