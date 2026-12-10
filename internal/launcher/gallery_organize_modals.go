// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/launcher/state"
)

func (s *Shell) galleryAlbumModalOverlayMount() {
	c := ui.Current()
	sig := s.ensureSignals()
	type modalKey struct {
		open   bool
		opaque bool
	}
	ui.DynamicOn(func() modalKey {
		_ = sig.gallery.Get()
		prefs := c.Preferences()
		return modalKey{
			open:   s.Model.Gallery.AlbumModalOpen,
			opaque: prefs.HighContrast || prefs.ReduceTransparency,
		}
	}, func(k modalKey) {
		if !k.open {
			s.gallery.renamingAlbumID = 0
			return
		}
		s.galleryAlbumModalOverlay(k.opaque)
	})
}

// galleryAlbumModalOverlay renders the centered flat frosted-glass dialog for
// creating, renaming, deleting and assigning custom albums (zero nested boxes).
func (s *Shell) galleryAlbumModalOverlay(opaque bool) {
	c := ui.Current()
	sig := s.ensureSignals()
	shade := style.RGBA(6, 7, 10, .48)
	tint := style.RGBA(18, 19, 24, .86)
	if opaque {
		shade = ink
		tint = s.theme.Surface
	}
	closeModal := func() {
		s.Dispatch(state.Event{Kind: state.GalleryCloseAlbumModal})
	}
	submitNew := func() {
		s.gallery.albumNameInput = sig.galleryAlbum.Peek()
		name := strings.TrimSpace(s.gallery.albumNameInput)
		if name == "" || s.Model.Gallery.Busy {
			return
		}
		s.Dispatch(state.Event{
			Kind:    state.GalleryCreateAlbum,
			Message: name,
			Gallery: state.GalleryPayload{AssetID: s.Model.Gallery.AlbumModalAssetID},
		})
	}

	ui.Overlay(func() {
		back := ui.Row().Key("gallery-album-backdrop").Style(
			style.Position(style.Absolute),
			style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			style.Justify(style.Center), style.Align(style.Center),
			style.Padding(24),
			style.Background(shade),
		).Modal()
		back.OverlayShortcut(0, ui.KeyEscape, closeModal)
		back.Children(func() {
			attrs := []style.Attr{
				style.Width(func() style.Length {
					sz := c.Size().Get()
					return style.Px(min(galleryOrganizeDialogWidth, max(sz.Width-64, 400)))
				}),
				style.Height(func() style.Length {
					sz := c.Size().Get()
					return style.Px(min(galleryOrganizeDialogHeight, max(sz.Height-64, 340)))
				}),
				style.Padding(22, 24, 18, 24),
				style.Gap(14),
				style.Radius(sheetRadius),
				style.Overflow(style.Clip),
				style.Shadow(style.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: 0, Color: style.RGBA(0, 0, 0, .52)}),
			}
			if opaque {
				attrs = append(attrs, style.Background(tint), style.BorderWidth(1), style.BorderColor(muted))
			}
			if s.motion() {
				attrs = append(attrs, style.Enter(style.Y(sheetEnterDistance)), ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 180 * time.Millisecond}}))
			}
			panel := ui.Column().Key("gallery-album-panel").Style(attrs...).
				Role(ui.RoleDialog).Label("管理自定义相册").
				OnPressOutside(closeModal)
			if !opaque {
				panel.Material(liquidGlass{Tint: style.RGBA(14, 16, 24, .78), OpaqueFill: s.theme.Surface})
			}

			panel.Children(func() {
				ui.Dynamic(func() {
					_ = sig.gallery.Get()
					g := s.Model.Gallery
					targetAsset, hasTarget := GalleryAsset{}, false
					if g.AlbumModalAssetID > 0 {
						targetAsset, hasTarget = s.galleryAssetByID(g.AlbumModalAssetID)
					}
					batchMode := !hasTarget && g.SelectMode && g.SelectedCnt > 0
					title := "自定义相册"
					subtitle := "删除相册仅移除分组，不会删除本地文件。"
					if hasTarget {
						title = "添加到相册"
						subtitle = targetAsset.FileName
					} else if batchMode {
						title = fmt.Sprintf("将已选 %d 项加入相册", g.SelectedCnt)
					}
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12)).Children(func() {
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
							ui.Text(title).Style(style.FontSize(20), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true))
							ui.Text(subtitle).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true)).Tooltip(subtitle)
						})
						iconButton("gallery-album-close", "关闭相册管理", "\uE8BB", 30, closeModal)
					})
				})

				ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.TextInput(sig.galleryAlbum).
						Placeholder("输入新相册名称…").
						OnSubmit(submitNew).
						Key("gallery-album-new-input").
						Label("新相册名称").
						Style(style.Grow(1), style.Height(36), style.Padding(6, 10), style.Radius(8), style.FontSize(13), style.Background(style.RGBA(255, 255, 255, .05)), style.BorderWidth(1), style.BorderColor(hairline), style.TextColor(paper)).
						AutoFocus().
						Disabled(func() bool {
							_ = sig.gallery.Get()
							return s.Model.Gallery.Busy
						}).
						OnChange(func() {
							s.gallery.albumNameInput = sig.galleryAlbum.Peek()
						})
					s.accentButton("gallery-album-create-btn", "新建相册").
						Style(style.Height(36), style.Radius(8), style.Padding(0, 14)).
						Disabled(func() bool {
							_ = sig.gallery.Get()
							return s.Model.Gallery.Busy || strings.TrimSpace(sig.galleryAlbum.Get()) == ""
						}).
						OnClick(submitNew)
				})

				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(hairline))

				// Flat hairline-separated list — zero card-in-card borders.
				ui.ScrollView().Key("gallery-album-list").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Scrollbars(true).Children(func() {
					ui.Dynamic(func() {
						_ = sig.gallery.Get()
						tone := sig.tone.Get()
						g := s.Model.Gallery
						targetAsset, hasTarget := GalleryAsset{}, false
						if g.AlbumModalAssetID > 0 {
							targetAsset, hasTarget = s.galleryAssetByID(g.AlbumModalAssetID)
						}
						batchMode := !hasTarget && g.SelectMode && g.SelectedCnt > 0

						ui.Column().Style(style.Width(style.Fill)).Children(func() {
							if len(s.gallery.albums) == 0 {
								ui.Text("还没有自定义相册，可在上方直接新建。").Style(style.FontSize(13), style.TextColor(muted), style.Padding(16, 0))
								return
							}
							for i, al := range s.gallery.albums {
								al := al
								if i > 0 {
									ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.RGBA(255, 255, 255, .06)))
								}
								inAlbum := hasTarget && slices.Contains(targetAsset.AlbumIDs, al.ID)
								ui.Column().Key(fmt.Sprintf("gallery-album-row-%d", al.ID)).Style(style.Width(style.Fill), style.Padding(10, 2)).Children(func() {
									if s.gallery.renamingAlbumID == al.ID {
										saveRename := func() {
											s.gallery.renameAlbumInput = sig.galleryRename.Peek()
											next := strings.TrimSpace(s.gallery.renameAlbumInput)
											if next == "" || s.Model.Gallery.Busy {
												return
											}
											s.Dispatch(state.Event{
												Kind:    state.GalleryRenameAlbum,
												Message: next,
												Gallery: state.GalleryPayload{AlbumID: al.ID},
											})
										}
										ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
											ui.TextInput(sig.galleryRename).
												OnSubmit(saveRename).
												Key(fmt.Sprintf("gallery-album-rename-input-%d", al.ID)).
												Label("重命名相册").
												Style(style.Grow(1), style.Height(32), style.Padding(4, 10), style.Radius(8), style.FontSize(13), style.Background(style.RGBA(255, 255, 255, .06)), style.BorderWidth(1), style.BorderColor(tone.Alpha(.6)), style.TextColor(paper)).
												OnChange(func() {
													s.gallery.renameAlbumInput = sig.galleryRename.Peek()
												})

											s.gallerySmallButton(fmt.Sprintf("gallery-album-rename-save-%d", al.ID), "保存", false).
												Style(style.Height(30)).
												Disabled(func() bool {
													_ = sig.gallery.Get()
													return s.Model.Gallery.Busy || strings.TrimSpace(sig.galleryRename.Get()) == ""
												}).
												OnClick(saveRename)
											s.gallerySmallButton(fmt.Sprintf("gallery-album-rename-cancel-%d", al.ID), "取消", false).Style(style.Height(30)).OnClick(func() {
												s.gallery.renamingAlbumID = 0
												s.gallery.renameAlbumInput = ""
												s.syncFormSignals()
												s.markDirty(dirtyGallery)
											})
										})
										return
									}
									ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
										ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
											nameColor := paper
											if inAlbum {
												nameColor = tone
											}
											ui.Text(al.Name).Style(style.FontSize(14), style.FontWeight(500), style.TextColor(nameColor), style.SingleLine(true)).Tooltip(al.Name)
											mono(fmt.Sprintf("%d 项", al.Count), 11).Style(style.TextColor(muted))
										})
										if hasTarget {
											if inAlbum {
												s.gallerySmallButton(fmt.Sprintf("gallery-album-rm-item-%d", al.ID), "移出", g.Busy).Style(style.Height(30)).OnClick(func() {
													s.Dispatch(state.Event{Kind: state.GalleryRemoveFromAlbum, Gallery: state.GalleryPayload{AlbumID: al.ID, AssetID: targetAsset.ID}})
												})
											} else {
												s.gallerySmallButton(fmt.Sprintf("gallery-album-add-item-%d", al.ID), "加入", g.Busy).Style(style.Height(30)).OnClick(func() {
													s.Dispatch(state.Event{Kind: state.GalleryAddToAlbum, Gallery: state.GalleryPayload{AlbumID: al.ID, AssetID: targetAsset.ID}})
												})
											}
										} else if batchMode {
											s.gallerySmallButton(fmt.Sprintf("gallery-album-add-batch-%d", al.ID), "加入所选", g.Busy).Style(style.Height(30)).OnClick(func() {
												s.Dispatch(state.Event{Kind: state.GalleryAddToAlbum, Gallery: state.GalleryPayload{AlbumID: al.ID}})
											})
										} else {
											s.gallerySmallButton(fmt.Sprintf("gallery-album-filter-%d", al.ID), "查看", false).Style(style.Height(30)).OnClick(func() {
												s.Dispatch(state.Event{Kind: state.GallerySetAlbum, Gallery: state.GalleryPayload{AlbumID: al.ID}})
												s.Dispatch(state.Event{Kind: state.GalleryCloseAlbumModal})
											})
										}
										iconButton(fmt.Sprintf("gallery-album-rename-%d", al.ID), "重命名相册", "\uE70F", 28, func() {
											s.gallery.renamingAlbumID = al.ID
											s.gallery.renameAlbumInput = al.Name
											s.syncFormSignals()
											s.markDirty(dirtyGallery)
										})
										iconButton(fmt.Sprintf("gallery-album-del-%d", al.ID), "删除相册", "\uE74D", 28, func() {
											s.Dispatch(state.Event{Kind: state.GalleryDeleteAlbum, Gallery: state.GalleryPayload{AlbumID: al.ID}})
										})
									})
								})
							}
						})
					})
				})

				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
					ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Grow(1)).Children(func() {
						mono("ESC", 10).Style(style.Padding(2, 7), style.Radius(5), style.Background(style.RGBA(255, 255, 255, .06)), style.BorderWidth(1), style.BorderColor(hairline), style.TextColor(muted))
						ui.Text("关闭").Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
					})
					s.gallerySmallButton("gallery-album-done", "完成", false).Style(style.Padding(0, 18)).OnClick(closeModal)
				})
			})
		})
	})
}

