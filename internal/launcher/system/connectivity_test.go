// SPDX-License-Identifier: GPL-3.0-or-later

package system

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeProbeTransport 按主机名给出预设响应，记录收到的每个请求，
// 测试因此不会访问任何真实站点。
type fakeProbeTransport struct {
	mu       sync.Mutex
	requests []*http.Request
	status   map[string]int
	fail     map[string]error
	hang     map[string]time.Duration
	bodies   []*countingBody
}

func newFakeProbeTransport() *fakeProbeTransport {
	return &fakeProbeTransport{
		status: map[string]int{},
		fail:   map[string]error{},
		hang:   map[string]time.Duration{},
	}
}

func (f *fakeProbeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	f.requests = append(f.requests, r.Clone(context.Background()))
	host := r.URL.Host
	status, hasStatus := f.status[host]
	err, hasErr := f.fail[host]
	wait, hasHang := f.hang[host]
	f.mu.Unlock()

	if hasHang {
		select {
		case <-time.After(wait):
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
	}
	if hasErr {
		return nil, err
	}
	if !hasStatus {
		status = http.StatusOK
	}
	body := &countingBody{Reader: strings.NewReader("官方响应正文")}
	f.mu.Lock()
	f.bodies = append(f.bodies, body)
	f.mu.Unlock()
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Proto:      "HTTP/1.1",
		ProtoMajor: 1,
		ProtoMinor: 1,
		Header:     http.Header{},
		Body:       body,
		Request:    r,
	}, nil
}

func (f *fakeProbeTransport) seen() []*http.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]*http.Request, len(f.requests))
	copy(out, f.requests)
	return out
}

func (f *fakeProbeTransport) readBodies() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	reads := 0
	for _, b := range f.bodies {
		reads += b.reads
	}
	return reads
}

func (f *fakeProbeTransport) openBodies() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	open := 0
	for _, b := range f.bodies {
		if !b.closed {
			open++
		}
	}
	return open
}

// countingBody 统计正文被读取的次数，用来证明探测不读正文。
type countingBody struct {
	io.Reader
	reads  int
	closed bool
}

func (b *countingBody) Read(p []byte) (int, error) {
	b.reads++
	return b.Reader.Read(p)
}

func (b *countingBody) Close() error {
	b.closed = true
	return nil
}

// probeHosts 用一批本地假主机替换官方地址，顺序与产品一致。
func probeHosts() ([4]string, [4]string) {
	names := [4]string{"res.invalid", "news.invalid", "update.invalid", "tajiduo.invalid"}
	targets := [4]string{}
	for i, name := range names {
		targets[i] = "https://" + name + "/probe"
	}
	return names, targets
}

// TestCheckConnectivityReportsServicesInFixedOrder 固定结果顺序为
// 资源、公告、更新、塔吉多，且服务有回应即算连通、5xx 算不可用。
func TestCheckConnectivityReportsServicesInFixedOrder(t *testing.T) {
	names, targets := probeHosts()
	fake := newFakeProbeTransport()
	fake.status[names[0]] = http.StatusOK
	fake.status[names[1]] = http.StatusNotFound // 服务回应了，只是没有这个路径
	fake.status[names[2]] = http.StatusServiceUnavailable
	fake.status[names[3]] = http.StatusOK

	got := checkConnectivityTargets(context.Background(), &http.Client{Transport: fake}, targets)
	want := [4]bool{true, true, false, true}
	if got != want {
		t.Fatalf("CheckConnectivity = %v, want %v", got, want)
	}

	seen := fake.seen()
	if len(seen) != 4 {
		t.Fatalf("发出 %d 个请求, want 4", len(seen))
	}
	asked := map[string]bool{}
	for _, r := range seen {
		asked[r.URL.Host] = true
		if r.URL.Scheme != "https" {
			t.Errorf("%s 使用了非 HTTPS 方案", r.URL)
		}
	}
	for _, name := range names {
		if !asked[name] {
			t.Errorf("没有探测 %s", name)
		}
	}
}

// TestCheckConnectivityDoesNotFollowRedirects 证明探测不跟随重定向：
// 跳转目标一次都不能被请求。
func TestCheckConnectivityDoesNotFollowRedirects(t *testing.T) {
	_, targets := probeHosts()
	hop := &redirectingTransport{next: "https://elsewhere.invalid/landed"}
	client := &http.Client{Transport: hop}

	got := checkConnectivityTargets(context.Background(), client, targets)
	if !got[0] {
		t.Fatalf("302 表示服务可达, 却报告不可达: %v", got)
	}
	if hop.followed != 0 {
		t.Fatalf("跟随了 %d 次重定向, want 0", hop.followed)
	}
}

// redirectingTransport 对每个请求都回 302，统计跟随次数。
type redirectingTransport struct {
	next     string
	followed int
	mu       sync.Mutex
}

func (h *redirectingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	h.mu.Lock()
	if r.URL.Host == "elsewhere.invalid" {
		h.followed++
	}
	h.mu.Unlock()
	return &http.Response{
		StatusCode: http.StatusFound,
		Status:     "302 Found",
		Proto:      "HTTP/1.1",
		ProtoMajor: 1,
		ProtoMinor: 1,
		Header:     http.Header{"Location": []string{h.next}},
		Body:       io.NopCloser(strings.NewReader("")),
		Request:    r,
	}, nil
}

