// SPDX-License-Identifier: GPL-3.0-or-later
package system

import (
	"bytes"
	"context"
	"crypto/md5"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nerv-base/Oddward/internal/database/dbtest"
	"github.com/nerv-base/Oddward/internal/gameinstall"
	"github.com/nerv-base/Oddward/internal/gameres"
	"github.com/nerv-base/Oddward/internal/launcher"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

func TestTagDelivery(t *testing.T) {
	for _, pre := range []bool{false, true} {
		t.Run(fmt.Sprintf("preload=%t", pre), func(t *testing.T) {
			ctx := context.Background()
			version := "1.0.0"
			if pre {
				version = "1.1.0"
			}
			file := func(path, data string) string {
				return fmt.Sprintf(`<Res filename="HT/Content/%s" md5="%x" filesize="%d"/>`, path, md5.Sum([]byte(data)), len(data))
			}
			xml := []byte(`<ResList tag="baseTag" version="` + version + `">` + file("Paks/a.pak", "old") +
				`<BaseVersion version="0.102.5" tag="MoviesTag"><ResList>` + file("Movies/login.usm", "movie") + file("Movies/FFMpeg_Mana/skip.usm", "skip") + `</ResList></BaseVersion>` +
				`<BaseVersion version="0.101.5" tag="ManageResTag"><ResList>` + file("Paks/extra.pak", "extra") + file("TagPatchPaks/ignored.pak", "skip") + `</ResList></BaseVersion></ResList>`)
			cfg := []byte(fmt.Sprintf(`<config><ResVersion>%s</ResVersion><BaseVerson><Res section="0.102" version="0.102.5" Tag="MoviesTag"/><Res section="0.101" version="0.101.5" Tag="ManageResTag"/></BaseVerson><Extra><listHash>%x</listHash></Extra></config>`, version, md5.Sum(xml)))
			archive := preloadSyntheticArchive(t, xml)
			movie := adapterObject([]byte("movie"))
			released := !pre
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/PC_150/Version/Windows/config.xml":
					if released {
						w.Write(cfg)
					} else {
						fmt.Fprintf(w, `<config><ResVersion>1.0.0</ResVersion><PreReleaseStatus>start</PreReleaseStatus><PreReleaseBranch>PC_150</PreReleaseBranch><PreReleaseVersion>1.1.0</PreReleaseVersion><Extra><listHash>%x</listHash></Extra></config>`, md5.Sum(xml))
					}
				case "/PC_150/Version/Windows/version/" + version + "/ResList.bin.zip":
					w.Write(archive)
				case fmt.Sprintf("/PC_150/Res/%c/%s", movie.MD5[0], movie):
					http.ServeContent(w, r, "movie", time.Time{}, bytes.NewReader([]byte("movie")))
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			b := NewGameDownloadBackend(dbtest.Open(t), t.TempDir(), nil, srv.Client(), "test")
			b.roots = []string{srv.URL}
			b.free = func(string) (int64, error) { return 8 << 30, nil }
			b.processes = func(context.Context) (downloadProcesses, error) { return downloadProcesses{}, nil }
			b.preloadQuery = func(context.Context, string, string) (gameDelivery, error) {
				return gameDelivery{Branch: "PC_150", ConfigResponse: downloadResponse{Root: srv.URL, URL: srv.URL + "/version/config.xml", Data: cfg}, XML: gameres.ManifestXML{ResList: xml}}, nil
			}
			root := preloadSystemBase(t, b)
			const content = "Client/WindowsNoEditor/HT/Content/"
			preloadSystemPut(t, root, content+"PatchPaks/notneed.data", []byte("Movies/FFMpeg/skip.mp4\n"))
			preloadSystemPut(t, root, content+"Paks/extra.pak", []byte("extra"))
			preloadSystemPut(t, root, content+"Movies/login.usm", []byte("stale"))
			req := launcher.DownloadRequest{Root: root, Kind: state.DownloadUpdate}
			run := func(kind state.EffectKind, want state.EventKind) state.Event {
				t.Helper()
				req.Effect = state.Effect{Kind: kind, Token: 1, Enabled: kind == state.EffectPreloadCheck}
				got := b.HandleDownload(ctx, req, nil)
				if got.Kind != want {
					t.Fatalf("effect %v got %v want %v: %s %s", kind, got.Kind, want, got.Message, got.Body)
				}
				return got
			}
			if pre {
				req.Kind = state.DownloadPreload
			} else {
				ev := run(state.EffectDownloadOfferPoll, state.DownloadOfferPolled)
				if !ev.HasTagUpdate || ev.Branch != "PC_150" {
					t.Errorf("missing same-version offer: tag=%v branch=%q", ev.HasTagUpdate, ev.Branch)
				}
			}
			run(state.EffectDownloadPlan, state.DownloadPlanned)
			p := b.getPlan(root)
			if len(p.plan.Targets) != 3 || len(p.transferTask().Transfers) != 1 {
				t.Fatalf("wanted base, existing extra and one movie download: %+v", p.plan.Targets)
			}
			var committed state.Event
			if !pre {
				// The user may have cleaned another resource since planning.
				preloadSystemPut(t, root, content+"PatchPaks/notneed.data", []byte("Movies/FFMpeg/skip.mp4\nMovies/login.usm"))
				if err := b.checkPlanBase(ctx, p); err == nil {
					t.Error("stale plan would reinstall a removed resource")
				}
				if failed := run(state.EffectDownloadRun, state.DownloadFailed); failed.Message != downloadMessage(gameinstall.ErrStaleState) {
					t.Fatal(failed.Message)
				}
				if b.getPlan(root) != nil {
					t.Fatal("安装基线失效后仍保留下载计划")
				}
				preloadSystemPut(t, root, content+"PatchPaks/notneed.data", []byte("Movies/FFMpeg/skip.mp4\n"))
				run(state.EffectDownloadPlan, state.DownloadPlanned)
			}
			if pre {
				run(state.EffectPreloadRun, state.PreloadStaged)
				released = true
				run(state.EffectPreloadCheck, state.PreloadAvailableToApply)
				committed = run(state.EffectPreloadApply, state.PreloadApplied)
			} else {
				run(state.EffectDownloadRun, state.DownloadVerified)
				committed = run(state.EffectDownloadCommit, state.DownloadCommitted)
			}
			rec, err := b.offerRecord(root)
			if err != nil || committed.Branch != "PC_150" || rec.TagVersions["MoviesTag"] != "0.102.5" || rec.TagVersions["ManageResTag"] != "0.101.5" || len(rec.Targets) != 3 {
				t.Errorf("published branch=%q tags=%v targets=%d err=%v", committed.Branch, rec.TagVersions, len(rec.Targets), err)
			}
			if got, err := os.ReadFile(filepath.Join(root, content+"Movies/login.usm")); err != nil || string(got) != "movie" {
				t.Fatalf("movie %q %v", got, err)
			}
			data, err := os.ReadFile(filepath.Join(root, "NTELauncher/UserData/Patcher/PatcherSDK/config.xml"))
			if err != nil || !bytes.Contains(data, []byte("MoviesTag")) || !bytes.Contains(data, []byte("ManageResTag")) {
				t.Errorf("official tag metadata missing %v: %s", err, data)
			}
			if ev := run(state.EffectDownloadOfferPoll, state.DownloadOfferPolled); ev.HasTagUpdate {
				t.Error("tag offer repeated after commit")
			}
			// The player removed the movie in-game after publication. Rechecking
			// must neither flag it as corrupt nor skip unrelated base resources.
			preloadSystemPut(t, root, content+"PatchPaks/notneed.data", []byte("Movies/FFMpeg/skip.mp4\nMovies/login.usm"))
			if err := os.Remove(filepath.Join(root, content+"Movies/login.usm")); err != nil {
				t.Fatal(err)
			}
			if _, _, _, err := b.preloadBase(ctx, root); err != nil {
				t.Errorf("cleanup unexpectedly disables preloading: %v", err)
			}
			req.Kind = state.DownloadUpdate
			run(state.EffectInstallVerify, state.InstallVerified)
			run(state.EffectDownloadPlan, state.DownloadPlanned)
			if p := b.getPlan(root); len(p.plan.Targets) != 2 {
				t.Fatalf("replanned excluded movie: %+v", p.plan.Targets)
			}
			if !pre {
				run(state.EffectDownloadRun, state.DownloadVerified)
				run(state.EffectDownloadCommit, state.DownloadCommitted)
				if ev := run(state.EffectDownloadOfferPoll, state.DownloadOfferPolled); ev.HasTagUpdate {
					t.Error("fully excluded tag caused endless update")
				}
			}
		})
	}
}

func TestGameEditionRoutes(t *testing.T) {
	ctx := context.Background()
	xml := []byte(fmt.Sprintf(`<ResList version="1.6.3" tag="baseTag"><Res filename="HT/Content/Paks/a.pak" md5="%x" filesize="3"/></ResList>`, md5.Sum([]byte("old"))))
	archive := preloadSyntheticArchive(t, xml)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/PC_160_FHD/Version/Windows/config.xml", "/PC_160_HD/Version/Windows/config.xml":
			fmt.Fprintf(w, `<config><ResVersion>1.6.3</ResVersion><Extra><listHash>%x</listHash></Extra></config>`, md5.Sum(xml))
		case "/PC_160_FHD/Version/Windows/version/1.6.3/ResList.bin.zip", "/PC_160_HD/Version/Windows/version/1.6.3/ResList.bin.zip":
			w.Write(archive)
		default:
			if r.Method == http.MethodHead {
				w.Header().Set("Content-Length", "3")
				return
			}
			t.Errorf("unexpected route %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	b := NewGameDownloadBackend(dbtest.Open(t), t.TempDir(), nil, srv.Client(), "test")
	b.roots = []string{srv.URL}
	b.free = func(string) (int64, error) { return 8 << 30, nil }
	b.processes = func(context.Context) (downloadProcesses, error) { return downloadProcesses{}, nil }
	for _, br := range []string{"", state.GameEditionHD} {
		root := t.TempDir()
		req := launcher.DownloadRequest{Root: root, Kind: state.DownloadInstall, Branch: br, Effect: state.Effect{Kind: state.EffectDownloadPlan}}
		ev := b.HandleDownload(ctx, req, nil)
		want := br
		if want == "" {
			want = state.GameEditionFHD
		}
		if ev.Kind != state.DownloadPlanned || b.getPlan(root).delivery.Branch != want {
			t.Errorf("fresh edition %q: event=%v message=%s", br, ev.Kind, ev.Message)
		}
	}
	root := officialInstallFixture(t)
	const patch = "Client/WindowsNoEditor/PatcherConfig/Patch_Windows.json"
	preloadSystemPut(t, root, patch, []byte(`{"appId":"1289","branchName":"PC_160_FHD","updateBranchName":"publish_Updata"}`))
	old := bytes.ReplaceAll(xml, []byte("1.6.3"), []byte("1.6.6"))
	const sdk = "NTELauncher/UserData/Patcher/PatcherSDK/"
	preloadSystemPut(t, root, sdk+"ResList.xml", old)
	preloadSystemPut(t, root, sdk+"config.xml", []byte(fmt.Sprintf(`<config><LocalBranch>PC_160_FHD</LocalBranch><ResVersion>1.6.6</ResVersion><Extra><listHash>%x</listHash></Extra></config>`, md5.Sum(old))))
	req := launcher.DownloadRequest{Root: root, Kind: state.DownloadUpdate, Branch: state.GameEditionHD}
	for _, step := range []struct {
		effect state.EffectKind
		want   state.EventKind
	}{
		{state.EffectInstallAdopt, state.InstallAdopted},
		{state.EffectDownloadPlan, state.DownloadPlanned},
		{state.EffectDownloadRun, state.DownloadVerified},
		{state.EffectDownloadCommit, state.DownloadCommitted},
	} {
		req.Effect = state.Effect{Kind: step.effect, Token: 1}
		if ev := b.HandleDownload(ctx, req, nil); ev.Kind != step.want {
			t.Fatalf("switch step %v got %v: %s", step.effect, ev.Kind, ev.Message)
		}
	}
	data, err := os.ReadFile(filepath.Join(root, patch))
	if err != nil || !bytes.Contains(data, []byte(state.GameEditionHD)) {
		t.Fatalf("bootstrap %s err=%v", data, err)
	}
	req.Effect.Kind = state.EffectDownloadOfferPoll
	req.Branch = ""
	if ev := b.HandleDownload(ctx, req, nil); ev.Branch != state.GameEditionHD || ev.CurrentVersion != "1.6.3" {
		t.Fatalf("post-switch poll: %+v", ev)
	}
}
