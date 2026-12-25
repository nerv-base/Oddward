// SPDX-License-Identifier: GPL-3.0-or-later

package launchsettings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/nerv-base/Oddward/internal/database"
)

const defaultRadioBrightness = 100

// 避免同一进程内读文件的句柄与 Windows 的替换操作冲突。
var radioFileMu sync.RWMutex

// Radio 保存独立的电台偏好。
type RadioAlert struct {
	Key     string
	Percent int
	Below   bool
	Sample  int64
}

type Radio struct {
	WelcomeVersion string
	VerifiedRoot   string
	VerifiedUnix   int64
	Alerts         []RadioAlert
	Theme          string
	HideOnLaunch   bool
	RestoreOnExit  bool
	Privacy        bool
	HideNews       bool
	HideTime       bool
	HideEnergy     bool
	PausePreload   bool
	Prebuild       bool
	Telemetry      bool
	Notifications  bool
	GameQuiet      bool
	NightQuiet     bool
	Brightness     int
	GameLimitKiB   int64
	Cover          string
	Rotation       string
	Favorites      []string
}

// LoadRadio 读取指定绝对路径的偏好文件。文件缺失时使用默认值，
// 读取或校验失败时返回隐私开启、统计关闭的偏好以及错误。
func LoadRadio(path string) (Radio, error) {
	radioFileMu.RLock()
	defer radioFileMu.RUnlock()
	r, _, err := readRadio(filepath.Clean(path))
	if err != nil {
		return Radio{Privacy: true, Brightness: defaultRadioBrightness}, err
	}
	return r, nil
}

// SaveRadio 原子替换指定绝对路径的偏好文件，并保留其中的未知字段。
// 亮度为零时保存默认亮度。已有文件损坏时返回错误。
func SaveRadio(path string, r Radio) error {
	if r.Brightness == 0 {
		r.Brightness = defaultRadioBrightness
	}
	if err := r.validate(); err != nil {
		return err
	}
	path = filepath.Clean(path)
	radioFileMu.Lock()
	defer radioFileMu.Unlock()
	_, fields, err := readRadio(path)
	if err != nil {
		return err
	}
	for key, value := range r.fields() {
		raw, err := json.Marshal(value)
		if err != nil {
			return err
		}
		fields[key] = raw
	}
	data, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	if len(data) > maxDocumentBytes {
		return errors.New("radio preferences exceed 16 KiB")
	}
	return database.WriteMirror(path, data)
}

func readRadio(path string) (Radio, map[string]json.RawMessage, error) {
	if err := validPathSyntax(path); err != nil {
		return Radio{}, nil, err
	}
	if filepath.Dir(path) == path || strings.EqualFold(filepath.Base(path), "launcher-v1.json") {
		return Radio{}, nil, errors.New("radio preferences require a separate file")
	}
	r := Radio{Brightness: defaultRadioBrightness}
	data, err := readLegacy(context.Background(), path)
	if errors.Is(err, os.ErrNotExist) {
		return r, make(map[string]json.RawMessage), nil
	}
	if err != nil {
		return Radio{}, nil, err
	}
	if !utf8.Valid(data) {
		return Radio{}, nil, errors.New("radio preferences must be valid UTF-8")
	}
	fields, err := decodeObject(data)
	if err != nil {
		return Radio{}, nil, fmt.Errorf("read radio preferences: %w", err)
	}
	for key, target := range r.fields() {
		if raw, ok := fields[key]; ok {
			if (key != "favorites" && key != "energyAlerts" && bytes.Equal(raw, []byte("null"))) || json.Unmarshal(raw, target) != nil {
				return Radio{}, nil, fmt.Errorf("invalid radio preference %q", key)
			}
		}
	}
	if err := r.validate(); err != nil {
		return Radio{}, nil, err
	}
	return r, fields, nil
}

// 精确匹配已知字段，保留大小写不同的未知字段。
func (r *Radio) fields() map[string]any {
	return map[string]any{
		"verifiedRoot":   &r.VerifiedRoot,
		"verifiedUnix":   &r.VerifiedUnix,
		"energyAlerts":   &r.Alerts,
		"hideOnLaunch":   &r.HideOnLaunch,
		"restoreOnExit":  &r.RestoreOnExit,
		"privacy":        &r.Privacy,
		"hideNews":       &r.HideNews,
		"hideTime":       &r.HideTime,
		"hideEnergy":     &r.HideEnergy,
		"prebuild":       &r.Prebuild,
		"pausePreload":   &r.PausePreload,
		"welcomeVersion": &r.WelcomeVersion,
		"telemetry":      &r.Telemetry,
		"notifications":  &r.Notifications,
		"nightQuiet":     &r.NightQuiet,
		"theme":          &r.Theme,
		"gameQuiet":      &r.GameQuiet,
		"brightness":     &r.Brightness,
		"gameLimitKiB":   &r.GameLimitKiB,
		"cover":          &r.Cover,
		"rotation":       &r.Rotation,
		"favorites":      &r.Favorites,
	}
}

func (r Radio) validate() error {
	if len(r.Alerts) > 16 {
		return errors.New("too many energy alerts")
	}
	for _, a := range r.Alerts {
		if len(a.Key) != 64 || (a.Percent != 80 && a.Percent != 90 && a.Percent != 100) {
			return errors.New("invalid energy alert")
		}
	}
	if r.Brightness < 20 || r.Brightness > 100 {
		return errors.New("radio brightness must be between 20 and 100")
	}
	if r.GameLimitKiB < 0 {
		return errors.New("radio game rate limit must be non-negative")
	}
	if !utf8.ValidString(r.Cover) || !utf8.ValidString(r.Rotation) {
		return errors.New("radio cover and rotation must be valid UTF-8")
	}
	for _, favorite := range r.Favorites {
		if !utf8.ValidString(favorite) {
			return errors.New("radio favorites must be valid UTF-8")
		}
	}
	return nil
}
