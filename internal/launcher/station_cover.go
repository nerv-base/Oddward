// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"fmt"
	"math"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/gamemedia"
	"github.com/nerv-base/Oddward/internal/launcher/state"
	"github.com/nerv-base/Oddward/internal/uitext"
)

func (s *Shell) stationTheme() bool {
	return !s.Model.Station.Classic && !s.Model.AccentFollow
}

func compactStationWidth() bool {
	return ui.Current().Size().Get().Width < stationCompactWidth
}

func (s *Shell) radioHome() bool {
	return !s.BackgroundOverride && s.Model.Page == state.Home && s.stationTheme() && !s.Model.CustomBackground && !s.Model.MediaPreview
}

func cityStar(p *ui.Painter, x, y, r float32, c style.Color) {
	var star ui.Path
	star.MoveTo(x, y-r).QuadTo(x+r*.1, y-r*.1, x+r*.82, y).QuadTo(x+r*.1, y+r*.1, x, y+r).QuadTo(x-r*.1, y+r*.1, x-r*.82, y).QuadTo(x-r*.1, y-r*.1, x, y-r).Close()
	p.FillPath(&star, c)
}

func (s *Shell) stationCover() {
	sz := ui.Current().Size().Get()
	w, h := sz.Width-railWidth, sz.Height-homeBottom-newsHeight-12
	scale := min(w/1204, h/500)
	accent := s.toneText()
	id := s.Model.CoverID()
	turn := s.rx.sig.coverTurn
	art := s.wishIcon(gamemedia.DetailKey(id))
	for _, step := range []struct {
		key ui.Key
		dir int
	}{{ui.KeyLeft, -1}, {ui.KeyRight, 1}} {
		ui.Shortcut(0, step.key, func() {
			if s.radioHome() && !s.Model.HomeAccounts.Open {
				s.Dispatch(state.Event{Kind: state.StationCoverStep, StationIndex: step.dir})
			}
		})
	}
	// 窗口初次显示时可能仍在准备 GPU，软件首帧直接绘制，避免额外合成整层位图。
	ctx := ui.Current()
	background := canvas("radio-background").Style(style.Left(railWidth), style.Background(bezel)).PassThrough(true)
	queued := false
	background.Draw(func(p *ui.Painter, _ ui.Rect) {
		if !queued && p.Accelerated() {
			queued = true
			ctx.Post(func() { background.Cache() })
		}
	}).Children(func() {
		ui.Box().Style(style.Width(w), style.Height(h), style.Overflow(style.Clip),
			ui.GradientFill(ui.RadialGradient{Center: ui.Point{X: .63, Y: .3}, Radius: w * .688, Stops: []ui.GradientStop{
				{At: 0, Color: s.tone().Mix(bezel, .32)}, {At: .4, Color: s.tone().Mix(bezel, .68)}, {At: .66, Color: stationDusk.Mix(bezel, .74)}, {At: 1, Color: bezel},
			}})).Children(func() {
			canvas("grooves").PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
				// 对半细分二次曲线，避免长路径挤出文字图集后分配整窗软件图层。
				var left, right ui.Path
				for i := 0; i < 6; i++ {
					y := r.Y + r.H*.78 + float32(i)*7
					ax, ay := r.X+r.W*.17, y-6.5
					bx, by := r.X+r.W*.465, y-6.5-r.H*.225
					mx, my := (ax+bx)/2, (ay+by)/2
					left.MoveTo(r.X, y).QuadTo(ax, ay, mx, my)
					right.MoveTo(mx, my).QuadTo(bx, by, r.X+r.W*.59, y-r.H*.45)
				}
				p.StrokePath(left.Cap(ui.ButtCap), 1, accent.Alpha(.23))
				p.StrokePath(right.Cap(ui.ButtCap), 1, accent.Alpha(.23))
			})
			d := w * .55
			canvas("record-divisions").PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
				x, y := r.X+w*.73, r.Y+h*.52
				radius := d / 2
				for j := -34; j <= 34; j++ {
					angle := math.Pi + float64(j)*math.Pi/120
					length, weight, color := float32(5), float32(1), accent.Alpha(.48)
					if j%5 == 0 {
						length, weight, color = 13, 2, paper.Alpha(.63)
					}
					x1, y1 := cityPoint(x, y, radius+21*scale, angle)
					x2, y2 := cityPoint(x, y, radius+(21+length)*scale, angle)
					strokeSegment(p, x1, y1, x2, y2, weight, color)
				}
				offset := turn.rotation(p)
				rim := radius + 13*scale
				cityRing(p, x, y, rim, 1.5, accent.Alpha(.46))
				cityRing(p, x, y, radius+52*scale, 1, paper.Alpha(.14))
				stationArc(p, x, y, rim, 5, math.Pi*.92+offset, math.Pi*1.16+offset, accent)
				stationArc(p, x, y, rim, 5, math.Pi*1.17+offset, math.Pi*1.2+offset, stationApricot)
				sx, sy := cityPoint(x, y, radius+38*scale, math.Pi*1.16+offset)
				cityCircle(p, sx, sy, 6*scale, stationApricot)
				cityCircle(p, sx, sy, 2*scale, bezel)
			})
			turningDisc(w*.73-d/2, h*.52-d/2, d, accent, turn)
			if art != nil {
				ui.Box().Style(style.Position(style.Absolute), style.Left(w*.73-d*.18), style.Top(h*.52-d*.18), style.Width(d*.36), style.Height(d*.36), style.Radius(d*.18), style.Background(bezel))
				portrait := ui.Image(art).Fit(ui.Contain).Key("cover-"+id).Label(Localize("角色封面 ")+id).Style(style.Position(style.Absolute), style.Left(w*.366), style.Top(h*.062), style.Width(w*.607), style.Height(h*.913), style.Opacity(coverArtOpacity))
				turn.arrive(portrait)
			}
			ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Bottom(0), style.Width(w), style.Height(h*.33), ui.GradientFill(ui.LinearGradient{From: bezel.Alpha(0), To: bezel, Angle: 180}))
			canvas("highlights").PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
				cityStar(p, r.X+w*.41, r.Y+h*.20, 17*scale, stationApricot)
				cityStar(p, r.X+w*.422, r.Y+h*.167, 6*scale, paper)
				cityStar(p, r.X+w*.91, r.Y+h*.608, 32*scale, paper)
				cityStar(p, r.X+w*.937, r.Y+h*.545, 13*scale, accent)
				cityStar(p, r.X+w*.307, r.Y+h*.638, 10*scale, paper)
			})
			if b := s.Model.Station.Brightness; b >= 20 && b < 100 {
				canvas("shade").Style(style.Background(ink.Alpha(1 - float32(b)/100)))
			}
			if art == nil {
				canvas("fallback").PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) { cityStar(p, r.X+w*.73, r.Y+h*.52, d*.11, bezel) })
			}
		})
	})
	ui.Box().Style(style.Position(style.Absolute), style.Left(contentLeft), style.Right(dockRight), style.Bottom(stationDockBottom+newsHeight+36), style.Height(1), style.Background(hairline)).PassThrough(true)
	ui.Column().Style(style.Position(style.Absolute), style.Left(railWidth+w*.05), style.Top(h*.17), style.Width(544*scale), style.Rotate(-6), style.Gap(2)).PassThrough(true).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(10*scale), style.TextColor(accent)).Children(func() {
			glyph("radio", 27*scale)
			ui.Text(Localize("异环   /   非官方启动器")).Style(style.FontSize(17*scale), style.LetterSpacing(3), style.FontWeight(650), style.TextColor(paper))
		})
		ui.Text("ODDWARD").Style(style.Font(monoFont), style.FontSize(98*scale), style.FontWeight(700), style.LetterSpacing(-4*scale), style.Skew(-11, 0), style.SingleLine(true), style.TextColor(paper))
		ui.Row().Style(style.Align(style.Center), style.Gap(22*scale)).Children(func() {
			title := Localize("海特洛电台")
			size, spacing := float32(54), float32(5)
			if len([]rune(title)) > 5 {
				size, spacing = 32, 1
			}
			ui.Text(title).Style(style.FontSize(size*scale), style.SingleLine(true), style.Skew(-11, 0), style.FontWeight(750), style.LetterSpacing(spacing*scale), style.TextColor(accent))
			ui.Box().Style(style.Width(105*scale), style.Height(76*scale), style.Skew(-10, 0)).Draw(func(p *ui.Painter, r ui.Rect) {
				t := turn.frame(p)
				for i, v := range []float32{18, 38, 63, 27, 45, 72, 58, 29, 47, 22, 12} {
					v *= turn.wave(t, i)
					color := accent
					if i == 5 {
						color = warning
					}
					p.Fill(ui.Rect{X: r.X + float32(i)*9*scale, Y: r.Y + (r.H-v*scale)/2, W: 5 * scale, H: v * scale}, color, 2)
				}
			})
		})
	})
	ui.Row().Style(style.Position(style.Absolute), style.Left(railWidth+w*.05), style.Top(h*.76), style.Align(style.Center), style.Gap(15)).Children(func() {
		ui.Text(Localize("角色封面")).Style(style.FontSize(14), style.TextColor(paper))
		for _, b := range []struct {
			label, icon string
			dir         int
		}{{Localize("上一张封面"), "\uE72B", -1}, {Localize("下一张封面"), "\uE76C", 1}} {
			s.iconButton(b.label, b.label, b.icon, 36, func() { s.Dispatch(state.Event{Kind: state.StationCoverStep, StationIndex: b.dir}) }).Style(style.BorderWidth(1), style.BorderColor(paper.Alpha(.23)), style.Radius(18))
			if b.dir < 0 {
				var name string
				if d := s.Model.CheckIn.Role.Details; d != nil && !s.Model.Station.Privacy {
					for _, ch := range d.Characters {
						if ch.ID == id {
							name = ch.Name
							break
						}
					}
				}
				name = uitext.GameName(id, name)
				if name == "" {
					name = id
				}
				ui.Text(name).Style(style.MinWidth(68), style.MaxWidth(140), style.TextAlign(style.Center), style.SingleLine(true), style.FontSize(17), style.FontWeight(700), style.TextColor(paper)).Tooltip(name)
			}
		}
		label, icon := Localize("收藏封面"), "\uEB51"
		if slices.Contains(s.Model.Station.Favorites[:], id) {
			label, icon = Localize("取消收藏封面"), "\uEB52"
		}
		s.iconButton("cover-fav", label, icon, 36, func() { s.Dispatch(state.Event{Kind: state.StationFavorite}) })
	})
}

