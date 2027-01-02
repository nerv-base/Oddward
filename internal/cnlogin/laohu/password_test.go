// SPDX-License-Identifier: GPL-3.0-or-later

package laohu

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/nerv-base/Oddward/internal/cnlogin/ecb"
)

func TestLoginPasswordWireFormatAndEncryption(t *testing.T) {
	clock := &fakeClock{testTime}
	const testPassword = "synthetic-password-123"
	const testEmail = "player@example.test"

	var sawPhoneLogin, sawEmailLogin bool
	c := newTestClient(t, clock, func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" || r.URL.Host != "user.laohu.com" {
			t.Fatalf("unexpected endpoint %s", r.URL)
		}
		if r.Header.Get("User-Agent") != "" {
			t.Fatalf("unexpected User-Agent on %s", r.URL.Path)
		}
		switch r.URL.Path {
		case "/m/newApi/initConfig":
			return response(200, `{"code":0,"result":{"loginOptionConfig":[0,92]}}`), nil
		case "/openApi/secureLogin":
			if r.Method != "POST" || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
				t.Fatalf("wrong method/content-type: %s %s", r.Method, r.Header.Get("Content-Type"))
			}
			body, _ := io.ReadAll(r.Body)
			v, err := url.ParseQuery(string(body))
			if err != nil {
				t.Fatal(err)
			}
			if v.Encode() != string(body) {
				t.Fatal("form body must be sorted")
			}
			if v.Get("areaCodeId") != "" || v.Get("type") != "" || v.Get("osType") != "" {
				t.Fatalf("unexpected SMS/validate fields in secureLogin: %v", v)
			}
			if _, ok := v["adm"]; !ok {
				t.Fatal("adm field missing")
			}
			// Verify signature matches protocol MD5(sorted values + ChannelAppKey).
			fields := make(map[string]string, len(v))
			for k := range v {
				fields[k] = v.Get(k)
			}
			if got, want := v.Get("sign"), SignParameters(fields, testConfig().ChannelAppKey); got != want {
				t.Fatalf("sign = %q, want %q", got, want)
			}
			// Verify username and password are raw UTF-8 encrypted with AES-128-ECB under ChannelAppKey[16:].
			dec := func(enc string) string {
				cipher, err := base64.StdEncoding.DecodeString(enc)
				if err != nil {
					t.Fatalf("base64 decode: %v", err)
				}
				plain, err := ecb.Decrypt([]byte(testConfig().ChannelAppKey[16:]), cipher)
				if err != nil {
					t.Fatalf("ecb decrypt: %v", err)
				}
				return string(plain)
			}
			user := dec(v.Get("username"))
			pass := dec(v.Get("password"))
			if pass != testPassword {
				t.Fatalf("decrypted password = %q, want %q", pass, testPassword)
			}
			switch user {
			case testPhone:
				sawPhoneLogin = true
			case testEmail:
				sawEmailLogin = true
			default:
				t.Fatalf("unexpected decrypted username %q", user)
			}
			return response(200, channelJSON), nil
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
			return nil, nil
		}
	})

	if err := c.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !c.SupportsSMS() || !c.SupportsPassword() || !c.SupportsAccountPassword() {
		t.Fatal("expected SMS, password, and Laohu account password support")
	}

	ch1, err := c.LoginPassword(context.Background(), testPhone, testPassword)
	if err != nil {
		t.Fatalf("phone password login failed: %v", err)
	}
	defer ch1.Zero()
	if string(ch1.UID) != "42" || string(ch1.Token) != "synthetic-token" {
		t.Fatalf("unexpected channel identity")
	}

	ch2, err := c.LoginPassword(context.Background(), testEmail, testPassword)
	if err != nil {
		t.Fatalf("email password login failed: %v", err)
	}
	defer ch2.Zero()
	if !sawPhoneLogin || !sawEmailLogin {
		t.Fatalf("missing logins: phone=%v email=%v", sawPhoneLogin, sawEmailLogin)
	}
}