func (s *Shell) galleryTagModalOverlayMount() {
	c := ui.Current()
	sig := s.ensureSignals()
	type modalKey struct {
		open   bool
		opaque bool
	}
	ui.DynamicOn(func() modalKey {
		_ = sig.gallery.Get()
		prefs := c.Preferences()
		return modalKey{
			open:   s.Model.Gallery.TagModalOpen,
			opaque: prefs.HighContrast || prefs.ReduceTransparency,
		}
	}, func(k modalKey) {
		if !k.open {
			return
		}
		s.galleryTagModalOverlay(k.opaque)
	})
}

// galleryTagModalOverlay renders the centered flat frosted-glass dialog for
// attaching and removing tags without nested box borders.
func (s *Shell) galleryTagModalOverlay(opaque bool) {
	c := ui.Current()
	sig := s.ensureSignals()
	shade := style.RGBA(6, 7, 10, .48)
	tint := style.RGBA(18, 19, 24, .86)
	if opaque {
		shade = ink
		tint = s.theme.Surface
	}
	closeModal := func() {
		s.Dispatch(state.Event{Kind: state.GalleryCloseTagModal})
	}
	submitTag := func(raw string) {
		name := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "#"))
		if name == "" || s.Model.Gallery.Busy {
			return
		}
		s.Dispatch(state.Event{
			Kind:    state.GalleryAddTag,
			Message: name,
			Gallery: state.GalleryPayload{AssetID: s.Model.Gallery.TagModalAssetID},
		})
	}

	ui.Overlay(func() {
		back := ui.Row().Key("gallery-tag-backdrop").Style(
			style.Position(style.Absolute),
			style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			style.Justify(style.Center), style.Align(style.Center),
			style.Padding(24),
			style.Background(shade),
		).Modal()
		back.OverlayShortcut(0, ui.KeyEscape, closeModal)
		back.Children(func() {
			attrs := []style.Attr{
				style.Width(func() style.Length {
					sz := c.Size().Get()
					return style.Px(min(float32(460), max(sz.Width-64, 380)))
				}),
				style.Height(func() style.Length {
					sz := c.Size().Get()
					return style.Px(min(float32(390), max(sz.Height-64, 300)))
				}),
				style.Padding(22, 24, 18, 24),
				style.Gap(14),
				style.Radius(sheetRadius),
				style.Overflow(style.Clip),
				style.Shadow(style.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: 0, Color: style.RGBA(0, 0, 0, .52)}),
			}
			if opaque {
				attrs = append(attrs, style.Background(tint), style.BorderWidth(1), style.BorderColor(muted))
			}
			panel := ui.Column().Key("gallery-tag-panel").Style(attrs...).
				Role(ui.RoleDialog).Label("管理标签").
				OnPressOutside(closeModal)
			if !opaque {
				panel.Material(liquidGlass{Tint: style.RGBA(14, 16, 24, .78), OpaqueFill: s.theme.Surface})
			}

			panel.Children(func() {
				ui.Dynamic(func() {
					_ = sig.gallery.Get()
					g := s.Model.Gallery
					targetAsset, hasTarget := GalleryAsset{}, false
					if g.TagModalAssetID > 0 {
						targetAsset, hasTarget = s.galleryAssetByID(g.TagModalAssetID)
					}
					title := "管理标签"
					subtitle := "为所选作品添加标签，方便在搜索栏或标签菜单中筛选。"
					if hasTarget {
						title = "作品标签"
						subtitle = targetAsset.FileName
					} else if g.SelectedCnt > 0 {
						title = fmt.Sprintf("为已选 %d 项添加标签", g.SelectedCnt)
					}
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12)).Children(func() {
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
							ui.Text(title).Style(style.FontSize(20), style.FontWeight(700), style.TextColor(paper), style.SingleLine(true))
							ui.Text(subtitle).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true)).Tooltip(subtitle)
						})
						iconButton("gallery-tag-close", "关闭标签管理", "\uE8BB", 30, closeModal)
					})
				})

				ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.TextInput(sig.galleryTag).
						Placeholder("输入标签，例如 夜景、街拍…").
						OnSubmit(func() {
							s.gallery.tagNameInput = sig.galleryTag.Peek()
							submitTag(s.gallery.tagNameInput)
						}).
						Key("gallery-tag-new-input").
						Label("标签名称").
						Style(style.Grow(1), style.Height(36), style.Padding(6, 10), style.Radius(8), style.FontSize(13), style.Background(style.RGBA(255, 255, 255, .05)), style.BorderWidth(1), style.BorderColor(hairline), style.TextColor(paper)).
						AutoFocus().
						Disabled(func() bool {
							_ = sig.gallery.Get()
							return s.Model.Gallery.Busy
						}).
						OnChange(func() {
							s.gallery.tagNameInput = sig.galleryTag.Peek()
						})
					s.accentButton("gallery-tag-add-btn", "添加标签").
						Style(style.Height(36), style.Radius(8), style.Padding(0, 14)).
						Disabled(func() bool {
							_ = sig.gallery.Get()
							return s.Model.Gallery.Busy || strings.TrimSpace(sig.galleryTag.Get()) == ""
						}).
						OnClick(func() {
							s.gallery.tagNameInput = sig.galleryTag.Peek()
							submitTag(s.gallery.tagNameInput)
						})
				})

				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(hairline))

				ui.ScrollView().Key("gallery-tag-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Scrollbars(true).Children(func() {
					ui.Dynamic(func() {
						_ = sig.gallery.Get()
						tone := sig.tone.Get()
						g := s.Model.Gallery
						targetAsset, hasTarget := GalleryAsset{}, false
						if g.TagModalAssetID > 0 {
							targetAsset, hasTarget = s.galleryAssetByID(g.TagModalAssetID)
						}

						ui.Column().Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
							if hasTarget {
								ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
									ui.Text("当前标签（点击移除）").Style(style.FontSize(12), style.TextColor(muted))
									if len(targetAsset.Tags) == 0 {
										ui.Text("暂未添加标签").Style(style.FontSize(12), style.TextColor(muted))
									} else {
										ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8)).Children(func() {
											for _, tag := range targetAsset.Tags {
												tag := tag
												b := ui.ButtonBase().Key("gallery-rm-tag-"+tag).Label("移除标签 "+tag).
													Style(style.Height(28), style.Padding(0, 10), style.Radius(14), style.Gap(6), style.Justify(style.Center), style.Background(tone.Alpha(.18)), style.TextColor(paper)).Disabled(g.Busy)
												b.Children(func() {
													ui.Text("#"+tag).Style(style.FontSize(12), style.FontWeight(500), style.SingleLine(true))
													ui.Text("×").Style(style.FontSize(13), style.TextColor(tone))
												}).OnClick(func() {
													s.Dispatch(state.Event{Kind: state.GalleryRemoveTag, Message: tag, Gallery: state.GalleryPayload{AssetID: targetAsset.ID}})
												})
											}
										})
									}
								})
							}

							ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
								ui.Text("已有标签（点击添加）").Style(style.FontSize(12), style.TextColor(muted))
								if len(s.gallery.tags) == 0 {
									ui.Text("尚未创建过任何标签。").Style(style.FontSize(12), style.TextColor(muted))
								} else {
									ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8)).Children(func() {
										for _, t := range s.gallery.tags {
											t := t
											attached := hasTarget && slices.Contains(targetAsset.Tags, t.Name)
											tagAttrs := []style.Attr{
												style.Height(28), style.Padding(0, 10), style.Radius(14), style.Gap(5), style.Justify(style.Center),
											}
											if attached {
												tagAttrs = append(tagAttrs, style.Background(style.RGBA(255, 255, 255, .03)), style.TextColor(muted))
											} else {
												tagAttrs = append(tagAttrs,
													style.Background(style.RGBA(255, 255, 255, .06)),
													style.TextColor(paper),
													style.Hover(style.Background(style.RGBA(255, 255, 255, .12))),
													style.FocusVisible(style.Background(style.RGBA(255, 255, 255, .12))),
												)
											}
											b := ui.ButtonBase().Key("gallery-quick-tag-" + t.Name).Label("添加标签 " + t.Name).
												Style(tagAttrs...).Disabled(g.Busy || attached)
											b.Children(func() {
												ui.Textf("#%s (%d)", t.Name, t.Count).Style(style.FontSize(12), style.SingleLine(true))
											}).OnClick(func() { submitTag(t.Name) })
										}
									})
								}
							})
						})
					})
				})

				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
					ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Grow(1)).Children(func() {
						mono("ESC", 10).Style(style.Padding(2, 7), style.Radius(5), style.Background(style.RGBA(255, 255, 255, .06)), style.BorderWidth(1), style.BorderColor(hairline), style.TextColor(muted))
						ui.Text("关闭").Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
					})
					s.gallerySmallButton("gallery-tag-done", "完成", false).Style(style.Padding(0, 18)).OnClick(closeModal)
				})
			})
		})
	})
}

