// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux

package session

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/nerv-base/Oddward/internal/cnlogin/accounts"
	"github.com/nerv-base/Oddward/internal/cnlogin/broker"
	"github.com/nerv-base/Oddward/internal/cnlogin/helperipc"
	"github.com/nerv-base/Oddward/internal/cnlogin/launch"
	"github.com/nerv-base/Oddward/internal/cnlogin/loginui"
	"github.com/nerv-base/Oddward/internal/cnlogin/runner"
	"github.com/nerv-base/Oddward/internal/process"
)

func writeLinuxSessionFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func linuxSessionFixture(t *testing.T) (prefix, root, helper string) {
	t.Helper()
	prefix = filepath.Join(t.TempDir(), "prefix 空格")
	root = filepath.Join(prefix, "drive_c", "Neverness To Everness")
	client := filepath.Join(root, "fhd", "Client")
	bin := filepath.Join(client, "WindowsNoEditor", "HT", "Binaries", "Win64")
	writeLinuxSessionFile(t, filepath.Join(bin, "HTGame.exe"), "game", 0o644)
	writeLinuxSessionFile(t, filepath.Join(root, "NTELauncher", "NTEGame.exe"), "launcher", 0o644)
	writeLinuxSessionFile(t, filepath.Join(root, "NTELauncher", "Config", "Config.ini"), "[General]\nOneAppId=1289\n", 0o644)
	writeLinuxSessionFile(t, filepath.Join(root, "NTELauncher", "WPGameClientSDK_64.dll"), "bridge", 0o644)
	writeLinuxSessionFile(t, filepath.Join(bin, "GameLauncher.config"), "C:/Neverness To Everness/NTELauncher/WPGameClientSDK_64.dll\r\n", 0o644)
	writeLinuxSessionFile(t, filepath.Join(root, "NTELauncher", "UserData", "Patcher", "fhd", "PatcherSDK", "config.xml"), "<config><ResVersion>1.6.9</ResVersion></config>", 0o644)
	patcherConfig := filepath.Join(root, "NTELauncher", "ResFilesM", "1289", "PatcherConfig")
	writeLinuxSessionFile(t, filepath.Join(patcherConfig, "PatcherPath.json"), "{}", 0o644)
	writeLinuxSessionFile(t, filepath.Join(patcherConfig, "fhd", "PatcherConfig.json"), `{"appId":"1289"}`, 0o644)
	helper = filepath.Join(t.TempDir(), "cnhelper.exe")
	writeLinuxSessionFile(t, helper, "fake helper", 0o600)
	return prefix, root, helper
}

func TestPrepareLinuxRejectsMissingPatcherConfig(t *testing.T) {
	prefix, root, helper := linuxSessionFixture(t)
	if err := os.Remove(filepath.Join(root, "NTELauncher", "ResFilesM", "1289", "PatcherConfig", "fhd", "PatcherConfig.json")); err != nil {
		t.Fatal(err)
	}
	_, err := Prepare(context.Background(), Config{
		Root: root, Accounts: accounts.NewMemoryStore(),
		Proton: &ProtonConfig{Path: "/tmp/proton", CompatData: prefix, HelperPath: helper},
	})
	if !errors.Is(err, launch.ErrPatcherConfig) {
		t.Fatalf("Prepare without fhd patcher config = %v, want ErrPatcherConfig", err)
	}
}

func TestPrepareLinuxValidationAndSummary(t *testing.T) {
	prefix, root, helper := linuxSessionFixture(t)
	base := Config{
		Root:        root,
		Accounts:    accounts.NewMemoryStore(),
		LoginUI:     "/tmp/oddward",
		LoginUIArgs: []string{"--cnlogin-ui"},
		Proton: &ProtonConfig{
			Path:       "/tmp/proton",
			CompatData: prefix,
			HelperPath: helper,
		},
	}
	if _, err := Prepare(context.Background(), Config{Root: root, Proton: base.Proton}); err == nil {
		t.Fatal("Prepare without accounts succeeded")
	}
	if _, err := Prepare(context.Background(), Config{Accounts: base.Accounts, Proton: base.Proton}); err == nil {
		t.Fatal("Prepare without root succeeded")
	}
	if _, err := Prepare(context.Background(), Config{Root: root, Accounts: base.Accounts}); err == nil {
		t.Fatal("Prepare without proton succeeded")
	}
	plan, err := Prepare(context.Background(), base)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Summary() == "" || !strings.Contains(plan.Summary(), "1.6.9") && !strings.Contains(plan.Summary(), "国服原生登录") {
		t.Fatalf("unexpected summary: %q", plan.Summary())
	}
	if err := plan.Close(); err != nil {
		t.Fatal(err)
	}
	if err := plan.Close(); err != nil {
		t.Fatalf("idempotent close = %v", err)
	}
	if _, err := plan.Start(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("start after close = %v, want ErrClosed", err)
	}
}