func TestLoginPasswordValidationAndRiskControlCodes(t *testing.T) {
	calls := 0
	var nextBody string
	c := newTestClient(t, &fakeClock{testTime}, func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Path == "/m/newApi/initConfig" {
			return response(200, `{"code":0,"result":{"loginOptionConfig":[92]}}`), nil
		}
		return response(200, nextBody), nil
	})

	_, err := c.LoginPassword(context.Background(), testPhone, "secret123")
	assertPhase(t, err, PhaseNotInitialized)
	if calls != 0 {
		t.Fatal("network called before init")
	}
	if err := c.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !c.SupportsPassword() || c.SupportsAccountPassword() {
		t.Fatal("option [92] should allow phone password but not non-phone account")
	}

	// Client-side validation must reject invalid inputs before touching the network.
	_, err = c.LoginPassword(context.Background(), "", "secret123")
	assertPhase(t, err, PhaseInvalidAccount)
	_, err = c.LoginPassword(context.Background(), "player@example.test", "secret123")
	assertPhase(t, err, PhaseInvalidMainlandPhone)
	_, err = c.LoginPassword(context.Background(), testPhone, "12345")
	assertPhase(t, err, PhaseInvalidPassword)
	if calls != 1 {
		t.Fatalf("invalid inputs triggered network: calls=%d", calls)
	}

	// Risk-control / account-state codes must map cleanly without retrying or leaking secrets.
	for _, tc := range []struct {
		body  string
		phase Phase
	}{
		{`{"code":12102,"message":"realname"}`, PhaseRealNameRequired},
		{`{"code":12103,"message":"forbid"}`, PhasePasswordAccountForbidden},
		{`{"code":12104,"message":"facial"}`, PhasePasswordVerificationRequired},
		{`{"code":12107,"message":"secure auth","result":{"cellphone":"13800138000"}}`, PhasePasswordSecurityCheckRequired},
		{`{"code":12108,"message":"bind phone"}`, PhasePasswordBindPhoneRequired},
		{`{"code":1001,"message":"账号异常，请使用短信验证码登陆"}`, PhasePasswordSMSRequired},
		{`{"code":1,"message":"为保障账号安全，请改用短信登陆"}`, PhasePasswordSecurityCheckRequired},
		{`{"code":1,"message":"账号安全提示，请使用短信登录"}`, PhasePasswordSecurityCheckRequired},
		{`{"code":1,"message":"账号或密码错误"}`, PhasePasswordLoginRejected},
		{`{"code":1,"message":"为保障账号安全，请稍后再登录"}`, PhasePasswordLoginRejected},
		{`{"code":1002,"message":"wrong password 13800138000"}`, PhasePasswordLoginRejected},
	} {
		before := calls
		nextBody = tc.body
		_, err := c.LoginPassword(context.Background(), testPhone, "secret123")
		assertPhase(t, err, tc.phase)
		if calls != before+1 {
			t.Fatalf("risk-control response was retried for %s", tc.phase)
		}
		if strings.Contains(err.Error(), "13800138000") || strings.Contains(err.Error(), "secret123") {
			t.Fatalf("error leaked secret: %v", err)
		}
		var le *Error
		if err != nil {
			le = err.(*Error)
			if strings.Contains(le.Message(), "13800138000") || strings.Contains(le.Message(), "secret123") {
				t.Fatalf("message leaked secret: %s", le.Message())
			}
		}
	}
}

func TestPasswordLoginFailureMessages(t *testing.T) {
	for _, tc := range []struct {
		name  string
		body  string
		phase Phase
	}{
		{"request", `{"code":400,"message":"synthetic rejection"}`, PhaseServerRejected},
		{"sms", `{"code":1001,"message":"请使用短信验证码登录"}`, PhasePasswordSMSRequired},
		{"verification", `{"code":12104,"message":"请使用短信验证码登录"}`, PhasePasswordVerificationRequired},
		{"html", `<html>error</html>`, PhaseInvalidResponse},
		{"missing-code", `{"result":{}}`, PhaseInvalidResponse},
		{"missing-token", `{"code":0,"result":{"userId":42}}`, PhaseInvalidResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id, err := ParsePasswordChannelIdentity([]byte(tc.body))
			defer id.Zero()
			assertPhase(t, err, tc.phase)
			if len(id.UID) != 0 || len(id.Token) != 0 {
				t.Fatal("登录失败时不能返回账号身份")
			}
		})
	}
}

func TestMaskAccountSafeForStorage(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"13800138000", "138****8000"},
		{"player@example.com", "pl***er@example.com"},
		{"ab@example.com", "a***@example.com"},
		{"laohuuser99", "la***99"},
	} {
		got, err := MaskAccount(tc.in)
		if err != nil {
			t.Fatalf("MaskAccount(%q) error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("MaskAccount(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	// Very long digit-heavy email/account must never exceed 32 runes or expose 11 consecutive digits.
	got, err := MaskAccount("123456789012345@12345678901234567890.example.com")
	if err != nil {
		t.Fatalf("MaskAccount long digits: %v", err)
	}
	if utf8.RuneCountInString(got) > 32 || hasLongDigitRun(got) {
		t.Fatalf("unsafe masked account %q", got)
	}
}