func (s *Shell) galleryBatchDeleteArchiveConfirmMount() {
	c := ui.Current()
	sig := s.ensureSignals()
	type modalKey struct {
		open   bool
		opaque bool
	}
	ui.DynamicOn(func() modalKey {
		_ = sig.gallery.Get()
		prefs := c.Preferences()
		return modalKey{
			open:   s.Model.Gallery.ConfirmBatchDelete,
			opaque: prefs.HighContrast || prefs.ReduceTransparency,
		}
	}, func(k modalKey) {
		if !k.open {
			return
		}
		s.galleryBatchDeleteArchiveConfirm(k.opaque)
	})
}

// galleryBatchDeleteArchiveConfirm renders the centered confirmation dialog
// before deleting Oddward-managed archive copies in batch.
func (s *Shell) galleryBatchDeleteArchiveConfirm(opaque bool) {
	archCount, reclaimBytes, _ := s.gallerySelectedArchivedStats()
	backdrop := ink.Alpha(wishBackdropOpacity)
	tint := style.RGBA(18, 19, 24, .92)
	if opaque {
		backdrop = ink
		tint = s.theme.Surface
	}
	cancelBatch := func() {
		s.Dispatch(state.Event{Kind: state.GalleryCancelBatchDeleteArchive})
	}

	ui.Overlay(func() {
		back := ui.Row().Key("gallery-batch-delete-backdrop").Style(
			style.Position(style.Absolute),
			style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			style.Justify(style.Center), style.Align(style.Center),
			style.Padding(24),
			style.Background(backdrop),
		).Modal()
		back.OverlayShortcut(0, ui.KeyEscape, cancelBatch)
		back.Children(func() {
			attrs := []style.Attr{
				style.Width(wishConfirmWidth),
				style.Padding(wishConfirmPadding),
				style.Gap(14),
				style.Radius(sheetRadius),
				style.Overflow(style.Clip),
				style.Shadow(style.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: 0, Color: style.RGBA(0, 0, 0, .52)}),
			}
			if opaque {
				attrs = append(attrs, style.Background(tint), style.BorderWidth(1), style.BorderColor(muted))
			}
			dlg := ui.Column().Key("gallery-batch-delete-confirm").Style(attrs...).
				Role(ui.RoleDialog).Label("批量删除归档副本").
				OnPressOutside(cancelBatch)
			if !opaque {
				dlg.Material(liquidGlass{Tint: style.RGBA(14, 16, 24, .80), OpaqueFill: s.theme.Surface})
			}
			dlg.Children(func() {
				ui.Text("批量删除 Oddward 归档副本").Style(style.FontSize(wishTextDialog), style.FontWeight(700), style.TextColor(paper))
				summary := fmt.Sprintf("将删除已选中的 %d 项归档副本，预计释放 %s 空间。", archCount, formatGalleryBytes(reclaimBytes))
				if archCount == 0 {
					summary = "当前选中项里没有 Oddward 归档副本。"
				}
				ui.Text(summary).Style(style.FontSize(14), style.FontWeight(500), style.TextColor(paper), style.LineHeight(1.5))
				ui.Text("仅删除 Oddward 归档目录中保存的独立副本，绝不会修改或删除游戏目录、系统图片/视频目录或自定义文件夹中的原始文件。").
					Style(style.FontSize(13), style.TextColor(muted), style.LineHeight(1.6))
				ui.Row().Style(style.Width(style.Fill), style.Gap(wishSpaceXL), style.Margin(4, 0, 0, 0)).Children(func() {
					s.wishQuietButton("gallery-batch-delete-cancel", "取消", false).Style(style.Grow(1)).AutoFocus().OnClick(cancelBatch)
					s.wishQuietButton("gallery-batch-delete-accept", "删除归档副本", archCount == 0).Style(style.Grow(1)).OnClick(func() {
						s.Dispatch(state.Event{Kind: state.GalleryConfirmBatchDeleteArchive})
					})
				})
			})
		})
	})
}
