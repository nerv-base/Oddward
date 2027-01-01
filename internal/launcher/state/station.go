// SPDX-License-Identifier: GPL-3.0-or-later

package state

import (
	"slices"
	"time"
)

const (
	StationPrivacy EventKind = 1200 + iota
	StationNews
	StationTime
	StationEnergy
	StationHide
	StationRestore
	StationPause
	StationLimit
	StationBrightness
	StationTelemetry
	StationReport
	StationSend
	StationResult
	StationCancel
	StationSaveError
	StationOpen
	StationStep
	StationGear
	StationSort
	StationFilter
	StationCoverStep
	StationFavorite
	StationRotate
	StationNotify
	StationQuiet
	StationNight
	StationRead
	StationClassic
	StationThreshold
	StationLanguage
	StationWelcomeCheck
	StationWelcomeConfirm
	StationWelcomeDecline
	StationPrebuild
	StationLast = StationPrebuild
)
const (
	PersistStation EffectKind = 1200 + iota
	SubmitReport
	ShowStationNotification
	ApplyLanguage
)

type StationPreferences struct {
	WelcomeVersion                          string
	VerifiedRoot                            string
	VerifiedUnix                            int64
	Alerts                                  [MaxHomeAccounts]EnergyAlert
	Classic                                 bool
	Notifications, GameQuiet, NightQuiet    bool
	Cover, Rotation                         string
	Favorites                               [16]string
	Privacy, HideNews, HideTime, HideEnergy bool
	HideOnLaunch, RestoreOnExit             bool
	Prebuild, PausePreload, Telemetry       bool
	GameLimitKiB                            int64
	Brightness                              int
}
type Station struct {
	Welcome  WelcomePrompt
	Language string
	StationPreferences
	Record                      Record
	Notices                     [8]StationNotice
	ReportCode, Receipt         string
	Sending, Failed, SaveFailed bool
}
type Record struct {
	Open, ByScore       bool
	Character, Piece    int
	Element, ID, RoleID string
}

// StationLayout 决定页面内容和控件布局。主视觉与电台共用三个角色相关页面，背景和取色仍由外观决定。
func (m *Model) StationLayout() bool {
	if m.AccentFollow {
		return m.Page == GameData || m.Page == WishAnalysis || m.Page == CheckIn
	}
	return !m.Station.Classic
}

func ReportCode(i int) string {
	codes := [...]string{"DOWNLOAD_INTERRUPTED", "SERVICE_MAINTENANCE", "RESOURCE_INVALID", "UI_ERROR", "LAUNCH_FAILED"}
	if i < 0 || i >= len(codes) {
		return ""
	}
	return codes[i]
}

// NextElement 按名册首次出现顺序循环，元素重复时仍能回到全部。
func (r Record) NextElement(list []CheckInCharacter) int {
	seen := map[string]bool{"": true}
	next := r.Element == ""
	for i, ch := range list {
		if seen[ch.ElementType] {
			continue
		}
		seen[ch.ElementType] = true
		if next {
			return i
		}
		next = ch.ElementType == r.Element
	}
	return -1
}

func (r Record) Order(list []CheckInCharacter) []int {
	var ids []int
	for i, ch := range list {
		if r.Element == "" || r.Element == ch.ElementType {
			ids = append(ids, i)
		}
	}
	if r.ByScore {
		slices.SortStableFunc(ids, func(a, b int) int {
			x, y := list[a], list[b]
			if x.CurtainScored != y.CurtainScored {
				if x.CurtainScored {
					return -1
				}
				return 1
			}
			if x.CurtainScore > y.CurtainScore {
				return -1
			}
			if x.CurtainScore < y.CurtainScore {
				return 1
			}
			return 0
		})
	}
	return ids
}

