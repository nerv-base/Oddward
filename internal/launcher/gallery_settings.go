// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

const (
	gallerySettingsTabArchive = 0
	gallerySettingsTabSources = 1
	gallerySettingsTabCache   = 2
)

func (s *Shell) gallerySettingsOverlayMount() {
	c := ui.Current()
	sig := s.ensureSignals()
	type settingsKey struct {
		open   bool
		opaque bool
	}
	ui.DynamicOn(func() settingsKey {
		_ = sig.gallery.Get()
		prefs := c.Preferences()
		return settingsKey{
			open:   s.Model.Gallery.SettingsOpen,
			opaque: prefs.HighContrast || prefs.ReduceTransparency,
		}
	}, func(k settingsKey) {
		if !k.open {
			s.gallery.settingsTab = gallerySettingsTabArchive
			return
		}
		s.gallerySettingsOverlay(k.opaque)
	})
}

// gallerySettingsOverlay renders the centered frosted-glass settings modal
// aligned directly with Oddward's native launcherSettingsPage hierarchy:
// open two-column typography separated by simple 1px hairlines, without nested
// card borders, vertical callout bars or decorative badge clutter.
func (s *Shell) gallerySettingsOverlay(opaque bool) {
	c := ui.Current()
	sig := s.ensureSignals()
	shade := style.RGBA(6, 7, 10, .48)
	tint := style.RGBA(18, 19, 24, .84)
	if opaque {
		shade = ink
		tint = s.theme.Surface
	}
	closeSettings := func() {
		s.Dispatch(state.Event{Kind: state.GalleryCloseSettings})
	}

	ui.Overlay(func() {
		back := ui.Row().Key("gallery-settings-backdrop").Style(
			style.Position(style.Absolute),
			style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			style.Justify(style.Center), style.Align(style.Center),
			style.Padding(24),
			style.Background(shade),
		).Modal()
		back.OverlayShortcut(0, ui.KeyEscape, closeSettings)
		back.Children(func() {
			attrs := []style.Attr{
				style.Width(func() style.Length {
					sz := c.Size().Get()
					return style.Px(min(gallerySettingsDialogWidth, max(sz.Width-64, 540)))
				}),
				style.Height(func() style.Length {
					sz := c.Size().Get()
					return style.Px(min(gallerySettingsDialogHeight, max(sz.Height-64, 400)))
				}),
				style.Padding(24, 28, 20, 28),
				style.Gap(18),
				style.Radius(sheetRadius),
				style.Overflow(style.Clip),
				style.Shadow(style.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: 0, Color: style.RGBA(0, 0, 0, .52)}),
			}
			if opaque {
				attrs = append(attrs, style.Background(tint), style.BorderWidth(1), style.BorderColor(muted))
			}
			if s.motion() {
				attrs = append(attrs, style.Enter(style.Y(sheetEnterDistance)), ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 200 * time.Millisecond}}))
			}
			panel := ui.Column().Key("gallery-settings-panel").Style(attrs...).
				Role(ui.RoleDialog).Label("相册设置").
				OnPressOutside(closeSettings)
			if !opaque {
				panel.Material(liquidGlass{Tint: style.RGBA(14, 16, 24, .76), OpaqueFill: s.theme.Surface})
			}

			panel.Children(func() {
				if !opaque {
					ui.Box().Style(
						style.Position(style.Absolute),
						style.Left(-140), style.Top(-160),
						style.Width(360), style.Height(320),
						style.Dynamic(func() style.Attr {
							tone := sig.tone.Get()
							return ui.GradientFill(ui.RadialGradient{
								Radius: 180,
								Stops:  []ui.GradientStop{{Color: tone.Alpha(.12), At: 0}, {Color: style.Transparent, At: 1}},
							})
						}),
					).PassThrough(true)
				}

				ui.Dynamic(func() {
					_ = sig.gallery.Get()
					tone := sig.tone.Get()
					g := s.Model.Gallery

					// Open two-column body matching launcherSettingsSections (no inner boxes, no vertical divider).
					ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(28), style.Align(style.Start)).Children(func() {
						// Left navigation column.
						ui.Column().Key("gallery-settings-nav").Style(style.Width(gallerySettingsNavWidth), style.Height(style.Fill), style.NoShrink(true), style.Gap(16)).Children(func() {
							ui.Text("相册设置").Style(style.FontSize(22), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true))

							ui.Column().Key("gallery-settings-tabs").Style(style.Width(style.Fill), style.Gap(4)).
								Role(ui.RoleTabList).Label("相册设置分类").Orientation(ui.Vertical).FocusGroup(ui.Vertical).Children(func() {
								tabs := []struct {
									id         int
									key, label string
									icon       string
								}{
									{gallerySettingsTabArchive, "gallery-set-tab-archive", "归档与备份", "\uE8F1"},
									{gallerySettingsTabSources, "gallery-set-tab-sources", "媒体来源", "\uE8B7"},
									{gallerySettingsTabCache, "gallery-set-tab-cache", "缓存与索引", "\uEDA2"},
								}
								for _, tab := range tabs {
									tab := tab
									selected := s.gallery.settingsTab == tab.id
									tabAttrs := []style.Attr{
										style.Width(style.Fill), style.Height(38),
										style.Padding(0, 12), style.Gap(10), style.Radius(12),
										style.Justify(style.Start), style.Align(style.Center),
									}
									if selected {
										tabAttrs = append(tabAttrs,
											style.Background(style.RGBA(255, 255, 255, .13)),
											style.TextColor(paper),
											style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, .14)),
										)
									} else {
										tabAttrs = append(tabAttrs,
											style.TextColor(muted),
											style.Hover(style.Background(style.RGBA(255, 255, 255, .07)), style.TextColor(paper)),
											style.FocusVisible(style.Background(style.RGBA(255, 255, 255, .07)), style.TextColor(paper)),
										)
									}
									b := ui.ButtonBase().Key(tab.key).Label(tab.label).Role(ui.RoleTab).Checked(selected).Style(tabAttrs...)
									b.Children(func() {
										if selected {
											ui.Box().Style(
												style.Position(style.Absolute),
												style.Left(3), style.Top(11),
												style.Width(2.5), style.Height(16), style.Radius(1.25),
												style.Background(s.toneText()),
											).PassThrough(true)
										}
										glyph(tab.icon, 15)
										ui.Text(tab.label).Style(style.FontSize(14), style.SingleLine(true))
									}).OnClick(func() {
										s.gallery.settingsTab = tab.id
										s.markDirty(dirtyGallery)
									})
								}
							})

							ui.Box().Style(style.Grow(1))

							// Plain typographic storage summary — no nested card border.
							ui.Column().Style(style.Width(style.Fill), style.Padding(0, 6), style.Gap(6)).Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
									ui.Text("已归档").Style(style.FontSize(12), style.TextColor(muted), style.Grow(1))
									mono(formatGalleryBytes(g.ArchiveBytes), 12).Style(style.TextColor(paper))
								})
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
									ui.Text("缩略图").Style(style.FontSize(12), style.TextColor(muted), style.Grow(1))
									mono(formatGalleryBytes(g.ThumbCacheBytes), 12).Style(style.TextColor(paper))
								})
								if g.ArchiveFreeBytes > 0 {
									ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
										ui.Text("磁盘剩余").Style(style.FontSize(12), style.TextColor(muted), style.Grow(1))
										mono(formatGalleryBytes(g.ArchiveFreeBytes), 12).Style(style.TextColor(muted))
									})
								}
							})
						})

						// Right flat scrollable content pane.
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.Gap(12)).Children(func() {
							// Quiet close button aligned to top-right.
							ui.Row().Style(style.Width(style.Fill), style.Height(28), style.Align(style.Center)).Children(func() {
								ui.Box().Style(style.Grow(1))
								iconButton("gallery-settings-close", "关闭相册设置", "\uE8BB", 30, closeSettings)
							})

							ui.ScrollView().Key("gallery-settings-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Scrollbars(true).Children(func() {
								ui.Column().Style(style.Width(style.Fill), style.Padding(0, 4, 8, 0), style.Gap(18)).Children(func() {
									switch s.gallery.settingsTab {
									case gallerySettingsTabSources:
										s.gallerySettingsSourcesTab(g)
									case gallerySettingsTabCache:
										s.gallerySettingsCacheTab(g, tone)
									default:
										s.gallerySettingsArchiveTab(g, tone)
									}
								})
							})
						})
					})
				})

				// Minimal footer strip.
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
					ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Grow(1)).Children(func() {
						mono("ESC", 10).Style(style.Padding(2, 7), style.Radius(5), style.Background(style.RGBA(255, 255, 255, .06)), style.BorderWidth(1), style.BorderColor(hairline), style.TextColor(muted))
						ui.Text("关闭相册设置").Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
					})
					s.gallerySmallButton("gallery-settings-done", "完成", false).Style(style.Padding(0, 18)).OnClick(closeSettings)
				})
			})
		})
	})
}

