// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/nerv-base/Oddward/internal/selfupdate"
)

func TestStartupMessage(t *testing.T) {
	for tag, want := range map[string]string{"zh-CN": "启动", "zh-Hant": "啟動", "zh-HK": "啟動", "ja-JP": "起動", "ko-KR": "시작", "en-US": "start"} {
		langs := []string{"fr-FR", tag}
		got := startupMessage(langs, selfupdate.ErrNoApp)
		if !strings.Contains(got, want) || !strings.Contains(startupMessage(langs, errors.New("I/O 123")), "I/O 123") {
			t.Errorf("%s: %s", tag, got)
		}
	}
}