// TestCheckConnectivitySendsNoCredentialsAndReadsNoBody 证明探测不携带
// 凭据、不读正文，并关闭响应体。
func TestCheckConnectivitySendsNoCredentialsAndReadsNoBody(t *testing.T) {
	_, targets := probeHosts()
	fake := newFakeProbeTransport()
	jar := &recordingJar{}
	client := &http.Client{Transport: fake, Jar: jar}

	if got := checkConnectivityTargets(context.Background(), client, targets); got != [4]bool{true, true, true, true} {
		t.Fatalf("CheckConnectivity = %v, want 全 true", got)
	}

	seen := fake.seen()
	if len(seen) != 4 {
		t.Fatalf("发出 %d 个请求, want 4", len(seen))
	}
	for _, r := range seen {
		if r.Method != http.MethodHead {
			t.Errorf("%s 使用 %s, want HEAD", r.URL, r.Method)
		}
		if got := r.Header.Get("Cookie"); got != "" {
			t.Errorf("%s 携带了 Cookie: %q", r.URL, got)
		}
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("%s 携带了 Authorization: %q", r.URL, got)
		}
		if r.URL.User != nil {
			t.Errorf("%s 的地址里带凭据", r.URL)
		}
	}
	if jar.sent != 0 {
		t.Fatalf("客户端 Cookie 罐参与了 %d 次请求, want 0", jar.sent)
	}
	if reads := fake.readBodies(); reads != 0 {
		t.Fatalf("读取了 %d 次正文, want 0", reads)
	}
	if open := fake.openBodies(); open != 0 {
		t.Fatalf("有 %d 个响应体没有关闭", open)
	}
}

// recordingJar 记录有没有请求经过 Cookie 罐。
type recordingJar struct {
	mu   sync.Mutex
	sent int
}

func (j *recordingJar) SetCookies(u *url.URL, cookies []*http.Cookie) {}

func (j *recordingJar) Cookies(u *url.URL) []*http.Cookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.sent++
	return []*http.Cookie{{Name: "session", Value: "synthetic-secret"}}
}

// TestCheckConnectivityStopsOnTimeout 证明慢服务在限时内返回不可达，
// 不拖累其它服务。
func TestCheckConnectivityStopsOnTimeout(t *testing.T) {
	names, targets := probeHosts()
	fake := newFakeProbeTransport()
	fake.hang[names[2]] = time.Minute

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	done := make(chan [4]bool, 1)
	go func() { done <- checkConnectivityTargets(ctx, &http.Client{Transport: fake}, targets) }()

	select {
	case got := <-done:
		want := [4]bool{true, true, false, true}
		if got != want {
			t.Fatalf("CheckConnectivity = %v, want %v", got, want)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("探测没有在限时内返回")
	}
}

// TestCheckConnectivityReportsTransportFailure 证明连接失败只影响
// 对应服务。
func TestCheckConnectivityReportsTransportFailure(t *testing.T) {
	names, targets := probeHosts()
	fake := newFakeProbeTransport()
	fake.fail[names[3]] = errors.New("synthetic dial failure")

	got := checkConnectivityTargets(context.Background(), &http.Client{Transport: fake}, targets)
	want := [4]bool{true, true, true, false}
	if got != want {
		t.Fatalf("CheckConnectivity = %v, want %v", got, want)
	}
}

// TestCheckConnectivityRefusesNonHTTPSOrCredentialedTargets 证明非
// HTTPS、带凭据或无法解析的目标不会被请求。
func TestCheckConnectivityRefusesNonHTTPSOrCredentialedTargets(t *testing.T) {
	fake := newFakeProbeTransport()
	targets := [4]string{
		"http://plain.invalid/probe",
		"https://user:secret@credentialed.invalid/probe",
		"://broken",
		"https://ok.invalid/probe",
	}

	got := checkConnectivityTargets(context.Background(), &http.Client{Transport: fake}, targets)
	want := [4]bool{false, false, false, true}
	if got != want {
		t.Fatalf("CheckConnectivity = %v, want %v", got, want)
	}
	if len(fake.seen()) != 1 || fake.seen()[0].URL.Host != "ok.invalid" {
		t.Fatalf("被拒绝的目标也发出了请求: %v", fake.seen())
	}
}

// TestCheckConnectivityTargetsAreOfficialPublicHTTPS 证明产品使用的四个
// 探测地址都是官方公开 HTTPS 站点，顺序为资源、公告、更新、塔吉多。
func TestCheckConnectivityTargetsAreOfficialPublicHTTPS(t *testing.T) {
	targets := connectivityTargets(&http.Client{})
	// 顺序：资源、公告、更新、塔吉多。
	wantHosts := [4]string{"yhcdn1.wmupd.com", "yh.wanmei.com", "dl.oddward.org", "bbs-api.tajiduo.com"}
	for i, raw := range targets {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("第 %d 个目标无法解析: %v", i, err)
		}
		if u.Scheme != "https" {
			t.Errorf("第 %d 个目标 %q 不是 HTTPS", i, raw)
		}
		if u.User != nil {
			t.Errorf("第 %d 个目标 %q 带凭据", i, raw)
		}
		if u.RawQuery != "" || u.Fragment != "" {
			t.Errorf("第 %d 个目标 %q 带查询串或片段", i, raw)
		}
		if u.Host != wantHosts[i] {
			t.Errorf("第 %d 个目标主机 = %s, want %s", i, u.Host, wantHosts[i])
		}
	}
}

// TestCheckConnectivityUsesCallerContext 证明调用方取消后不再探测。
func TestCheckConnectivityUsesCallerContext(t *testing.T) {
	_, targets := probeHosts()
	fake := newFakeProbeTransport()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if got := checkConnectivityTargets(ctx, &http.Client{Transport: fake}, targets); got != [4]bool{} {
		t.Fatalf("已取消的上下文仍报告连通: %v", got)
	}
	if len(fake.seen()) != 0 {
		t.Fatalf("已取消的上下文仍发出了 %d 个请求", len(fake.seen()))
	}
}