func (s *Shell) gallerySettingsArchiveTab(g state.GalleryState, tone style.Color) {
	// Section 1: Auto-archive toggle — flat typography matching launcherSettingsPage.
	ui.Column().Key("gallery-sec-auto-archive").Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(36), style.Align(style.Center)).Children(func() {
			caption := ui.Text("自动归档游戏内拍照").Style(style.FontSize(15), style.FontWeight(500), style.TextColor(paper), style.Grow(1))
			s.preferenceSwitchFor("gallery-auto-archive", caption, g.AutoArchive, g.Busy, func(on bool) state.Event {
				return state.Event{Kind: state.GalleryToggleAutoArchive, Enabled: on}
			})
		})
		ui.Text("默认关闭。开启后会将游戏拍照和录像缓存独立复制到归档目录，防止游戏清理缓存导致作品丢失；不提升画质，也不删除源文件。Oddward 关闭期间无法监听新拍摄的媒体。").
			Style(style.FontSize(13), style.TextColor(muted), style.LineHeight(1.6))
	})

	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(hairline))

	// Section 2: Archive directory & photo/video storage breakdown.
	ui.Column().Key("gallery-sec-archive-dir").Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text("归档目录").Style(style.FontSize(15), style.FontWeight(500), style.TextColor(paper), style.Grow(1))
			mono(fmt.Sprintf("%d 项 · %s", g.ArchivedCount, formatGalleryBytes(g.ArchiveBytes)), 12).Style(style.TextColor(muted))
		})
		archivePath := g.EffectiveArchive
		if archivePath == "" {
			archivePath = "默认（系统图片目录\\Oddward\\Gallery）"
		}
		ui.Text(archivePath).Style(style.Font(monoFont), style.FontSize(12), style.TextColor(muted), style.SingleLine(true)).Tooltip(archivePath)

		// Slim 4px proportional breakdown bar without extra container frames.
		total := g.ArchivePhotoBytes + g.ArchiveVideoBytes
		photoPct, videoPct := float32(0), float32(0)
		if total > 0 {
			photoPct = float32(g.ArchivePhotoBytes) / float32(total) * 100
			videoPct = float32(g.ArchiveVideoBytes) / float32(total) * 100
		}
		ui.Row().Style(style.Width(style.Fill), style.Height(4), style.Radius(2), style.Background(style.RGBA(255, 255, 255, .08)), style.Overflow(style.Clip), style.Gap(1)).Children(func() {
			if photoPct > 0 {
				ui.Box().Style(style.Width(style.Percent(max(photoPct, 2))), style.Height(style.Fill), style.Background(tone))
			}
			if videoPct > 0 {
				ui.Box().Style(style.Width(style.Percent(max(videoPct, 2))), style.Height(style.Fill), style.Background(wishWarningCool))
			}
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(tone))
				ui.Textf("照片 %d 张 (%s)", g.ArchivePhotoCount, formatGalleryBytes(g.ArchivePhotoBytes)).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
			})
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(wishWarningCool))
				ui.Textf("视频 %d 段 (%s)", g.ArchiveVideoCount, formatGalleryBytes(g.ArchiveVideoBytes)).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
			})
		})

		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Margin(4, 0, 0, 0), style.Align(style.Center)).Children(func() {
			s.gallerySmallButton("gallery-pick-archive-dir", "更改目录", g.Busy || s.PickGalleryDirectory == nil).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.GalleryPickArchiveDir})
			})
			s.gallerySmallButton("gallery-open-archive-dir", "打开目录", s.OpenFolder == nil || g.EffectiveArchive == "").OnClick(func() {
				s.Dispatch(state.Event{Kind: state.GalleryOpenFolder, Path: g.EffectiveArchive})
			})
			ui.Box().Style(style.Grow(1))
			s.gallerySmallButton("gallery-archive-existing", "归档已有媒体", g.Busy || g.CachedCount == 0).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.GalleryArchiveExisting})
			})
		})
	})
}

