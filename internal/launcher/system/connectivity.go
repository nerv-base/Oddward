// SPDX-License-Identifier: GPL-3.0-or-later

package system

import (
	"context"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/nerv-base/Oddward/internal/buildinfo"
	"github.com/nerv-base/Oddward/internal/launcherfiles"
	"github.com/nerv-base/Oddward/internal/news"
	"github.com/nerv-base/Oddward/internal/selfupdate"
)

// connectivityTargets 返回四个被诊断服务的官方公开 HTTPS 地址，
// 顺序固定为资源、公告、更新、塔吉多。
func connectivityTargets(client *http.Client) [4]string {
	updater := selfupdate.Updater{HTTP: client, Repository: buildinfo.Repository}
	return [4]string{
		launcherfiles.VersionURL,
		news.OfficialOrigin,
		updater.CheckURL(),
		news.TajiduoAPIOrigin,
	}
}

// CheckConnectivity 由用户点击触发，只探测官方公开 HTTPS 站点是否可达。
func CheckConnectivity(ctx context.Context, client *http.Client) [4]bool {
	return checkConnectivityTargets(ctx, client, connectivityTargets(client))
}

// connectivityProbeTimeout 是单个服务的探测限时，只回答「能否连上」，
// 不等待对方把内容发完。
const connectivityProbeTimeout = 8 * time.Second

// checkConnectivityTargets 对给定目标执行无凭据探测：并发发出 HEAD 请求，
// 禁止重定向、不带 Cookie 与 Authorization、不读正文。每个服务独立限时，
// 单个慢服务不会拖累其余结果；结果下标与目标下标一一对应。
func checkConnectivityTargets(ctx context.Context, client *http.Client, targets [4]string) [4]bool {
	var results [4]bool
	if client == nil {
		return results
	}
	// 复制客户端而不是改动调用方注入的那一个：去掉 Cookie 罐，固定不跟随
	// 重定向，保留调用方配置的传输层（代理与镜像）。
	probe := *client
	probe.Jar = nil
	probe.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	var wg sync.WaitGroup
	for i, target := range targets {
		wg.Add(1)
		go func(index int, target string) {
			defer wg.Done()
			if ctx.Err() != nil {
				return
			}
			results[index] = probeService(ctx, &probe, target)
		}(i, target)
	}
	wg.Wait()
	return results
}

// probeService 报告单个目标是否可达。地址必须是 HTTPS 且不带凭据；
// 解析失败、非 HTTPS 或带用户信息的地址一律不发出请求。
// 对方有 HTTP 回应即视为可达（含 3xx、4xx，它们说明链路是通的），
// 5xx 与连接失败、超时都算不可达。
func probeService(ctx context.Context, client *http.Client, target string) bool {
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, connectivityProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, u.String(), nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	// 只看状态码：正文一律不读，直接关闭。
	_ = resp.Body.Close()
	return resp.StatusCode < http.StatusInternalServerError
}