func reduceStation(m Model, e Event) (Model, []Effect) {
	s := &m.Station
	if e.Kind == StationResult {
		if s.Sending {
			s.Sending = false
			s.Receipt = e.Message
			s.Failed = e.Message == ""
		}
		return m, nil
	}
	if e.Kind == StationSaveError {
		s.finishWelcome(e.Enabled)
		s.SaveFailed = e.Enabled
		if e.Enabled {
			s.Telemetry = false
		}
		return m, nil
	}
	if e.Kind == StationRead && m.Overlay == NotificationCenter {
		for i := range s.Notices {
			if s.Notices[i].Title != "" && (e.StationIndex == -1 || e.StationIndex == i) {
				s.Notices[i].Read = true
			}
		}
		return m, nil
	}
	if m.Overlay != NoOverlay {
		return m, nil
	}
	if e.Kind >= StationWelcomeCheck && e.Kind <= StationWelcomeDecline {
		effects := s.welcomeChoice(e)
		return m, effects
	}
	if e.Kind == StationLanguage {
		if m.Page != LauncherSettings || e.Message == s.Language {
			return m, nil
		}
		switch e.Message {
		case "", "zh-Hans", "zh-Hant", "ja", "ko", "en":
			s.Language = e.Message
			return m, []Effect{{Kind: ApplyLanguage}}
		}
		return m, nil
	}
	if e.Kind == StationRotate && m.Page == LauncherSettings && (e.Message == "" || e.Message == "daily" || e.Message == "start") {
		s.Rotation = e.Message
		return m, []Effect{{Kind: PersistStation}}
	}
	if e.Kind == StationCoverStep || e.Kind == StationFavorite {
		if m.Page != Home {
			return m, nil
		}
		choices := m.Covers()
		i := max(0, slices.Index(choices, s.Cover))
		if e.Kind == StationCoverStep {
			s.Cover = choices[(i+len(choices)+e.StationIndex%len(choices))%len(choices)]
		} else {
			id := choices[i]
			s.Cover = id
			if j := slices.Index(s.Favorites[:], id); j >= 0 {
				copy(s.Favorites[j:], s.Favorites[j+1:])
				s.Favorites[len(s.Favorites)-1] = ""
			} else if j := slices.Index(s.Favorites[:], ""); j >= 0 {
				s.Favorites[j] = id
			}
		}
		return m, []Effect{{Kind: PersistStation}}
	}
	if e.Kind >= StationOpen && e.Kind <= StationFilter {
		c := m.CheckIn
		if m.Page != GameData || !c.Linked || c.NeedsRelink || c.Role.Details == nil {
			return m, nil
		}
		list := c.Role.Details.Characters
		r := &s.Record
		i := e.StationIndex
		switch e.Kind {
		case StationSort:
			r.ByScore = !r.ByScore
		case StationFilter:
			if i < 0 {
				r.Element = ""
			} else if i < len(list) {
				r.Element = list[i].ElementType
			}
		case StationOpen, StationStep:
			ids := r.Order(list)
			if len(ids) == 0 {
				return m, nil
			}
			if e.Kind == StationStep {
				pos := slices.Index(ids, r.Character)
				if !r.Open || pos < 0 || list[r.Character].ID != r.ID || c.RoleID != r.RoleID {
					return m, nil
				}
				i = ids[(pos+len(ids)+i%len(ids))%len(ids)]
			}
			if slices.Contains(ids, i) {
				r.Open = true
				r.Character = i
				r.Piece = 0
				r.ID = list[i].ID
				r.RoleID = c.RoleID
			}
		case StationGear:
			if r.Open && r.Character < len(list) && list[r.Character].ID == r.ID && i >= 0 && i < len(list[r.Character].CurtainItems) {
				r.Piece = i
			}
		}
		return m, nil
	}
	if m.Page != LauncherSettings {
		return m, nil
	}
	switch e.Kind {
	case StationThreshold:
		if !m.configureEnergy(e.StationIndex) {
			return m, nil
		}
	case StationNotify:
		s.Notifications = !s.Notifications
	case StationQuiet:
		s.GameQuiet = !s.GameQuiet
	case StationNight:
		s.NightQuiet = !s.NightQuiet
	case StationClassic:
		s.Classic = !s.Classic
	case StationPrivacy:
		s.Privacy = !s.Privacy
	case StationNews:
		s.HideNews = !s.HideNews
	case StationTime:
		s.HideTime = !s.HideTime
	case StationEnergy:
		s.HideEnergy = !s.HideEnergy
	case StationHide:
		s.HideOnLaunch = !s.HideOnLaunch
	case StationRestore:
		s.RestoreOnExit = !s.RestoreOnExit
	case StationPrebuild:
		s.Prebuild = !s.Prebuild
	case StationPause:
		s.PausePreload = !s.PausePreload
	case StationLimit:
		s.GameLimitKiB = int64(max(0, e.StationIndex))
	case StationBrightness:
		s.Brightness = min(100, max(20, e.StationIndex))
	case StationTelemetry:
		s.Telemetry = !s.Telemetry
	case StationReport, StationCancel:
		if !s.Sending {
			s.ReportCode = ""
			s.Receipt = ""
			s.Failed = false
			if e.Kind == StationReport {
				s.ReportCode = ReportCode(e.StationIndex)
			}
		}
		return m, nil
	case StationSend:
		if s.ReportCode != "" && !s.Sending && s.Receipt == "" {
			s.Sending = true
			s.Failed = false
			return m, []Effect{{Kind: SubmitReport}}
		}
		return m, nil
	default:
		return m, nil
	}
	return m, []Effect{{Kind: PersistStation}}
}