func (s *Shell) gallerySettingsSourcesTab(g state.GalleryState) {
	ui.Column().Key("gallery-sec-auto-discover").Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(36), style.Align(style.Center)).Children(func() {
			caption := ui.Text("自动发现游戏缓存").Style(style.FontSize(15), style.FontWeight(500), style.TextColor(paper), style.Grow(1))
			s.preferenceSwitchFor("gallery-auto-discover", caption, g.AutoDiscoverGame, g.Busy, func(on bool) state.Event {
				return state.Event{Kind: state.GalleryToggleAutoDiscover, Enabled: on}
			})
		})
		ui.Text("从已定位的《异环》安装目录只读探测 Selfie 下的 ScreenShots（拍照）与 FFMpeg（录像）目录，绝不修改或删除游戏文件。系统图片与视频目录下的 NevernessToEverness 导出目录也会自动识别。").
			Style(style.FontSize(13), style.TextColor(muted), style.LineHeight(1.6))
	})

	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(hairline))

	ui.Column().Key("gallery-sec-custom-sources").Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text("自定义媒体来源").Style(style.FontSize(15), style.FontWeight(500), style.TextColor(paper), style.Grow(1))
			s.gallerySmallButton("gallery-add-source", "添加文件夹", g.Busy || s.PickGalleryDirectory == nil).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.GalleryAddCustomSource})
			})
		})
		customCount := 0
		for _, src := range s.gallery.sources {
			if src.SourceType != GallerySourceCustom {
				continue
			}
			customCount++
			src := src
			if customCount > 1 {
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.RGBA(255, 255, 255, .06)))
			}
			ui.Row().Key(fmt.Sprintf("gallery-custom-src-%d", src.ID)).Style(style.Width(style.Fill), style.Height(36), style.Align(style.Center), style.Gap(10)).Children(func() {
				ui.Text(src.RootPath).Style(style.Font(monoFont), style.FontSize(12), style.TextColor(paper), style.SingleLine(true), style.Grow(1), style.Shrink(1)).Tooltip(src.RootPath)
				s.gallerySmallButton(fmt.Sprintf("gallery-remove-src-%d", src.ID), "移除", g.Busy).Style(style.Height(28)).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.GalleryRemoveCustomSource, Gallery: state.GalleryPayload{SourceID: src.ID}})
				})
			})
		}
		if customCount == 0 {
			ui.Text("尚未添加自定义文件夹。移除自定义目录仅取消相册索引，不会删除你的本地文件。").
				Style(style.FontSize(13), style.TextColor(muted), style.LineHeight(1.6))
		}
	})
}

