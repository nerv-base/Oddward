// SPDX-License-Identifier: GPL-3.0-or-later

package native

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nerv-base/Oddward/internal/cnlogin/loginui"
	"github.com/nerv-base/Oddward/internal/cnlogin/loginui/state"
	"github.com/nerv-base/Oddward/internal/uitext"
)

func init() { uitext.Register() }

func boolPtr(v bool) *bool { return &v }

func fixturePhone() loginui.Model {
	return loginui.Model{
		Screen:      "phone",
		Title:       "手机号登录",
		Subtitle:    "国服账号",
		CanSendSMS:  true,
		Remember:    true,
		CanOfficial: true,
	}
}

func fixtureAccounts() loginui.Model {
	return loginui.Model{
		Screen:   "accounts",
		Title:    "选择保存的账号",
		Subtitle: "国服账号",
		Accounts: []loginui.Account{
			{ID: "fixture-a", Label: "合成账号 A", MaskedPhone: "138****0000"},
			{ID: "fixture-b", Label: "合成账号 B", MaskedPhone: "139****0000"},
		},
		SelectedAccountID: "fixture-a",
		CanBack:           true,
		CanOfficial:       true,
	}
}

func fixtureNotice() loginui.Model {
	sections := make([]loginui.Section, 8)
	for i := range sections {
		sections[i] = loginui.Section{
			Title: fmt.Sprintf("主题 %d", i+1),
			Body:  "合成告知文字：用途、风险、共享、数据、存储、网络、保留与选择均由 Go 后端提供。这里不保存任何确认状态。",
		}
	}
	return loginui.Model{
		Screen:       "notice",
		Title:        "登录前请阅读",
		Subtitle:     "国服账号登录说明",
		PrimaryLabel: "我已了解并同意继续",
		Notice:       sections,
	}
}

func fixtureWelcome() loginui.Model {
	return loginui.Model{
		Screen:           "welcome",
		Banner:           "夜航星，欢迎登录",
		GameProcessID:    42,
		GameCreationTime: "133000000000000000",
	}
}

