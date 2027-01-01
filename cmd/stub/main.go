// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

// Stub is the installed Oddward.exe. It starts the newest ready app-X.Y.Z
// folder beside it and falls back to the previous version when a freshly
// updated one dies before opening its window.
package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"github.com/nerv-base/Oddward/internal/selfupdate"
)

// healthWait bounds how long a new version may take to open its window.
const healthWait = 60 * time.Second

func main() {
	exe, err := os.Executable()
	if err != nil {
		fail(err)
	}
	if _, err := selfupdate.Launch(filepath.Dir(exe), os.Args[1:], start, healthWait); err != nil {
		fail(err)
	}
}

func start(exe string, args []string) (<-chan error, error) {
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	return done, nil
}

// 主程序可能缺失，安装版引导程序只能依赖 Windows 的首选界面语言。
func startupMessage(languages []string, err error) string {
	prefix, missing := "Oddward 无法启动：", selfupdate.ErrNoApp.Error()
	for _, language := range languages {
		tag := strings.ToLower(language)
		base, _, _ := strings.Cut(tag, "-")
		switch base {
		case "zh":
			if strings.Contains(tag, "-hant") || tag == "zh-tw" || tag == "zh-hk" || tag == "zh-mo" {
				prefix, missing = "Oddward 無法啟動：", "沒有可以啟動的版本，請重新執行安裝程式。"
			}
		case "en":
			prefix, missing = "Oddward couldn’t start: ", "No runnable version found. Run the installer again."
		case "ja":
			prefix, missing = "Oddward を起動できません：", "起動可能なバージョンがありません。インストーラーを再実行してください。"
		case "ko":
			prefix, missing = "Oddward를 시작할 수 없습니다: ", "실행 가능한 버전이 없습니다. 설치 프로그램을 다시 실행하세요."
		default:
			continue
		}
		break
	}
	if errors.Is(err, selfupdate.ErrNoApp) {
		return prefix + missing
	}
	return prefix + err.Error()
}

func fail(err error) {
	langs, _ := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	text, _ := windows.UTF16PtrFromString(startupMessage(langs, err))
	title, _ := windows.UTF16PtrFromString("Oddward")
	windows.MessageBox(0, text, title, windows.MB_OK|windows.MB_ICONERROR)
	os.Exit(1)
}
