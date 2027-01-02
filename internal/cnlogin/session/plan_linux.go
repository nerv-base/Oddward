// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux

package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/nerv-base/Oddward/internal/cnlogin/broker"
	"github.com/nerv-base/Oddward/internal/cnlogin/desktopentry"
	"github.com/nerv-base/Oddward/internal/cnlogin/gameicon"
	"github.com/nerv-base/Oddward/internal/cnlogin/helperipc"
	"github.com/nerv-base/Oddward/internal/cnlogin/laohu"
	"github.com/nerv-base/Oddward/internal/cnlogin/launch"
	"github.com/nerv-base/Oddward/internal/cnlogin/loginui"
	"github.com/nerv-base/Oddward/internal/cnlogin/runner"
)

type linuxHelperServer interface {
	Env() []string
	Accept(context.Context) (io.ReadWriteCloser, error)
	Close() error
}

type linuxHelperProcess interface {
	Terminate(time.Duration) error
	SessionGuard() func() bool
}

// Test seams for helper startup failure classification.
var (
	listenLinuxHelper = func(opts helperipc.Options) (linuxHelperServer, error) {
		return helperipc.Listen(opts)
	}
	startLinuxHelper = func(ctx context.Context, p runner.Proton, helper string, env []string) (linuxHelperProcess, error) {
		return runner.Start(ctx, p, helper, env)
	}
	startLinuxBroker = func(ctx context.Context, conn io.ReadWriteCloser, root string) (*broker.Client, error) {
		return broker.StartConn(ctx, conn, root)
	}
	extractLinuxGameIcon     = gameicon.ExtractFirst
	installLinuxDesktopEntry = desktopentry.Install
)

// linuxIconCandidatePaths lists the executable that embeds the game icon first,
// then the launcher executables as fallbacks.
func linuxIconCandidatePaths(info launch.Info) []string {
	dir := info.LauncherDirectory
	if dir == "" && info.LauncherExecutable != "" {
		dir = filepath.Dir(info.LauncherExecutable)
	}
	candidates := []string{info.GameExecutable, info.LauncherExecutable}
	if dir != "" {
		candidates = append(candidates, filepath.Join(dir, "NTELauncher.exe"))
	}
	out := make([]string, 0, len(candidates))
	for _, path := range candidates {
		if path == "" {
			continue
		}
		seen := false
		for _, existing := range out {
			if existing == path {
				seen = true
				break
			}
		}
		if !seen {
			out = append(out, path)
		}
	}
	return out
}

// installLinuxDesktopIcon prepares the user-level desktop entry and icon so the
// Wayland compositor can match the synthetic app_id. Failures are best effort
// and never block the game launch.
func installLinuxDesktopIcon(info launch.Info) {
	icon, err := extractLinuxGameIcon(linuxIconCandidatePaths(info))
	if err != nil {
		return
	}
	_ = installLinuxDesktopEntry(icon)
}

// Plan is a prepared native CN login on Linux. The site inspection is
// read-only until Start launches the Windows helper inside the Proton prefix.
type Plan struct {
	cfg         Config
	info        launch.Info
	windowsRoot string

	mu      sync.Mutex
	started bool
	closed  bool
	proc    linuxHelperProcess
	client  *broker.Client
}

// Prepare inspects root and returns a plan that starts the native login flow.
func Prepare(ctx context.Context, cfg Config) (*Plan, error) {
	if cfg.Accounts == nil {
		return nil, errors.New("cnlogin/session: accounts store is required")
	}
	if cfg.Root == "" {
		return nil, errors.New("cnlogin/session: game root is required")
	}
	if cfg.Proton == nil {
		return nil, errors.New("cnlogin/session: proton configuration is required")
	}
	info, err := launch.InspectLocalWithPrefix(ctx, cfg.Root, cfg.Proton.CompatData)
	if err != nil {
		return nil, err
	}
	if !info.Patcher.Complete() {
		return nil, launch.ErrPatcherConfig
	}
	if err := runner.ValidateProtonEnv(cfg.Proton.Env); err != nil {
		return nil, err
	}
	windowsRoot, err := launch.ResolveWindowsRoot(info.Root, cfg.Proton.CompatData, cfg.Proton.WindowsRoot)
	if err != nil {
		return nil, err
	}
	return &Plan{cfg: cfg, info: info, windowsRoot: windowsRoot}, nil
}

// Summary describes the plan for the launcher's compatibility line.
func (p *Plan) Summary() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	info := p.info
	return "国服原生登录：" + info.Profile.Name + "（SDK " + info.Profile.SDKVersion +
		"，NTEGame.exe " + shortHash(info.Profile.LauncherSHA256) + "…）"
}

// acceptLinuxHelper reports a helper that exits nonzero before the IPC
// handshake as a startup failure instead of waiting for the full timeout. A
// zero exit is left alone because a wrapper may detach the real helper.
func acceptLinuxHelper(ctx context.Context, server linuxHelperServer, proc linuxHelperProcess) (io.ReadWriteCloser, error) {
	observed, ok := proc.(interface {
		Done() <-chan struct{}
		Wait() error
	})
	if !ok {
		return server.Accept(ctx)
	}
	handshake, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		select {
		case <-handshake.Done():
		case <-observed.Done():
			if err := observed.Wait(); err != nil {
				cancel(fmt.Errorf("%w: runner exited before helper handshake: %w", runner.ErrProton, err))
			}
		}
	}()
	conn, err := server.Accept(handshake)
	cancel(nil)
	<-finished
	if err != nil && errors.Is(err, context.Canceled) {
		if cause := context.Cause(handshake); cause != nil {
			return nil, cause
		}
	}
	return conn, err
}

