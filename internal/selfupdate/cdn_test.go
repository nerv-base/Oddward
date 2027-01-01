// SPDX-License-Identifier: GPL-3.0-or-later

package selfupdate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nerv-base/Oddward/internal/buildinfo"
	"github.com/nerv-base/Oddward/internal/netcfg"
)

const (
	cdnLatest    = "https://dl.oddward.org/updates/latest.json"
	githubLatest = "https://github.com/nerv-base/Oddward/releases/latest/download/"
)

type cdnRelease struct {
	manifest      Manifest
	url           string
	envelope, pkg []byte
}

func cdnFixture(t *testing.T) (*Updater, *fakeGitHub, cdnRelease) {
	t.Helper()
	_, l := installed(t, "1.0.0")
	m, _, _, pkg := release(t, "1.1.0", appFiles("1.1.0"))
	m.Repository = buildinfo.Repository
	_, priv := testKey()
	data, sig, err := Sign(priv, m)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := json.Marshal(map[string]string{"manifest": string(data), "signature": string(sig)})
	if err != nil {
		t.Fatal(err)
	}
	gh := &fakeGitHub{assets: map[string][]byte{githubLatest + ManifestAsset: data, githubLatest + SignatureAsset: sig}}
	u := newUpdater(t, l, gh)
	u.Repository = buildinfo.Repository
	url := "https://dl.oddward.org/releases/v1.1.0/" + m.Package.SHA256 + "/oddward-1.1.0-app.zip"
	return u, gh, cdnRelease{m, url, envelope, pkg}
}

func TestCDNCheckAndStageWithoutGitHub(t *testing.T) {
	u, gh, release := cdnFixture(t)
	gh.assets = map[string][]byte{cdnLatest: release.envelope, release.url: release.pkg}
	got, newer, err := u.Check(t.Context())
	if err != nil || !newer || got.Version != release.manifest.Version {
		t.Fatalf("检查更新: %v %v %v, 请求 %v", got.Version, newer, err, gh.requests)
	}
	if _, err := u.Stage(t.Context(), got, nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(gh.requests, []string{cdnLatest, release.url}) {
		t.Fatal(gh.requests)
	}
}

func TestCDNCheckRetriesWholeSignedPair(t *testing.T) {
	u, gh, release := cdnFixture(t)
	// 只改正文，清单字段、签名格式和包摘要仍然合法。
	gh.assets[cdnLatest] = bytes.ReplaceAll(release.envelope, []byte("修复若干问题"), []byte("篡改"))
	gh.assets[cdnLatest+"?mirror=global"] = release.envelope
	want := []string{cdnLatest, cdnLatest + "?mirror=global"}
	if got, _, err := u.Check(t.Context()); err != nil || got.Notes != release.manifest.Notes || !slices.Equal(gh.requests, want) {
		t.Fatalf("全球线路: %v, 请求 %v", err, gh.requests)
	}
	gh.requests = nil
	gh.assets[cdnLatest+"?mirror=global"] = gh.assets[cdnLatest]
	want = append(want, githubLatest+ManifestAsset, githubLatest+SignatureAsset)
	if got, _, err := u.Check(t.Context()); err != nil || got.Notes != release.manifest.Notes || !slices.Equal(gh.requests, want) {
		t.Fatalf("GitHub 回退: %v, 请求 %v", err, gh.requests)
	}
	gh.assets[githubLatest+SignatureAsset] = []byte("bad")
	if _, _, err := u.Check(t.Context()); err == nil {
		t.Fatal("所有来源均无有效签名时仍接受更新")
	}
}

func TestCDNStageDiscardsCorruptPackageBeforeFallback(t *testing.T) {
	u, gh, release := cdnFixture(t)
	source := "https://github.com/nerv-base/Oddward/releases/download/v1.1.0/oddward-1.1.0-app.zip"
	gh.assets[release.url] = make([]byte, len(release.pkg))
	gh.assets[release.url+"?mirror=global"] = release.pkg[:1]
	gh.assets[source] = release.pkg
	want := []string{release.url, release.url + "?mirror=global", source}
	if _, err := u.Stage(t.Context(), release.manifest, nil); err != nil || !slices.Equal(gh.requests, want) {
		t.Fatalf("回退: %v, 请求 %v", err, gh.requests)
	}
	if files, err := os.ReadDir(filepath.Join(u.Layout.Root, updatesDir)); err != nil || len(files) != 0 {
		t.Fatalf("临时文件: %v %v", files, err)
	}
}

func TestCDNCancellationStopsFallback(t *testing.T) {
	u, gh, release := cdnFixture(t)
	gh.assets[release.url] = release.pkg[:1]
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, err := u.Stage(ctx, release.manifest, func(int64, int64) { cancel() })
	if !errors.Is(err, context.Canceled) || !slices.Equal(gh.requests, []string{release.url}) {
		t.Fatalf("中止: %v, 请求 %v", err, gh.requests)
	}
}

func TestCDNRespectsLiveMirrorPreference(t *testing.T) {
	u, _, release := cdnFixture(t)
	settings := netcfg.Default()
	network := netcfg.New(settings, nil)
	u.HTTP = network.Client(0)
	for _, mirror := range []bool{false, true, false} {
		settings.Mirror = mirror
		if err := network.Set(settings); err != nil {
			t.Fatal(err)
		}
		check, download := cdnLatest, release.url
		if mirror {
			check = githubLatest + ManifestAsset
			download = "https://github.com/nerv-base/Oddward/releases/download/v1.1.0/oddward-1.1.0-app.zip"
		}
		if u.CheckURL() != check || u.packageURLs(release.manifest)[0] != download {
			t.Fatalf("镜像开关 %v 未生效", mirror)
		}
	}
}