func stationSurface(accent style.Color) style.Attr {
	prefs := ui.Current().Preferences()
	if prefs.HighContrast || prefs.ReduceTransparency {
		return style.Background(bezel)
	}
	return ui.GradientFill(ui.RadialGradient{
		Center: ui.Point{X: .11, Y: -.05}, Radius: 805,
		Stops: []ui.GradientStop{{At: 0, Color: accent.Mix(bezel, .89)}, {At: .6, Color: stationDusk.Mix(bezel, .95)}, {At: 1, Color: bezel}},
	})
}

func stationArc(p *ui.Painter, x, y, radius, width float32, start, end float64, color style.Color) {
	var path ui.Path
	appendCircularArc(&path, x, y, radius, start, end)
	p.StrokePath(&path, width, color)
}

func stationWave(tone style.Color) {
	ui.Box().Style(style.Width(26), style.Height(20), style.Skew(-11, 0)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
		bar := r.W / 9
		for i, v := range []float32{.28, .67, 1, .5, .25} {
			h := v * r.H
			p.Fill(ui.Rect{X: r.X + float32(2*i)*bar, Y: r.Y + (r.H-h)/2, W: bar, H: h}, tone, bar/2)
		}
	})
}

// 标题、来源和操作共用一条基线，右侧避开窗口按钮。
func (s *Shell) stationHeader(key, title string, source, actions func()) {
	ui.Row().Key(key).Style(style.Position(style.Absolute), style.Left(stationLeft), style.Right(stationInset), style.Top(featureHeaderTop), style.Height(featureHeaderHeight), style.Gap(14), style.Align(style.Center)).Children(func() {
		stationTitle(title, s.toneText())
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Overflow(style.Clip), style.Align(style.Center)).Children(source)
		actions()
	})
	ui.Box().Style(style.Position(style.Absolute), style.Left(stationLeft), style.Right(stationInset), style.Top(featureHeaderRule), style.Height(1), style.Background(hairline)).PassThrough(true)
}

