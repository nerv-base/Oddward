// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"strings"
	"testing"
	"time"

	"github.com/nerv-base/Oddward/internal/cnlogin/loginui"
)

func TestPhonePasswordLoginDeliversIdentityAndSavesWithoutPassword(t *testing.T) {
	store := newFakeAccounts()
	store.ack = true
	rig := newRig(t, store, testPreLoginOK)
	rig.register(t)
	ui := rig.openLogin(t)

	phoneModel := ui.waitFor(t, func(m loginui.Model) bool { return m.Screen == "phone" })
	if !phoneModel.CanPassword || !phoneModel.CanAccountPassword {
		t.Fatalf("password capabilities = (%v, %v), want (true, true)", phoneModel.CanPassword, phoneModel.CanAccountPassword)
	}

	ui.events <- loginui.Event{
		Kind:     "login_password",
		Account:  testPhone,
		Password: "synthetic-password-123",
		Remember: true,
	}
	ui.waitClosed(t)

	if !rig.service.saw("/openApi/secureLogin") {
		t.Fatal("password login did not call /openApi/secureLogin")
	}

	select {
	case identity := <-rig.host.logins:
		if string(identity.GameUID) != "42" || string(identity.GameToken) != "synthetic-game-token" {
			t.Fatalf("delivered game identity = %q/%q", identity.GameUID, identity.GameToken)
		}
		if string(identity.ChannelUID) != "42" || string(identity.ChannelToken) != "synthetic-token" {
			t.Fatalf("delivered channel identity = %q/%q", identity.ChannelUID, identity.ChannelToken)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("identity was not delivered")
	}

	commits, rollbacks, prepared := store.counts()
	if prepared != 1 || commits != 1 || rollbacks != 0 {
		t.Fatalf("prepare=%d commit=%d rollback=%d, want 1/1/0", prepared, commits, rollbacks)
	}
	store.mu.Lock()
	label := store.prepared[0].Label
	store.mu.Unlock()
	if label != "138****8000" {
		t.Fatalf("saved account label = %q, want 138****8000", label)
	}

	banner := rig.banner(t)
	greet := banner.waitFor(t, func(m loginui.Model) bool { return m.Screen == "welcome" })
	if !strings.Contains(greet.Banner, "138****8000") {
		t.Fatalf("welcome banner = %q, want masked phone", greet.Banner)
	}
}

func TestEmailPasswordLoginDeliversAndMasksAccount(t *testing.T) {
	store := newFakeAccounts()
	store.ack = true
	rig := newRig(t, store, testPreLoginOK)
	rig.register(t)
	ui := rig.openLogin(t)
	ui.waitFor(t, func(m loginui.Model) bool { return m.Screen == "phone" })

	ui.events <- loginui.Event{
		Kind:     "login_password",
		Account:  "alice@example.com",
		Password: "synthetic-password-456",
		Remember: true,
	}
	ui.waitClosed(t)

	select {
	case identity := <-rig.host.logins:
		if string(identity.GameUID) != "42" {
			t.Fatalf("delivered uid = %q", identity.GameUID)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("identity was not delivered")
	}

	store.mu.Lock()
	label := store.prepared[0].Label
	store.mu.Unlock()
	if label != "a***e@example.com" {
		t.Fatalf("saved email account label = %q, want a***e@example.com", label)
	}
}

func TestPasswordSecurityMessageOffersSMSWithoutSending(t *testing.T) {
	store := newFakeAccounts()
	store.ack = true
	rig := newRig(t, store, testPreLoginOK)
	rig.service.channel = `{"code":1,"message":"为保障账号安全，请改用短信登陆"}`
	rig.register(t)
	ui := rig.openLogin(t)
	ui.waitFor(t, func(m loginui.Model) bool { return m.Screen == "phone" })
	ui.events <- loginui.Event{Kind: "login_password", Account: testPhone, Password: "synthetic-password"}
	model := ui.waitFor(t, func(m loginui.Model) bool { return !m.Busy && m.Status != "" })
	if !model.SwitchToSMS || !model.CanSendSMS || !strings.Contains(model.Status, "安全校验") || !strings.Contains(model.Status, "短信验证码") {
		t.Fatalf("安全校验后应提示用户改用短信验证码，实际提示为 %q", model.Status)
	}
	if rig.service.saw(smsQueryPath) || rig.service.saw(smsSendPath) || rig.service.saw("/sdkapi/v2/user/login") {
		t.Fatal("收到安全校验提示后应停止，等待用户选择登录方式")
	}
	ui.events <- loginui.Event{Kind: "send_sms", Phone: testPhone}
	sent := ui.waitFor(t, func(m loginui.Model) bool { return strings.Contains(m.Status, "已发送") })
	requireSMSModel(t, sent, "60 秒后重发", false)
	if sent.SwitchToSMS || !rig.service.saw(smsSendPath) {
		t.Fatal("用户点击发送后应进入倒计时，跳转信号只能发送一次")
	}
}

func TestPasswordLoginRiskControlStopsWithoutDelivery(t *testing.T) {
	store := newFakeAccounts()
	store.ack = true
	rig := newRig(t, store, testPreLoginOK)
	rig.service.channel = `{"code":12104,"message":"facial check required"}`
	rig.register(t)
	ui := rig.openLogin(t)
	ui.waitFor(t, func(m loginui.Model) bool { return m.Screen == "phone" })

	ui.events <- loginui.Event{
		Kind:     "login_password",
		Account:  testPhone,
		Password: "synthetic-password-123",
		Remember: true,
	}
	blocked := ui.waitFor(t, func(m loginui.Model) bool { return strings.Contains(m.Status, "官方") })
	if blocked.Busy || blocked.SwitchToSMS {
		t.Fatal("需要官方验证时应停止并保留当前登录方式")
	}
	rig.noLogin(t)
	commits, rollbacks, prepared := store.counts()
	if prepared != 0 || commits != 0 || rollbacks != 0 {
		t.Fatalf("prepare=%d commit=%d rollback=%d, want 0/0/0", prepared, commits, rollbacks)
	}
}