// 封面只取公开素材编号，收藏按加入顺序显示。
func (m Model) Covers() []string {
	ids := []string{}
	for _, id := range m.Station.Favorites {
		if id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	for _, id := range []string{"1078", "1004"} {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if d := m.CheckIn.Role.Details; d != nil && !m.Station.Privacy && m.CheckIn.Linked && !m.CheckIn.NeedsRelink {
		for _, ch := range d.Characters {
			if ch.ID != "" && !slices.Contains(ids, ch.ID) {
				ids = append(ids, ch.ID)
			}
		}
	}
	return ids
}

func (m Model) CoverID() string {
	ids := m.Covers()
	if slices.Contains(ids, m.Station.Cover) {
		return m.Station.Cover
	}
	return ids[0]
}

const (
	NoticeEnergy         = "本性像素已达到提醒阈值"
	NoticeDownloadDone   = "游戏资源任务已完成"
	NoticeDownloadFailed = "游戏资源任务失败"
	NoticeUpdate         = "有新的 Oddward 版本"
	NoticeGameFailed     = "游戏启动或运行异常"
	NoticeRelink         = "塔吉多需要重新关联"
)

type StationNotice struct {
	At    time.Time
	Title string
	Page  Page
	Read  bool
}

func (s *Station) UnreadCount() int {
	count := 0
	for _, n := range s.Notices {
		if n.Title != "" && !n.Read {
			count++
		}
	}
	return count
}

func (s *Station) Unread() bool { return s.UnreadCount() > 0 }

// 只记录状态变化，不复制可能包含账号、安装路径或服务端文本的错误详情。
func (m *Model) CollectNotice(previous *Model, now time.Time) (Effect, bool) {
	var n StationNotice
	switch {
	case m.energyCrossed(previous):
		n.Title = NoticeEnergy
		n.Page = GameData
	case m.Download.Phase != previous.Download.Phase && m.Download.Phase == DownloadDone:
		n.Title = NoticeDownloadDone
	case m.Download.Phase != previous.Download.Phase && m.Download.Phase == DownloadError:
		n.Title = NoticeDownloadFailed
	case m.Update.Phase != previous.Update.Phase && m.Update.Phase == SelfUpdateAvailable:
		n.Title = NoticeUpdate
		n.Page = LauncherSettings
	case m.Managed.Phase != previous.Managed.Phase && m.Managed.Phase == ManagedFailed:
		n.Title = NoticeGameFailed
	case m.CheckIn.NeedsRelink && !previous.CheckIn.NeedsRelink:
		n.Title = NoticeRelink
		n.Page = WishAnalysis
	default:
		return Effect{}, false
	}
	s := &m.Station
	copy(s.Notices[1:], s.Notices[:len(s.Notices)-1])
	n.At = now
	s.Notices[0] = n
	hour := now.Hour()
	quiet := s.GameQuiet && (m.Managed.Phase == ManagedRunning || m.Download.GameRunning) || s.NightQuiet && (hour >= 22 || hour < 8)
	return Effect{Kind: ShowStationNotification}, s.Notifications && !s.Privacy && !quiet
}