// Start launches cnhelper.exe through Proton, completes the helper IPC
// handshake and asks the helper to start the game inside the prefix.
func (p *Plan) Start(ctx context.Context) (*Session, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil, ErrClosed
	}
	if p.started {
		return nil, ErrStarted
	}
	pc := p.cfg.Proton
	if pc.Path == "" || pc.CompatData == "" || pc.HelperPath == "" {
		return nil, runner.ErrInvalidConfig
	}
	installLinuxDesktopIcon(p.info)
	timeout := pc.StartTimeout
	if timeout <= 0 {
		timeout = helperipc.DefaultStartTimeout
	}
	server, err := listenLinuxHelper(helperipc.Options{StartTimeout: timeout})
	if err != nil {
		return nil, err
	}
	env := server.Env()
	proc, err := startLinuxHelper(ctx, runner.Proton{
		Path:              pc.Path,
		CompatData:        pc.CompatData,
		WorkDir:           pc.WorkDir,
		ClientInstallPath: pc.ClientInstallPath,
		Env:               pc.Env,
		Wrapper:           pc.Wrapper,
	}, pc.HelperPath, env)
	if err != nil {
		_ = server.Close()
		return nil, err
	}
	cleanup := func() {
		_ = server.Close()
		_ = proc.Terminate(2 * time.Second)
	}
	conn, err := acceptLinuxHelper(ctx, server, proc)
	if err != nil {
		cleanup()
		return nil, err
	}
	ownsRunner := proc.SessionGuard()
	root := strings.TrimSpace(p.windowsRoot)
	if root == "" {
		root, err = launch.ResolveWindowsRoot(p.info.Root, pc.CompatData, pc.WindowsRoot)
		if err != nil {
			_ = conn.Close()
			cleanup()
			return nil, err
		}
	}
	startCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client, err := startLinuxBroker(startCtx, conn, root)
	if err != nil {
		if errors.Is(err, broker.ErrUnobserved) {
			// The start request may have reached the helper and created the
			// game. Only tear down IPC; the helper must keep the SDK host and
			// game alive until the real game exits.
			_ = server.Close()
			p.started = true
			p.proc = proc
			return nil, err
		}
		cleanup()
		return nil, err
	}
	p.started = true
	p.proc = proc
	p.client = client
	p.info.InstalledVersion = client.InstalledVersion()
	d := p.deps(newBrokerHost(client), client)
	d.ownsRunner = ownsRunner
	s := newSession(d)
	go s.loop()
	return s, nil
}

// Close releases an unused plan. It does not stop a started session.
func (p *Plan) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	p.closed = true
	return nil
}

// deps binds the Linux broker-backed host and the isolated login window to the
// shared login flow.
func (p *Plan) deps(host Host, game Game) deps {
	now := p.cfg.Now
	if now == nil {
		now = time.Now
	}
	client := p.cfg.HTTPClient
	uiConfig := loginui.Config{Executable: p.cfg.LoginUI, Args: p.cfg.LoginUIArgs}
	return deps{
		host:     host,
		game:     game,
		accounts: p.cfg.Accounts,
		ui: func(ctx context.Context, model loginui.Model) (UI, error) {
			cfg := uiConfig
			if p.cfg.LoginUIEnv != nil {
				cfg.Env = p.cfg.LoginUIEnv()
			}
			return loginui.Start(ctx, cfg, model)
		},
		welcome: func(ctx context.Context, model loginui.Model) (UI, error) {
			return loginui.Start(ctx, uiConfig, model)
		},
		loadConfig: func(ctx context.Context, key [16]byte) (laohu.Config, error) {
			return loadBootConfig(ctx, p.cfg.Root, key)
		},
		newClient: func(ctx context.Context, cfg laohu.Config, key laohu.AppKey, deviceID string) (*laohu.Client, error) {
			c, err := laohu.NewClient(cfg, laohu.Options{
				HTTPClient:       client,
				InstalledVersion: p.installedVersion(),
				DeviceID:         deviceID,
				OSVersion:        p.osVersion(),
				AppKey:           key,
				Now:              now,
			})
			if err != nil {
				return nil, err
			}
			if err := c.Init(ctx); err != nil {
				c.Close()
				return nil, err
			}
			return c, nil
		},
		openURL:    p.cfg.OpenURL,
		appVersion: p.installedVersion(),
		osVersion:  p.osVersion(),
		now:        now,
	}
}

func (p *Plan) installedVersion() string {
	if version := p.info.InstalledVersion; version != "" {
		return version
	}
	version, err := launch.NormalizeVersion(p.cfg.LauncherVersion)
	if err != nil {
		return "0.0.0.0"
	}
	return version
}

func (p *Plan) osVersion() string {
	if p.cfg.OSVersion != "" {
		return p.cfg.OSVersion
	}
	return "Microsoft Windows NT 10.0"
}