func (s *Shell) gallerySettingsCacheTab(g state.GalleryState, tone style.Color) {
	ui.Column().Key("gallery-sec-thumb-cache").Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text("缩略图磁盘缓存").Style(style.FontSize(15), style.FontWeight(500), style.TextColor(paper), style.Grow(1))
			mono(fmt.Sprintf("%s / %d MB", formatGalleryBytes(g.ThumbCacheBytes), g.ThumbCacheMB), 12).Style(style.TextColor(muted))
		})
		budgetBytes := int64(max(g.ThumbCacheMB, 1)) << 20
		ratio := clampFloat32(float32(g.ThumbCacheBytes)/float32(budgetBytes), 0, 1)
		ui.Box().Style(style.Width(style.Fill), style.Height(4), style.Radius(2), style.Background(style.RGBA(255, 255, 255, .08)), style.Overflow(style.Clip)).Children(func() {
			if ratio > 0 {
				ui.Box().Style(style.Width(style.Percent(max(ratio*100, 2))), style.Height(style.Fill), style.Radius(2), style.Background(tone))
			}
		})
		ui.Text("缓存仅保存已解码缩略图以加快浏览加载，超额时自动清理最久未访问条目，绝不影响原始文件与归档副本。").
			Style(style.FontSize(13), style.TextColor(muted), style.LineHeight(1.6))

		ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			for _, mb := range []int{128, 256, 512, 1024} {
				mb := mb
				selected := g.ThumbCacheMB == mb
				btnAttrs := []style.Attr{
					style.Grow(1), style.Height(32), style.Radius(8), style.Justify(style.Center),
				}
				if selected {
					btnAttrs = append(btnAttrs, style.Background(tone.Alpha(.18)), style.TextColor(paper))
				} else {
					btnAttrs = append(btnAttrs,
						style.Background(style.RGBA(255, 255, 255, .04)),
						style.TextColor(muted),
						style.Hover(style.Background(style.RGBA(255, 255, 255, .07)), style.TextColor(paper)),
						style.FocusVisible(style.Background(style.RGBA(255, 255, 255, .07)), style.TextColor(paper)),
					)
				}
				ui.ButtonBase().Key(fmt.Sprintf("gallery-thumb-mb-%d", mb)).Label(fmt.Sprintf("%d MB", mb)).
					Style(btnAttrs...).Disabled(g.Busy).
					Children(func() {
						mono(fmt.Sprintf("%d MB", mb), 12)
					}).OnClick(func() {
					s.Dispatch(state.Event{Kind: state.GallerySetThumbCacheMB, Gallery: state.GalleryPayload{ThumbCacheMB: mb}})
				})
			}
		})
	})

	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(hairline))

	ui.Column().Key("gallery-sec-maintenance").Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
		ui.Text("缓存与索引维护").Style(style.FontSize(15), style.FontWeight(500), style.TextColor(paper))
		ui.Text("重建索引会保留收藏、自定义相册、标签和归档副本；清理失效索引仅移除源文件已消失且未归档的数据库条目，绝不删除本地文件。").
			Style(style.FontSize(13), style.TextColor(muted), style.LineHeight(1.6))
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Margin(2, 0, 0, 0)).Children(func() {
			s.gallerySmallButton("gallery-clear-thumbs", "清理缩略图缓存", g.Busy).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.GalleryClearThumbCache})
			})
			s.gallerySmallButton("gallery-prune-missing", fmt.Sprintf("清理失效索引 (%d)", g.MissingCount), g.Busy || g.MissingCount == 0).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.GalleryPruneMissing})
			})
			s.gallerySmallButton("gallery-rebuild-index", "重新建立索引", g.Busy).OnClick(func() {
				s.Dispatch(state.Event{Kind: state.GalleryRebuildIndex})
			})
		})
	})
}