func stationTitle(title string, tone style.Color) {
	ui.Row().Style(style.Gap(14), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		ui.Text(title).Style(style.FontSize(stationTitleSize), style.FontWeight(700), style.LetterSpacing(1), style.TextColor(paper), style.SingleLine(true))
		stationWave(tone)
	})
}

func stationSection(label, icon string, tone style.Color) {
	ui.Row().Style(style.Gap(10), style.Align(style.Center), style.TextColor(tone)).Children(func() {
		glyph(icon, 21)
		ui.Text(label).Style(style.TextColor(paper), style.FontSize(19), style.FontWeight(700), headingTrim, style.SingleLine(true))
	})
}

func stationSleeve(tone, start, end style.Color) {
	c := ui.Current()
	back := canvas("sleeve").PassThrough(true)
	back.Style(style.Dynamic(func() style.Attr {
		if prefs := c.Preferences(); prefs.HighContrast || prefs.ReduceTransparency {
			return style.Background(albumBase)
		}
		return ui.GradientFill(ui.LinearGradient{From: start, To: end, Angle: 100})
	})).Draw(func(p *ui.Painter, r ui.Rect) {
		if prefs := p.Preferences(); prefs.HighContrast || prefs.ReduceTransparency {
			return
		}
		x, y := r.X+r.W*.76, r.Y+r.H*.58
		for i := 0; i < 4; i++ {
			cityRing(p, x, y, r.H*(.58+float32(i)*.05), 1, paper.Alpha(.22))
		}
		cityStar(p, r.X+r.W*.5, r.Y+r.H*.24, 10, paper)
		cityStar(p, r.X+r.W*.53, r.Y+r.H*.18, 5, tone)
	})
}