func TestLinuxLoginUIEnvIsUsedOnlyForInteractiveWindow(t *testing.T) {
	prefix, root, helper := linuxSessionFixture(t)
	dir := t.TempDir()
	uiLog := filepath.Join(dir, "ui-token")
	welcomeLog := filepath.Join(dir, "welcome-token")
	script := filepath.Join(dir, "login-ui.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s' \"${XDG_ACTIVATION_TOKEN-}\" > \"$TOKEN_LOG\"\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TOKEN_LOG", welcomeLog)
	t.Setenv("XDG_ACTIVATION_TOKEN", "")
	calls := 0
	plan, err := Prepare(context.Background(), Config{
		Root:        root,
		LoginUI:     script,
		LoginUIArgs: []string{"--cnlogin-ui"},
		Accounts:    accounts.NewMemoryStore(),
		LoginUIEnv: func() []string {
			calls++
			return []string{
				"PATH=" + os.Getenv("PATH"),
				"TOKEN_LOG=" + uiLog,
				"XDG_ACTIVATION_TOKEN=fresh-token",
			}
		},
		Proton: &ProtonConfig{
			Path:       "/tmp/proton",
			CompatData: prefix,
			HelperPath: helper,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer plan.Close()
	deps := plan.deps(nil, nil)
	_, _ = deps.ui(context.Background(), loginui.Model{Screen: "notice"})
	waitFile := func(path string) string {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for {
			data, err := os.ReadFile(path)
			if err == nil {
				return string(data)
			}
			if time.Now().After(deadline) {
				t.Fatalf("helper did not write %s: %v", path, err)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	if got := waitFile(uiLog); got != "fresh-token" {
		t.Fatalf("interactive login token = %q, want fresh-token", got)
	}
	if calls != 1 {
		t.Fatalf("login env provider calls after interactive window = %d, want 1", calls)
	}
	_, _ = deps.welcome(context.Background(), loginui.Model{Screen: "welcome", Banner: "hello"})
	if got := waitFile(welcomeLog); got != "" {
		t.Fatalf("welcome banner token = %q, want none", got)
	}
	if calls != 1 {
		t.Fatalf("login env provider calls after welcome banner = %d, want 1", calls)
	}
}

func TestPlanStartRejectsInvalidProtonConfig(t *testing.T) {
	prefix, root, helper := linuxSessionFixture(t)
	plan, err := Prepare(context.Background(), Config{
		Root:     root,
		Accounts: accounts.NewMemoryStore(),
		Proton: &ProtonConfig{
			Path:       "",
			CompatData: prefix,
			HelperPath: helper,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Start(context.Background()); !errors.Is(err, runner.ErrInvalidConfig) {
		t.Fatalf("Start = %v, want ErrInvalidConfig", err)
	}
}

func TestCloseGameProtonIsolatesOtherSessions(t *testing.T) {
	prefix, _, helper := linuxSessionFixture(t)
	otherPrefix, _, _ := linuxSessionFixture(t)
	proton := filepath.Join(t.TempDir(), "proton")
	writeLinuxSessionFile(t, proton, "#!/bin/sh\nexec sleep 30\n", 0700)
	// 用真实的独立进程组代替三个 Proton 实例，游戏只通过会话接口接收关闭请求。
	start := func(root string) *runner.Process {
		t.Helper()
		p, err := runner.Start(t.Context(), runner.Proton{Path: proton, CompatData: root}, helper, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = p.Terminate(time.Second) })
		return p
	}
	current, samePrefix, separate := start(prefix), start(prefix), start(otherPrefix)
	guards := []func() bool{current.SessionGuard(), samePrefix.SessionGuard(), separate.SessionGuard()}
	game := &controlledGame{fakeGame: &fakeGame{identity: process.Identity{PID: 27, CreationTime: 42}, wait: make(chan struct{})}, requests: make(chan bool, 2)}
	s := newSession(deps{host: newFakeHost(), game: game, ownsRunner: guards[0]})
	go s.loop()
	defer s.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.CloseGame(ctx) }()
	select {
	case force := <-game.requests:
		if force {
			t.Fatal("跳过正常关闭")
		}
	case err := <-done:
		t.Fatalf("请求提前返回: %v", err)
	}
	if err := current.Terminate(time.Second); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, process.ErrIdentityMismatch) || len(game.requests) != 0 {
		t.Fatalf("丢失进程组后仍尝试强制结束: %v", err)
	}
	if !guards[1]() || !guards[2]() {
		t.Fatal("其他实例受影响")
	}
	close(game.wait)
	if _, err := s.Wait(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestPlanStartCancellationCleansUpHelperProcess(t *testing.T) {
	prefix, root, helper := linuxSessionFixture(t)
	proton := filepath.Join(t.TempDir(), "proton")
	pidPath := filepath.Join(t.TempDir(), "pid")
	script := "#!/bin/sh\nprintf '%s' \"$$\" > \"$PIDFILE\"\nexec sleep 30\n"
	writeLinuxSessionFile(t, proton, script, 0o700)
	plan, err := Prepare(context.Background(), Config{
		Root:     root,
		Accounts: accounts.NewMemoryStore(),
		Proton: &ProtonConfig{
			Path:         proton,
			CompatData:   prefix,
			HelperPath:   helper,
			Env:          []string{"PIDFILE=" + pidPath},
			StartTimeout: 5 * time.Second,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer plan.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	session, err := plan.Start(ctx)
	if err == nil || session != nil {
		t.Fatalf("Start = %v, %v; want timeout error", session, err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Start error = %v, want context deadline", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("Start cleanup took %v", elapsed)
	}
	pidText, readErr := os.ReadFile(pidPath)
	var pid int
	if readErr == nil {
		pid, _ = strconv.Atoi(strings.TrimSpace(string(pidText)))
	}
	if pid > 0 {
		deadline := time.Now().Add(time.Second)
		for {
			err := syscall.Kill(pid, 0)
			if errors.Is(err, syscall.ESRCH) {
				break
			}
			if time.Now().After(deadline) {
				_ = syscall.Kill(pid, syscall.SIGKILL)
				t.Fatalf("helper process %d still alive after cleanup", pid)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}

type fakeLinuxHelperServer struct {
	env    []string
	conn   *fakeLinuxConn
	closed bool
}

func (s *fakeLinuxHelperServer) Env() []string { return s.env }
func (s *fakeLinuxHelperServer) Accept(context.Context) (io.ReadWriteCloser, error) {
	return s.conn, nil
}
func (s *fakeLinuxHelperServer) Close() error {
	s.closed = true
	return nil
}

type fakeLinuxConn struct{ closed bool }

func (c *fakeLinuxConn) Read([]byte) (int, error)    { return 0, io.EOF }
func (c *fakeLinuxConn) Write(p []byte) (int, error) { return len(p), nil }
func (c *fakeLinuxConn) Close() error                { c.closed = true; return nil }

type fakeLinuxProcess struct{ terminates int }

func (*fakeLinuxProcess) SessionGuard() func() bool { return func() bool { return false } }

func (p *fakeLinuxProcess) Terminate(time.Duration) error {
	p.terminates++
	return nil
}

type contextLinuxHelperServer struct {
	fakeLinuxHelperServer
	accepted chan context.Context
}

func (s *contextLinuxHelperServer) Accept(ctx context.Context) (io.ReadWriteCloser, error) {
	s.accepted <- ctx
	<-ctx.Done()
	return nil, ctx.Err()
}

type exitedLinuxHelperProcess struct {
	done chan struct{}
	err  error
}

func (p *exitedLinuxHelperProcess) Done() <-chan struct{}   { return p.done }
func (p *exitedLinuxHelperProcess) Wait() error             { return p.err }
func (*exitedLinuxHelperProcess) SessionGuard() func() bool { return func() bool { return false } }
func (p *exitedLinuxHelperProcess) Terminate(time.Duration) error {
	return nil
}

func TestAcceptLinuxHelperFailsFastWhenRunnerExitsNonzero(t *testing.T) {
	done := make(chan struct{})
	close(done)
	srv := &contextLinuxHelperServer{accepted: make(chan context.Context, 1)}
	proc := &exitedLinuxHelperProcess{done: done, err: errors.New("exit status 1")}
	start := time.Now()
	if _, err := acceptLinuxHelper(context.Background(), srv, proc); !errors.Is(err, runner.ErrProton) {
		t.Fatalf("acceptLinuxHelper error = %v, want ErrProton", err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("helper exit was not reported promptly")
	}
}

func TestPlanStartUnobservedBrokerErrorKeepsHelperAlive(t *testing.T) {
	prefix, root, helper := linuxSessionFixture(t)
	oldListen, oldStart, oldBroker := listenLinuxHelper, startLinuxHelper, startLinuxBroker
	t.Cleanup(func() {
		listenLinuxHelper, startLinuxHelper, startLinuxBroker = oldListen, oldStart, oldBroker
	})
	var sessionErr error
	for _, tc := range []struct {
		name        string
		brokerErr   error
		wantTerm    int
		wantStarted bool
	}{
		{"unobserved", broker.ErrUnobserved, 0, true},
		{"rejected", errors.New("start rejected"), 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := &fakeLinuxHelperServer{env: []string{"X=1"}, conn: &fakeLinuxConn{}}
			proc := &fakeLinuxProcess{}
			listenLinuxHelper = func(helperipc.Options) (linuxHelperServer, error) { return srv, nil }
			startLinuxHelper = func(context.Context, runner.Proton, string, []string) (linuxHelperProcess, error) {
				return proc, nil
			}
			startLinuxBroker = func(context.Context, io.ReadWriteCloser, string) (*broker.Client, error) {
				return nil, tc.brokerErr
			}
			plan, err := Prepare(context.Background(), Config{
				Root: root, Accounts: accounts.NewMemoryStore(),
				Proton: &ProtonConfig{Path: "/tmp/proton", CompatData: prefix, HelperPath: helper},
			})
			if err != nil {
				t.Fatal(err)
			}
			defer plan.Close()
			sessionErr = tc.brokerErr
			_, err = plan.Start(context.Background())
			if !errors.Is(err, sessionErr) {
				t.Fatalf("Start error = %v, want %v", err, sessionErr)
			}
			if !srv.closed {
				t.Fatal("helper IPC server was not closed")
			}
			if proc.terminates != tc.wantTerm {
				t.Fatalf("Terminate calls = %d, want %d", proc.terminates, tc.wantTerm)
			}
			if tc.wantStarted {
				if _, err := plan.Start(context.Background()); !errors.Is(err, ErrStarted) {
					t.Fatalf("retry after unobserved start = %v, want ErrStarted", err)
				}
			}
		})
	}
}

func TestPrepareWindowsRootMatchesSelectedPrefix(t *testing.T) {
	_, root, helper := linuxSessionFixture(t)
	// Use a Z: pointer so the install is launchable under the explicitly selected
	// prefix as well; a C: pointer must not fall back to the original prefix.
	writeLinuxSessionFile(t, filepath.Join(root, "fhd/Client/WindowsNoEditor/HT/Binaries/Win64/GameLauncher.config"),
		"Z:"+strings.ReplaceAll(root, "/", `\`)+`\NTELauncher\WPGameClientSDK_64.dll`+"\n", 0o644)
	otherPrefix := filepath.Join(t.TempDir(), "other-prefix")
	if err := os.MkdirAll(filepath.Join(otherPrefix, "drive_c"), 0o750); err != nil {
		t.Fatal(err)
	}
	plan, err := Prepare(context.Background(), Config{
		Root: root, Accounts: accounts.NewMemoryStore(),
		Proton: &ProtonConfig{Path: "/tmp/proton", CompatData: otherPrefix, HelperPath: helper},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(plan.windowsRoot, `Z:\`) {
		t.Fatalf("other prefix windows root = %q, want Z: mapping", plan.windowsRoot)
	}
	_ = plan.Close()
	if _, err := Prepare(context.Background(), Config{
		Root: root, Accounts: accounts.NewMemoryStore(),
		Proton: &ProtonConfig{Path: "/tmp/proton", CompatData: otherPrefix, HelperPath: helper, WindowsRoot: `C:\Neverness To Everness`},
	}); !errors.Is(err, launch.ErrWindowsRootMismatch) {
		t.Fatalf("mismatched explicit root Prepare error = %v", err)
	}
}

func TestPrepareLinuxRejectsReservedProtonEnv(t *testing.T) {
	prefix, root, helper := linuxSessionFixture(t)
	other := filepath.Join(t.TempDir(), "other-prefix")
	if err := os.MkdirAll(filepath.Join(other, "drive_c"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{
		"STEAM_COMPAT_DATA_PATH=" + other,
		"STEAM_COMPAT_CLIENT_INSTALL_PATH=" + filepath.Dir(other),
		"PROTON_USE_WINED3D=1",
		"SteamAppId=other_app",
		"ODDWARD_CNHELPER_TOKEN=secret",
	} {
		t.Run(entry, func(t *testing.T) {
			_, err := Prepare(context.Background(), Config{
				Root: root, Accounts: accounts.NewMemoryStore(),
				Proton: &ProtonConfig{Path: "/tmp/proton", CompatData: prefix, HelperPath: helper, Env: []string{entry}},
			})
			if !errors.Is(err, runner.ErrInvalidConfig) {
				t.Fatalf("Prepare with reserved env %q = %v, want ErrInvalidConfig", entry, err)
			}
		})
	}
}
