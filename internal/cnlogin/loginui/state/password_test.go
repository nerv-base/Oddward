// SPDX-License-Identifier: GPL-3.0-or-later

package state

import (
	"strings"
	"testing"

	"github.com/nerv-base/Oddward/internal/cnlogin/loginui"
)

func TestCredentialPaste(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{" demo pass ", " demo pass "},
		{"\r\n demo pass \r\n", " demo pass "},
		{"demo-pass\n", "demo-pass"},
		{"demo-pass\r", "demo-pass"},
		{"first\nsecond", ""},
		{"\r\n", ""},
	} {
		if CredentialPaste("", Selection{}, tc.input) != tc.want {
			t.Error("粘贴应仅去掉首尾换行，拒绝多行内容")
		}
	}
	// 编辑器按字符返回选区，登录管道按 UTF-8 字节限制长度。
	line := strings.Repeat("x", 127)
	sel := Selection{Start: 1, End: 2}
	if CredentialPaste("a星", sel, line+"\n") != line || CredentialPaste("a星", sel, line+"x\n") != "" {
		t.Error("替换选区后应遵守登录字段的字节上限")
	}
}

func TestPasswordSMSFallback(t *testing.T) {
	for _, tc := range []struct{ account, phone string }{
		{" 13800138000 ", "13800138000"},
		{"player@example.test", ""},
		{"12345", ""},
	} {
		m := phoneModel()
		m.CanPassword = true
		s, _ := Reduce(State{}, Event{Kind: EvSnapshot, Model: m})
		s, _ = Reduce(s, Event{Kind: EvSetPhone, Text: "13900000000"})
		s, _ = Reduce(s, Event{Kind: EvSetCaptcha, Text: "123456"})
		s, _ = Reduce(s, Event{Kind: EvSelectTab, Tab: TabPassword})
		s, _ = Reduce(s, Event{Kind: EvSetAccount, Text: tc.account})
		s, _ = Reduce(s, Event{Kind: EvSetPassword, Text: "synthetic-password"})
		s, _ = Reduce(s, Event{Kind: EvClickPrimary})
		m.Busy = true
		s, _ = Reduce(s, Event{Kind: EvSnapshot, Model: m})
		m.Busy = false
		m.SwitchToSMS = true
		m.CanSendSMS = false
		m.SMSLabel = "45 秒后重发"
		s, fx := Reduce(s, Event{Kind: EvSnapshot, Model: m})
		if s.Form.Tab != TabSMS || s.Form.Phone != tc.phone || s.Form.Captcha != "" || s.Form.Password != "" {
			t.Fatal("短信校验应切页，只带入本次提交的有效手机号")
		}
		if len(fx) != 0 || s.CanSendSMS() || s.SMSLabel() != m.SMSLabel {
			t.Fatal("跳转应遵守已有倒计时，等待用户点击发送")
		}
		s, _ = Reduce(s, Event{Kind: EvSelectTab, Tab: TabPassword})
		m.SwitchToSMS = false
		m.SMSLabel = "44 秒后重发"
		s, _ = Reduce(s, Event{Kind: EvSnapshot, Model: m})
		if s.Form.Tab != TabPassword {
			t.Fatal("倒计时刷新应保留用户重新选择的登录方式")
		}
	}
}

func TestPasswordTabFlowPrefillCountdownPreservationAndWipe(t *testing.T) {
	m := loginui.Model{
		Screen:             "phone",
		Title:              "手机号登录",
		CanSendSMS:         true,
		CanPassword:        true,
		CanAccountPassword: true,
		Remember:           true,
	}
	st, _ := Reduce(State{}, Event{Kind: EvSnapshot, Model: m})
	if !st.ShowLoginTabs() || st.Form.Tab != TabSMS {
		t.Fatalf("expected SMS tab by default with tabs shown: tab=%v show=%v", st.Form.Tab, st.ShowLoginTabs())
	}

	// Typing a phone on SMS tab prefills Account when switching to Password tab.
	st, _ = Reduce(st, Event{Kind: EvSetPhone, Text: "13800138000"})
	st, _ = Reduce(st, Event{Kind: EvSelectTab, Tab: TabPassword})
	if st.Form.Tab != TabPassword || st.Form.Account != "13800138000" || st.Title() != "密码登录" {
		t.Fatalf("password tab switch mismatch: tab=%v account=%q title=%q", st.Form.Tab, st.Form.Account, st.Title())
	}

	st, _ = Reduce(st, Event{Kind: EvSetPassword, Text: "secret-pass"})
	st, _ = Reduce(st, Event{Kind: EvTogglePasswordVisible})
	if !st.Form.PasswordVisible {
		t.Fatal("password visibility toggle did not activate")
	}

	// Same-screen countdown tick must keep password tab and unsubmitted inputs intact.
	tick := m
	tick.SMSLabel = "55 秒后重发"
	tick.CanSendSMS = false
	st, _ = Reduce(st, Event{Kind: EvSnapshot, Model: tick})
	if st.Form.Tab != TabPassword || st.Form.Account != "13800138000" || st.Form.Password != "secret-pass" || !st.Form.PasswordVisible {
		t.Fatalf("same-screen snapshot lost password state: %+v", st.Form.Tab)
	}

	genBefore := st.FormGen
	st, fx := Reduce(st, Event{Kind: EvClickPrimary})
	if len(fx) != 1 || fx[0].Kind != EffectEmitEvent || fx[0].Event.Kind != "login_password" {
		t.Fatalf("expected login_password effect, got %+v", fx)
	}
	if fx[0].Event.Account != "13800138000" || fx[0].Event.Password != "secret-pass" || !fx[0].Event.Remember {
		t.Fatalf("emitted login_password payload mismatch")
	}
	if st.Form.Account != "" || st.Form.Password != "" || st.Form.PasswordVisible || st.FormGen != genBefore+1 {
		t.Fatal("submitted password credentials were not wiped and FormGen bumped")
	}
}
