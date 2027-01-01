// SPDX-License-Identifier: GPL-3.0-or-later

// Package uitext 为启动器主窗口和独立登录窗口提供界面文案。
package uitext

import (
	"embed"
	"encoding/json"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"

	// MyGo 内置控件和菜单的译文由各语言包在初始化时注册。
	_ "github.com/egoist/mygo/locales/ja"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	_ "github.com/egoist/mygo/locales/zh-Hant"
)

// Register 在各自的 UI 进程创建窗口前注册同一组语言。
func Register() { mygo.App.SetLanguages("zh-Hans", "zh-Hant", "ja", "ko", "en") }

//go:embed locales/*.json
var messages embed.FS

// 以简中文案为键。只在首次使用一种语言时解析相应的内嵌字典。
func catalog(tag string) func() map[string]string {
	return sync.OnceValue(func() map[string]string {
		raw, err := messages.ReadFile("locales/" + tag + ".json")
		if err != nil {
			return nil
		}
		var entries map[string]string
		if json.Unmarshal(raw, &entries) != nil {
			return nil
		}
		return entries
	})
}

var catalogs = map[string]func() map[string]string{
	"zh-Hant": catalog("zh-Hant"),
	"ja":      catalog("ja"),
	"ko":      catalog("ko"),
	"en":      catalog("en"),
}

// Localize 只用于启动器自己的文案，先翻译模板，再插入用户或服务提供的值。
func Localize(source string) string {
	if source == "" {
		return ""
	}
	if load := catalogs[i18n.Locale()]; load != nil {
		if v := load()[source]; v != "" {
			return v
		}
	}
	return source
}

// Font 返回当前语言对应的 Windows 界面字体。
func Font() string {
	switch i18n.Locale() {
	case "zh-Hant":
		return "Microsoft JhengHei UI"
	case "ja":
		return "Yu Gothic UI"
	case "ko":
		return "Malgun Gothic"
	case "en":
		return "Segoe UI"
	default:
		return "Microsoft YaHei UI"
	}
}