func TestNoticeViewRendersAllTopicsAndBlocksDuplicateAcknowledge(t *testing.T) {
	var emitted []loginui.Event
	v := NewViewShell(func(fx state.Effect) {
		if fx.Kind == state.EffectEmitEvent {
			emitted = append(emitted, fx.Event)
		}
	})
	v.ApplyModel(fixtureNotice())
	tt := ui.NewTester(v.View, 420, 520)

	for i := 1; i <= 8; i++ {
		if !tt.HasText(fmt.Sprintf("主题 %d", i)) {
			t.Fatalf("missing notice topic %d", i)
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "使用官方启动器"); ok {
		t.Fatal("official button shown when CanOfficial=false")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "关闭"); ok {
		t.Fatal("close button shown on notice screen")
	}
	if err := tt.Click("我已了解并同意继续"); err != nil {
		t.Fatalf("click primary: %v", err)
	}
	_ = tt.Click("我已了解并同意继续")
	if len(emitted) != 1 || emitted[0].Kind != "acknowledge" {
		t.Fatalf("expected single pending acknowledge, got %+v", emitted)
	}
}

func TestPhoneViewInputSMSCountdownAndSubmitClear(t *testing.T) {
	var emitted []loginui.Event
	v := NewViewShell(func(fx state.Effect) {
		if fx.Kind == state.EffectEmitEvent {
			emitted = append(emitted, fx.Event)
		}
	})
	m := fixturePhone()
	v.ApplyModel(m)
	tt := ui.NewTester(v.View, 420, 520)

	if err := tt.Click("请输入手机号"); err != nil {
		t.Fatalf("focus phone: %v", err)
	}
	tt.Type("13800000000")
	tt.Frame()
	if v.State.Form.Phone != "13800000000" {
		t.Fatalf("phone=%q want 13800000000", v.State.Form.Phone)
	}

	if err := tt.Click("发送验证码"); err != nil {
		t.Fatalf("click send_sms: %v", err)
	}
	_ = tt.Click("发送验证码")
	if len(emitted) != 1 || emitted[0].Kind != "send_sms" || emitted[0].Phone != "13800000000" {
		t.Fatalf("send_sms mismatch: %+v", emitted)
	}

	// Simulate SMS countdown snapshot from backend: phone input must survive.
	cd := m
	cd.SMSLabel = "58 秒后重发"
	cd.CanSendSMS = false
	v.ApplyModel(cd)
	tt.Frame()
	if v.State.Form.Phone != "13800000000" {
		t.Fatalf("countdown wiped phone input: %q", v.State.Form.Phone)
	}

	if err := tt.Click("请输入验证码"); err != nil {
		t.Fatalf("focus captcha: %v", err)
	}
	tt.Type("123456")
	tt.Frame()
	if err := tt.Click("登录"); err != nil {
		t.Fatalf("click primary login: %v", err)
	}
	if len(emitted) != 2 || emitted[1].Kind != "login_phone" || emitted[1].Phone != "13800000000" || emitted[1].Captcha != "123456" || !emitted[1].Remember {
		t.Fatalf("login_phone mismatch: %+v", emitted)
	}
	if v.State.Form.Phone != "" || v.State.Form.Captcha != "" {
		t.Fatal("submitted phone/captcha not cleared from memory")
	}
}

func TestOverlayCardCenteredProportionalAndRespectsPreferences(t *testing.T) {
	for _, tc := range []struct {
		hc, trans bool
		alpha     uint8
	}{
		{false, true, 166},
		{false, false, 255},
		{true, true, 255},
		{true, false, 255},
	} {
		got := OverlayMaskColor(tc.hc, tc.trans)
		if got.A != tc.alpha || got.R != 0 || got.G != 0 || got.B != 0 {
			t.Fatalf("mask color hc=%v trans=%v got=%+v want alpha=%d", tc.hc, tc.trans, got, tc.alpha)
		}
	}

	for _, sz := range [][2]int{{1280, 720}, {600, 900}, {360, 240}} {
		v := NewViewShell(nil)
		v.OverlayMode = true
		v.HighContrastOverride = boolPtr(false)
		v.TransparencyOverride = boolPtr(true)
		v.ApplyModel(fixturePhone())
		tt := ui.NewTester(v.View, float32(sz[0]), float32(sz[1]))
		tt.Frame() // second frame settles zoom
		dialog, ok := tt.AccessByRole(ui.RoleDialog, "社区/非官方登录窗口")
		if !ok {
			t.Fatalf("%dx%d: login card dialog missing from accessibility tree", sz[0], sz[1])
		}
		cx := float64(dialog.Bounds.X + dialog.Bounds.W/2)
		cy := float64(dialog.Bounds.Y + dialog.Bounds.H/2)
		if math.Abs(cx-float64(sz[0])/2) > 1.5 || math.Abs(cy-float64(sz[1])/2) > 1.5 {
			t.Fatalf("%dx%d: card not centered: bounds=%+v", sz[0], sz[1], dialog.Bounds)
		}
		if float64(dialog.Bounds.W) > float64(sz[0])*0.9+1.5 || float64(dialog.Bounds.H) > float64(sz[1])*0.8+1.5 {
			t.Fatalf("%dx%d: card exceeds 90%%x80%% budget: bounds=%+v", sz[0], sz[1], dialog.Bounds)
		}
		ratio := float64(dialog.Bounds.W) / float64(dialog.Bounds.H)
		if math.Abs(ratio-float64(cardWidth)/float64(cardHeight)) > 0.01 {
			t.Fatalf("%dx%d: card aspect ratio drifted: %.4f", sz[0], sz[1], ratio)
		}
		if _, ok := tt.AccessByRole(ui.RoleTextField, "请输入手机号"); !ok {
			t.Fatalf("%dx%d: phone input missing accessibility node inside zoomed overlay", sz[0], sz[1])
		}
	}
}

func TestAccountsViewRenameDeleteAndLogin(t *testing.T) {
	var emitted []loginui.Event
	v := NewViewShell(func(fx state.Effect) {
		if fx.Kind == state.EffectEmitEvent {
			emitted = append(emitted, fx.Event)
		}
	})
	v.ApplyModel(fixtureAccounts())
	tt := ui.NewTester(v.View, 420, 520)

	if len(emitted) != 0 {
		t.Fatal("initial snapshot emitted an action")
	}
	if err := tt.Click("重命名"); err != nil {
		t.Fatalf("click rename: %v", err)
	}
	if err := tt.Click("账号名称"); err != nil {
		t.Fatalf("focus account_label: %v", err)
	}
	// Replace existing label text via state event / select-all + type.
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("合成改名")
	tt.Frame()
	if err := tt.Click("保存名称"); err != nil {
		t.Fatalf("click confirm_rename: %v", err)
	}
	if len(emitted) != 1 || emitted[0].Kind != "rename_account" || emitted[0].AccountID != "fixture-a" || emitted[0].Label != "合成改名" {
		t.Fatalf("rename mismatch: %+v", emitted)
	}

	v.ApplyModel(fixtureAccounts())
	tt.Frame()
	if err := tt.Click("删除账号"); err != nil {
		t.Fatalf("click delete: %v", err)
	}
	if len(emitted) != 1 {
		t.Fatal("delete emitted without confirmation")
	}
	if err := tt.Click("确认删除"); err != nil {
		t.Fatalf("click confirm_delete: %v", err)
	}
	if len(emitted) != 2 || emitted[1].Kind != "delete_account" || emitted[1].AccountID != "fixture-a" {
		t.Fatalf("delete mismatch: %+v", emitted)
	}

	v.ApplyModel(fixtureAccounts())
	tt.Frame()
	if err := tt.Click("登录"); err != nil {
		t.Fatalf("click login_saved: %v", err)
	}
	if len(emitted) != 3 || emitted[2].Kind != "login_saved" || emitted[2].AccountID != "fixture-a" {
		t.Fatalf("login_saved mismatch: %+v", emitted)
	}
}

func TestWelcomeBannerGeometryTrimmingPreferencesAndTiming(t *testing.T) {
	for _, sz := range [][2]int{{1280, 720}, {600, 900}, {360, 240}} {
		v := NewViewShell(nil)
		v.HighContrastOverride = boolPtr(false)
		v.TransparencyOverride = boolPtr(true)
		v.ApplyModel(fixtureWelcome())
		tt := ui.NewTester(v.View, float32(sz[0]), float32(sz[1]))
		card, ok := tt.Find("欢迎登录横幅")
		if !ok {
			t.Fatalf("%dx%d: banner card not found", sz[0], sz[1])
		}
		cx := float64(card.X + card.W/2)
		if math.Abs(cx-float64(sz[0])/2) > 1.5 {
			t.Fatalf("%dx%d: banner not horizontally centered: %+v", sz[0], sz[1], card)
		}
		if math.Abs(float64(card.Y)-float64(bannerTopInset)) > 1.5 {
			t.Fatalf("%dx%d: banner top inset %.1f want %.1f", sz[0], sz[1], card.Y, bannerTopInset)
		}
		mark, okMark := tt.Find("Oddward")
		text, okText := tt.Find("夜航星，欢迎登录")
		if !okMark || !okText {
			t.Fatalf("%dx%d: banner mark/text missing: mark=%v text=%v", sz[0], sz[1], okMark, okText)
		}
		if mark.W < 15 || mark.H < 15 || mark.X+mark.W > text.X {
			t.Fatalf("%dx%d: mark must precede text: mark=%+v text=%+v", sz[0], sz[1], mark, text)
		}
	}

	// Narrow client trims a long account greeting cleanly inside client width.
	narrow := NewViewShell(nil)
	longWelcome := fixtureWelcome()
	longWelcome.Banner = strings.Repeat("长", 60)
	narrow.ApplyModel(longWelcome)
	ttNarrow := ui.NewTester(narrow.View, 360, 240)
	card, ok := ttNarrow.Find("欢迎登录横幅")
	if !ok || card.W > 360.5 {
		t.Fatalf("long banner overflowed narrow client: ok=%v bounds=%+v", ok, card)
	}

	// Preference opaque fallbacks.
	bgNormal, _, _ := BannerColors(false, true)
	bgOpaque, _, _ := BannerColors(false, false)
	bgHC, _, fgHC := BannerColors(true, true)
	if bgNormal.A != 235 || bgOpaque.A != 255 || bgHC.A != 255 || fgHC != colWhite {
		t.Fatalf("banner colors mismatch: normal=%+v opaque=%+v hc=%+v/%+v", bgNormal, bgOpaque, bgHC, fgHC)
	}

	// Animation curve timing (220ms fade-in, 2400ms hold, 380ms fade-out) & ReduceMotion.
	if a, done := BannerOpacity(0, false); a != 0 || done {
		t.Fatalf("t=0: got (%v,%v)", a, done)
	}
	if a, done := BannerOpacity(BannerFadeIn, false); a != 1 || done {
		t.Fatalf("t=220ms: got (%v,%v)", a, done)
	}
	if a, done := BannerOpacity(BannerFadeIn+BannerHold-time.Millisecond, false); a != 1 || done {
		t.Fatalf("end of hold: got (%v,%v)", a, done)
	}
	if a, done := BannerOpacity(BannerTotal, false); a != 0 || !done {
		t.Fatalf("t=3000ms: got (%v,%v)", a, done)
	}
	if a, done := BannerOpacity(0, true); a != 1 || done {
		t.Fatalf("reduceMotion t=0: got (%v,%v)", a, done)
	}
	if a, done := BannerOpacity(BannerHold, true); a != 0 || !done {
		t.Fatalf("reduceMotion t=2400ms: got (%v,%v)", a, done)
	}
}

func saveLoginFrame(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	out := os.Getenv("ODDWARD_LOGINUI_PREVIEW_OUT")
	if out == "" {
		return
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(out, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// TestRenderLoginUIPreviewFrames renders visual preview PNGs into
// ODDWARD_LOGINUI_PREVIEW_OUT when set, so every screen can be inspected directly.
func TestRenderLoginUIPreviewFrames(t *testing.T) {
	if os.Getenv("ODDWARD_LOGINUI_PREVIEW_OUT") == "" {
		t.Skip("set ODDWARD_LOGINUI_PREVIEW_OUT to render login UI previews")
	}
	save := func(name string, w, h int, overlay bool, m loginui.Model, setup func(*ViewShell, *ui.Tester)) {
		v := NewViewShell(nil)
		v.OverlayMode = overlay
		v.HighContrastOverride = boolPtr(false)
		v.TransparencyOverride = boolPtr(true)
		v.ApplyModel(m)
		tt := ui.NewTester(v.View, float32(w), float32(h))
		tt.Frame()
		if setup != nil {
			setup(v, tt)
			tt.Frame()
		}
		saveLoginFrame(t, tt, name)
	}

	save("notice.png", 420, 520, false, fixtureNotice(), nil)
	phoneErr := fixturePhone()
	phoneErr.CanPassword = true
	phoneErr.CanAccountPassword = true
	phoneErr.Status = "验证码已发送，请查收短信。"
	phoneErr.SMSLabel = "58 秒后重发"
	phoneErr.CanSendSMS = false
	save("phone.png", 420, 520, false, phoneErr, func(v *ViewShell, _ *ui.Tester) {
		v.Dispatch(state.Event{Kind: state.EvSetPhone, Text: "13800000000"})
		v.Dispatch(state.Event{Kind: state.EvSetCaptcha, Text: "123456"})
	})
	pwdModel := fixturePhone()
	pwdModel.CanPassword = true
	pwdModel.CanAccountPassword = true
	save("password.png", 420, 520, false, pwdModel, func(v *ViewShell, tt *ui.Tester) {
		v.Dispatch(state.Event{Kind: state.EvSelectTab, Tab: state.TabPassword})
		v.Dispatch(state.Event{Kind: state.EvSetAccount, Text: "13800000000"})
		v.Dispatch(state.Event{Kind: state.EvSetPassword, Text: "synthetic-pass"})
		tt.Advance(400 * time.Millisecond)
	})
	save("accounts.png", 420, 520, false, fixtureAccounts(), nil)
	save("accounts-rename.png", 420, 520, false, fixtureAccounts(), func(v *ViewShell, _ *ui.Tester) {
		v.Dispatch(state.Event{Kind: state.EvBeginRename})
	})
	save("overlay-1280x720.png", 1280, 720, true, pwdModel, nil)
	save("welcome-1280x720.png", 1280, 720, true, fixtureWelcome(), nil)
}

func TestIMECompositionClipboardNavigationAndDPIScales(t *testing.T) {
	var emitted []loginui.Event
	v := NewViewShell(func(fx state.Effect) {
		if fx.Kind == state.EffectEmitEvent {
			emitted = append(emitted, fx.Event)
		}
	})
	v.ApplyModel(fixtureAccounts())
	tt := ui.NewTester(v.View, 420, 520)

	// Open inline rename and test Chinese IME preedit + commit + Enter submit.
	if err := tt.Click("重命名"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("账号名称"); err != nil {
		t.Fatal(err)
	}
	active, noIME := tt.TextInputActive()
	if !active || noIME {
		t.Fatalf("rename input IME state active=%v noIME=%v, want (true,false)", active, noIME)
	}
	if caret, ok := tt.TextCaret(); !ok || caret.H <= 0 {
		t.Fatalf("rename input caret unavailable for IME candidate positioning: %+v %v", caret, ok)
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	// Start Chinese IME composition ("nihao"): Enter while composing must NOT submit rename.
	tt.Compose("ni'hao", 6)
	tt.Frame()
	if !v.composing {
		t.Fatal("composing flag not observed during IME preedit")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(emitted) != 0 {
		t.Fatalf("Enter during IME composition prematurely emitted %+v", emitted)
	}
	// Commit Chinese text ("星轨") and clear composition.
	tt.Compose("", 0)
	tt.Type("星轨")
	tt.Frame()
	if v.State.Form.RenameDraft != "星轨" {
		t.Fatalf("IME committed text=%q want 星轨", v.State.Form.RenameDraft)
	}
	// Ctrl+A, Ctrl+C, Ctrl+V clipboard round trip.
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Key(ui.Ctrl, ui.KeyC)
	if got := tt.Clipboard(); got != "星轨" {
		t.Fatalf("clipboard=%q want 星轨", got)
	}
	tt.SetClipboard("夜航星")
	tt.Key(ui.Ctrl, ui.KeyV)
	tt.Frame()
	if v.State.Form.RenameDraft != "夜航星" {
		t.Fatalf("pasted text=%q want 夜航星", v.State.Form.RenameDraft)
	}
	// Enter now submits rename_account.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(emitted) != 1 || emitted[0].Kind != "rename_account" || emitted[0].Label != "夜航星" {
		t.Fatalf("rename after IME commit mismatch: %+v", emitted)
	}

	// Verify 100%, 125%, 150%, 200% DPI rendering and hit-testing on phone overlay.
	for _, scale := range []float32{1.0, 1.25, 1.5, 2.0} {
		ov := NewViewShell(nil)
		ov.OverlayMode = true
		ov.ApplyModel(fixturePhone())
		t2 := ui.NewTester(ov.View, 1280, 720)
		t2.SetScale(scale)
		t2.Frame()
		t2.Frame()
		img := t2.Image()
		if img.Bounds().Dx() != int(math.Ceil(1280*float64(scale))) || img.Bounds().Dy() != int(math.Ceil(720*float64(scale))) {
			t.Fatalf("scale %.2f unexpected raster size %v", scale, img.Bounds())
		}
		if _, ok := t2.AccessByRole(ui.RoleTextField, "请输入手机号"); !ok {
			t.Fatalf("scale %.2f missing phone input", scale)
		}
		// Tab navigation moves focus from phone to captcha.
		if err := t2.Click("请输入手机号"); err != nil {
			t.Fatalf("scale %.2f click phone: %v", scale, err)
		}
		t2.Key(0, ui.KeyTab)
		t2.Frame()
		if !t2.Focused("请输入验证码") {
			t.Fatalf("scale %.2f Tab did not move focus to captcha", scale)
		}
		t2.Key(ui.Shift, ui.KeyTab)
		t2.Frame()
		if !t2.Focused("请输入手机号") {
			t.Fatalf("scale %.2f Shift+Tab did not return focus to phone", scale)
		}
	}
}

func TestPasswordViewTabSwitchVisibilityToggleAndSubmitClear(t *testing.T) {
	var emitted []loginui.Event
	v := NewViewShell(func(fx state.Effect) {
		if fx.Kind == state.EffectEmitEvent {
			emitted = append(emitted, fx.Event)
		}
	})
	m := fixturePhone()
	m.CanPassword = true
	m.CanAccountPassword = true
	v.ApplyModel(m)
	tt := ui.NewTester(v.View, 420, 520)

	// Switch to password login tab.
	if err := tt.Click("密码登录"); err != nil {
		t.Fatalf("click password tab: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if v.State.Form.Tab != state.TabPassword {
		t.Fatalf("tab = %v, want TabPassword", v.State.Form.Tab)
	}

	if err := tt.Click("请输入手机号或老虎账号"); err != nil {
		t.Fatalf("focus account input: %v", err)
	}
	tt.Type("player@example.test")
	tt.Frame()

	if err := tt.Click("请输入密码"); err != nil {
		t.Fatalf("focus password input: %v", err)
	}
	tt.Type("secret-pass")
	tt.Frame()

	// Password field should be masked by default and toggleable via accessible eye button.
	passNode, ok := tt.AccessByRole(ui.RoleTextField, "请输入密码")
	if !ok || !passNode.Password {
		t.Fatalf("password input should be masked by default: ok=%v node=%+v", ok, passNode)
	}
	if err := tt.Click("显示密码"); err != nil {
		t.Fatalf("click show password: %v", err)
	}
	tt.Frame()
	passNode, ok = tt.AccessByRole(ui.RoleTextField, "请输入密码")
	if !ok || passNode.Password {
		t.Fatalf("password input should unmask after toggle: ok=%v node=%+v", ok, passNode)
	}
	if err := tt.Click("隐藏密码"); err != nil {
		t.Fatalf("click hide password: %v", err)
	}
	tt.Frame()

	// Render optional preview frame for visual inspection when requested.
	if outDir := os.Getenv("ODDWARD_LOGIN_PREVIEW_OUT"); outDir != "" {
		if err := os.MkdirAll(outDir, 0o755); err == nil {
			if f, err := os.Create(filepath.Join(outDir, "login-password.png")); err == nil {
				_ = png.Encode(f, tt.Image())
				_ = f.Close()
			}
		}
	}

	if err := tt.Click("登录"); err != nil {
		t.Fatalf("click login: %v", err)
	}
	if len(emitted) != 1 || emitted[0].Kind != "login_password" || emitted[0].Account != "player@example.test" || emitted[0].Password != "secret-pass" || !emitted[0].Remember {
		t.Fatalf("login_password mismatch: count=%d kind=%v", len(emitted), emitted)
	}
	if v.State.Form.Account != "" || v.State.Form.Password != "" {
		t.Fatal("submitted account/password not cleared from memory")
	}
}

func TestPasswordLoginPasteWholeLine(t *testing.T) {
	var submitted []loginui.Event
	v := NewViewShell(func(fx state.Effect) {
		if fx.Kind == state.EffectEmitEvent {
			submitted = append(submitted, fx.Event)
		}
	})
	m := fixturePhone()
	m.CanPassword = true
	v.OverlayMode = true
	v.ApplyModel(m)
	tt := ui.NewTester(v.View, 1280, 720)
	tt.Frame()
	if err := tt.Click("密码登录"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	const phone = "13800138000"
	const password = " demo-pass8 "
	if err := tt.Click("请输入手机号"); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboard(phone + "\r\n")
	tt.Key(ui.Ctrl, ui.KeyV)
	tt.Frame()
	if err := tt.Click("请输入密码"); err != nil {
		t.Fatal(err)
	}
	tt.Type("old")
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.SetClipboard(password + "\n")
	tt.Key(ui.Ctrl, ui.KeyV)
	tt.Frame()
	if field, ok := tt.AccessByRole(ui.RoleTextField, "请输入密码"); !ok || !field.Password || field.Bounds.W <= 0 {
		t.Fatal("粘贴后密码框应可见且保持掩码")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(submitted) != 1 || submitted[0].Kind != "login_password" {
		t.Fatal("回车应只提交一次密码登录")
	}
	if submitted[0].Password != password {
		t.Error("整行粘贴改变了密码中的空格或引入了换行")
	}
	if submitted[0].Account != phone {
		t.Error("整行粘贴改变了手机号")
	}
	if v.State.Form.Password != "" || v.passwordSig.Peek() != "" {
		t.Error("提交后应立即清空密码")
	}
}

func TestPasswordSMSFallbackView(t *testing.T) {
	var events []loginui.Event
	v := NewViewShell(func(fx state.Effect) {
		if fx.Kind == state.EffectEmitEvent {
			events = append(events, fx.Event)
		}
	})
	m := fixturePhone()
	m.CanPassword = true
	m.CanAccountPassword = true
	v.HighContrastOverride = boolPtr(false)
	v.ApplyModel(m)
	tt := ui.NewTester(v.View, cardWidth, cardHeight)
	const scale = 2
	tt.SetScale(scale)
	const phone = "13800000000"
	v.Dispatch(state.Event{Kind: state.EvSelectTab, Tab: state.TabPassword})
	v.Dispatch(state.Event{Kind: state.EvSetAccount, Text: phone})
	v.Dispatch(state.Event{Kind: state.EvSetPassword, Text: "synthetic-pass"})
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	saveLoginFrame(t, tt, "01-password.png")
	if err := tt.Click("登录"); err != nil {
		t.Fatal(err)
	}
	m.Busy, m.CanSendSMS = true, false
	v.ApplyModel(m)
	tt.Frame()
	m.Busy, m.CanSendSMS = false, true
	m.SwitchToSMS = true
	m.Status = "请使用短信验证码完成安全校验。"
	v.ApplyModel(m)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if len(events) != 1 || events[0].Kind != "login_password" || v.phoneSig.Peek() != phone || v.passwordSig.Peek() != "" {
		t.Fatal("切页应保留手机号，清空密码，等待用户发送短信")
	}
	button, ok := tt.AccessByRole(ui.RoleButton, "发送验证码")
	if !ok || button.Bounds.W <= 0 || button.Bounds.Y+button.Bounds.H > cardHeight || !tt.HasText(m.Status) {
		t.Fatal("短信校验提示和发送按钮应出现在登录卡片内")
	}
	tab, ok := tt.AccessByRole(ui.RoleTab, "短信验证码")
	if !ok {
		t.Fatal("缺少短信验证码标签")
	}
	// 在标签左侧留白处采样，避开文字和圆角。
	bg := tt.Image().RGBAAt(int((tab.Bounds.X+16)*scale), int((tab.Bounds.Y+tab.Bounds.H/2)*scale))
	if bg.R != colTabActiveBg.R || bg.G != colTabActiveBg.G || bg.B != colTabActiveBg.B {
		t.Fatal("切换后应高亮短信验证码标签")
	}
	saveLoginFrame(t, tt, "02-sms-check.png")
	if err := tt.Click("发送验证码"); err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[1].Kind != "send_sms" || events[1].Phone != phone {
		t.Fatal("点击发送验证码应只提交一次本次登录的手机号")
	}
	m.SwitchToSMS, m.CanSendSMS = false, false
	m.SMSLabel = "58 秒后重发"
	m.Status = "验证码已发送，请查收短信。"
	v.ApplyModel(m)
	tt.Frame()
	if err := tt.Click("请输入验证码"); err != nil {
		t.Fatal(err)
	}
	tt.Type("123456")
	tt.Frame()
	saveLoginFrame(t, tt, "03-sms-code.png")
	if err := tt.Click("登录"); err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || events[2].Kind != "login_phone" || events[2].Phone != phone || events[2].Captcha != "123456" {
		t.Fatal("校验页应使用短信验证码登录")
	}
}

func TestLoginLocale(t *testing.T) {
	v := NewViewShell(func(state.Effect) {})
	v.ApplyModel(fixturePhone())
	tt := ui.NewTester(v.View, 420, 520)
	defer tt.SetLocale("")
	for _, lang := range []struct{ tag, label string }{{"en", "Sign in"}, {"ja", "ログイン"}, {"ko", "로그인"}, {"zh-Hant", "登入"}, {"zh-Hans", "登录"}} {
		tt.SetLocale(lang.tag)
		tt.Advance(time.Second)
		if _, ok := tt.AccessByRole(ui.RoleButton, lang.label); !ok {
			t.Fatalf("%s 缺少登录按钮 %v", lang.tag, tt.Texts())
		}
		if out := os.Getenv("ODDWARD_STATION_OUT"); out != "" {
			f, err := os.Create(filepath.Join(out, "login-"+lang.tag+".png"))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestLoginFailureLocale(t *testing.T) {
	v := NewViewShell(func(state.Effect) {})
	m := fixturePhone()
	m.Status = "发送过于频繁，请稍后重试。"
	v.ApplyModel(m)
	tt := ui.NewTester(v.View, 420, 520)
	defer tt.SetLocale("")
	tt.SetLocale("en")
	tt.Advance(time.Second)
	if !tt.HasText("Too many requests. Try again later.") {
		t.Errorf("登录提示未翻译 %v", tt.Texts())
	}
}

func TestLoginDarkSurface(t *testing.T) {
	v := NewViewShell(func(state.Effect) {})
	v.ApplyModel(fixturePhone())
	tt := ui.NewTester(v.View, 420, 520)
	tt.Advance(time.Second)
	r, g, b, _ := tt.Image().At(30, 280).RGBA()
	if b <= r || g > 0x5000 {
		t.Fatalf("登录背景应使用深蓝色 %x %x %x", r, g, b)
	}
}