func (s *Shell) galleryDeleteArchiveConfirmMount() {
	c := ui.Current()
	sig := s.ensureSignals()
	type confirmKey struct {
		id     int64
		opaque bool
	}
	ui.DynamicOn(func() confirmKey {
		_ = sig.gallery.Get()
		prefs := c.Preferences()
		return confirmKey{
			id:     s.Model.Gallery.ConfirmDeleteID,
			opaque: prefs.HighContrast || prefs.ReduceTransparency,
		}
	}, func(k confirmKey) {
		if k.id <= 0 {
			return
		}
		s.galleryDeleteArchiveConfirm(k.opaque)
	})
}

func (s *Shell) galleryDeleteArchiveConfirm(opaque bool) {
	backdrop := ink.Alpha(wishBackdropOpacity)
	if opaque {
		backdrop = ink
	}
	ui.Overlay(func() {
		back := ui.Box().Key("gallery-delete-backdrop").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(backdrop)).Modal()
		back.Children(func() {
			ui.Column().Key("gallery-delete-confirm").Style(
				style.Position(style.Absolute),
				style.Left(style.Percent(50)), style.Top(style.Percent(50)),
				style.X(-wishConfirmWidth/2), style.Y(-wishConfirmOffsetY),
				style.Width(wishConfirmWidth),
				style.Padding(wishConfirmPadding),
				style.Gap(wishSpaceHero),
				style.Radius(sheetRadius),
				style.Overflow(style.Clip),
				style.Shadow(style.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: 0, Color: style.RGBA(0, 0, 0, .52)}),
			).Material(liquidGlass{Tint: style.RGBA(14, 16, 24, .78), OpaqueFill: s.theme.Surface}).
				Role(ui.RoleDialog).Label("删除归档副本").Children(func() {
				ui.Text("删除 Oddward 归档副本").Style(style.FontSize(wishTextDialog), style.FontWeight(700))
				ui.Text("仅删除 Oddward 归档目录中保存的独立副本，绝不会修改或删除游戏目录或系统图片目录中的原始文件。").
					Style(style.FontSize(wishTextHelp), style.TextColor(muted), style.LineHeight(wishBodyLineHeight))
				ui.Row().Style(style.Width(style.Fill), style.Gap(wishSpaceXL)).Children(func() {
					s.wishQuietButton("gallery-delete-cancel", "取消", false).Style(style.Grow(1)).AutoFocus().OnClick(func() {
						s.Dispatch(state.Event{Kind: state.GalleryCancelDeleteArchive})
					})
					s.wishQuietButton("gallery-delete-accept", "删除归档副本", false).Style(style.Grow(1)).OnClick(func() {
						s.Dispatch(state.Event{Kind: state.GalleryConfirmDeleteArchive})
					})
				})
			})
		})
		back.OverlayShortcut(0, ui.KeyEscape, func() {
			s.Dispatch(state.Event{Kind: state.GalleryCancelDeleteArchive})
		})
	})
}