// 体力和活力用弧线表示，周本使用三个独立圆点。缺失值不绘制进度。
func (s *Shell) stationResources(role state.CheckInRole, tone style.Color, compact bool) {
	cells := [...]struct {
		title, icon, glyph string
		value, limit       int
		image              *ui.Bitmap
	}{
		{Localize("本性像素"), Localize("本性像素图标"), "\uE9D8", role.Stamina, role.StaminaMax, s.StaminaIcon},
		{Localize("都市活力"), Localize("都市活力图标"), "\uE9D7", role.CityStamina, role.CityStaminaMax, s.CityStaminaIcon},
		{Localize("今日活跃度"), "", "\uE787", role.DayValue, 100, nil},
		{Localize("周本剩余"), "", "disc", role.WeekRemain, 3, nil},
	}
	size, numberSize, labelSize := stationDialSize, float32(27), float32(14)
	if compact {
		size, numberSize, labelSize = 44, 22, 12
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(26)).Children(func() {
		for row := range 2 {
			ui.Row().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
				for col := range 2 {
					i := 2*row + col
					cell := cells[i]
					color := tone
					if i == 1 {
						color = stationApricot
					}
					missing := cell.limit <= 0 || i == 3 && role.WeekRemainMissing
					ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(10), style.Align(style.Center)).Children(func() {
						ui.Box().Label(cell.icon).Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.TextColor(color)).Draw(func(p *ui.Painter, r ui.Rect) {
							drawResourceDial(p, r, i, cell.value, cell.limit, missing, color)
						}).Children(func() {
							if cell.image != nil {
								ui.Image(cell.image).Fit(ui.Contain).Style(style.Width(size*.66), style.Height(size*.66)).PassThrough(true)
							} else {
								glyph(cell.glyph, 22)
							}
						})
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
							ui.Text(cell.title).Style(style.FontSize(labelSize), style.TextColor(muted), style.SingleLine(true)).Tooltip(cell.title)
							if missing {
								mono("—", numberSize).Style(style.TextColor(muted))
								return
							}
							ui.Row().Style(style.Align(style.Center), style.Gap(5)).Children(func() {
								mono(fmt.Sprint(cell.value), numberSize).Style(style.LetterSpacing(-.45), style.FontWeight(700), style.TextColor(paper))
								ui.Text(fmt.Sprintf("/ %d", cell.limit)).Style(style.FontSize(labelSize), style.SingleLine(true), style.TextColor(muted))
							})
						})
					})
				}
			})
		}
	})
}

func drawResourceDial(p *ui.Painter, r ui.Rect, kind, value, limit int, missing bool, color style.Color) {
	x, y := r.X+r.W/2, r.Y+r.H/2
	if kind < 2 {
		const start = math.Pi * .75
		const sweep = math.Pi * 1.5
		radius := r.W/2 - 3
		stationArc(p, x, y, radius, 4, start, start+sweep, hairline)
		if !missing {
			end := start + sweep*min(1, max(0, float64(value)/float64(limit)))
			stationArc(p, x, y, radius, 4, start, end, color)
			tx, ty := cityPoint(x, y, radius, end)
			cityCircle(p, tx, ty, 3.5, paper)
		}
	} else if kind == 3 {
		for j := range 3 {
			fill := hairline
			if !missing && j < value {
				fill = color
			}
			cityCircle(p, x+float32(j-1)*14, y+r.H*.4, 4, fill)
		}
	}
}
