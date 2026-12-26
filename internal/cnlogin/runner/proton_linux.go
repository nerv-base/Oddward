// SPDX-License-Identifier: GPL-3.0-or-later
//go:build linux

package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/nerv-base/Oddward/internal/cnlogin/helperipc"
)

const defaultTerminateGrace = 2 * time.Second

var (
	// ErrProton reports a missing or unusable Proton installation.
	ErrProton = errors.New("cnlogin/runner: proton unavailable")
	// ErrInvalidConfig reports invalid runner paths or environment settings.
	ErrInvalidConfig = errors.New("cnlogin/runner: invalid runner configuration")
	// ErrInvalidPath reports a path that cannot be mapped to a Windows path.
	ErrInvalidPath = errors.New("cnlogin/runner: invalid path")
)

// Proton describes how to run one helper inside a Proton prefix.
type Proton struct {
	// Path is the absolute Linux path of the Proton "proton" entry point.
	Path string
	// CompatData is the absolute Linux path of STEAM_COMPAT_DATA_PATH. Proton
	// keeps the Wine prefix at <CompatData>/pfx.
	CompatData string
	// WorkDir is the helper working directory. It defaults to CompatData.
	WorkDir string
	// ClientInstallPath is exported as STEAM_COMPAT_CLIENT_INSTALL_PATH.
	// It defaults to the directory containing Path.
	ClientInstallPath string
	// Env holds additional KEY=VALUE overrides for the helper process. It must
	// not be used for the helper IPC endpoint or token; pass those as
	// helperEnv to Start.
	Env []string
}

type resolvedProto struct {
	path              string
	compatData        string
	workDir           string
	clientInstallPath string
	env               []string
}

func (p Proton) resolve() (resolvedProto, error) {
	if p.Path == "" || !filepath.IsAbs(p.Path) || strings.ContainsRune(p.Path, 0) {
		return resolvedProto{}, fmt.Errorf("%w: proton path must be absolute", ErrInvalidConfig)
	}
	info, err := os.Stat(p.Path)
	if err != nil || !info.Mode().IsRegular() {
		return resolvedProto{}, fmt.Errorf("%w: proton entry point not found", ErrProton)
	}
	if info.Mode().Perm()&0o111 == 0 {
		return resolvedProto{}, fmt.Errorf("%w: proton entry point is not executable", ErrProton)
	}
	if p.CompatData == "" || !filepath.IsAbs(p.CompatData) || strings.ContainsRune(p.CompatData, 0) {
		return resolvedProto{}, fmt.Errorf("%w: compat data path must be absolute", ErrInvalidConfig)
	}
	workDir := p.WorkDir
	if workDir == "" {
		workDir = p.CompatData
	}
	if !filepath.IsAbs(workDir) || strings.ContainsRune(workDir, 0) {
		return resolvedProto{}, fmt.Errorf("%w: work directory must be absolute", ErrInvalidConfig)
	}
	clientInstallPath := p.ClientInstallPath
	if clientInstallPath == "" {
		clientInstallPath = filepath.Dir(p.Path)
	}
	if !filepath.IsAbs(clientInstallPath) || strings.ContainsRune(clientInstallPath, 0) {
		return resolvedProto{}, fmt.Errorf("%w: client install path must be absolute", ErrInvalidConfig)
	}
	extra, err := parseEnv(p.Env, false)
	if err != nil {
		return resolvedProto{}, err
	}
	return resolvedProto{
		path:              filepath.Clean(p.Path),
		compatData:        filepath.Clean(p.CompatData),
		workDir:           filepath.Clean(workDir),
		clientInstallPath: filepath.Clean(clientInstallPath),
		env:               extra,
	}, nil
}

// ToWindowsPath converts an absolute Linux path into the Windows Z: path Wine
// and Proton expose for the Linux filesystem root. It is intentionally pure:
// no external winepath process is started.
func ToWindowsPath(path string) (string, error) {
	if path == "" || !filepath.IsAbs(path) || strings.ContainsRune(path, 0) {
		return "", ErrInvalidPath
	}
	clean := filepath.Clean(path)
	if clean == "/" {
		return `Z:\`, nil
	}
	return `Z:` + strings.ReplaceAll(clean, "/", `\`), nil
}

func parseEnv(entries []string, allowReserved bool) ([]string, error) {
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		if strings.ContainsRune(entry, 0) {
			return nil, fmt.Errorf("%w: environment contains NUL", ErrInvalidConfig)
		}
		key, _, ok := strings.Cut(entry, "=")
		if !ok || !validEnvKey(key) {
			return nil, fmt.Errorf("%w: invalid environment entry", ErrInvalidConfig)
		}
		if !allowReserved && strings.HasPrefix(key, "ODDWARD_CNHELPER_") {
			return nil, fmt.Errorf("%w: helper IPC variables are reserved", ErrInvalidConfig)
		}
		out = append(out, entry)
	}
	return out, nil
}

func validEnvKey(key string) bool {
	if key == "" {
		return false
	}
	for i, r := range key {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r == '_':
		case i > 0 && r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return true
}

func insertEnv(env []string, position map[string]int, entry string) []string {
	key, _, _ := strings.Cut(entry, "=")
	if i, ok := position[key]; ok {
		env[i] = entry
		return env
	}
	position[key] = len(env)
	return append(env, entry)
}

func buildEnv(base []string, r resolvedProto, helperEnv []string) ([]string, error) {
	helper, err := parseEnv(helperEnv, true)
	if err != nil {
		return nil, err
	}
	for _, entry := range helper {
		key, _, _ := strings.Cut(entry, "=")
		if !strings.HasPrefix(key, "ODDWARD_CNHELPER_") {
			return nil, fmt.Errorf("%w: only helper IPC variables belong in helperEnv", ErrInvalidConfig)
		}
	}
	drop := map[string]bool{
		"PYTHONHOME":                       true,
		"PYTHONPATH":                       true,
		"STEAM_COMPAT_DATA_PATH":           true,
		"STEAM_COMPAT_CLIENT_INSTALL_PATH": true,
		"PROTON_USE_WINED3D":               true,
		helperipc.EndpointEnv:              true,
		helperipc.TokenEnv:                 true,
	}
	env := make([]string, 0, len(base)+4+len(r.env)+len(helper))
	position := make(map[string]int, len(base)+4+len(r.env)+len(helper))
	for _, entry := range base {
		key, _, ok := strings.Cut(entry, "=")
		if !ok || drop[key] || strings.HasPrefix(key, "ODDWARD_CNHELPER_") {
			continue
		}
		env = insertEnv(env, position, entry)
	}
	env = insertEnv(env, position, "PROTON_USE_WINED3D=0")
	env = insertEnv(env, position, "STEAM_COMPAT_DATA_PATH="+r.compatData)
	env = insertEnv(env, position, "STEAM_COMPAT_CLIENT_INSTALL_PATH="+r.clientInstallPath)
	for _, entry := range r.env {
		env = insertEnv(env, position, entry)
	}
	for _, entry := range helper {
		env = insertEnv(env, position, entry)
	}
	return env, nil
}

func (p Proton) command(ctx context.Context, helperPath string, helperEnv []string) (*exec.Cmd, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r, err := p.resolve()
	if err != nil {
		return nil, err
	}
	helperWin, err := ToWindowsPath(helperPath)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(helperPath); err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: helper executable not found", ErrInvalidConfig)
	}
	if err := os.MkdirAll(r.compatData, 0o700); err != nil {
		return nil, fmt.Errorf("%w: cannot create compat data directory", ErrInvalidConfig)
	}
	if info, err := os.Stat(r.workDir); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("%w: work directory is not a directory", ErrInvalidConfig)
	}
	env, err := buildEnv(os.Environ(), r, helperEnv)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(r.path, "run", helperWin)
	cmd.Dir = r.workDir
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd, nil
}

// Process is one started Proton helper process tree.
type Process struct {
	pid     int
	done    chan struct{}
	waitErr error
}

// PID reports the process group id of the started Proton runner.
func (p *Process) PID() int { return p.pid }

// Done is closed after the runner process has exited and been reaped.
func (p *Process) Done() <-chan struct{} { return p.done }

// Wait blocks until the runner exits and returns its wait error.
func (p *Process) Wait() error {
	<-p.done
	return p.waitErr
}

// Terminate stops only the process group created for this runner. It never
// touches wineserver or any other process in the prefix. Call it only during
// startup cleanup; after the game has started the helper must be left alone.
func (p *Process) Terminate(grace time.Duration) error {
	select {
	case <-p.done:
		return nil
	default:
	}
	if grace <= 0 {
		grace = defaultTerminateGrace
	}
	if err := syscall.Kill(-p.pid, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case <-p.done:
		return nil
	case <-timer.C:
	}
	if err := syscall.Kill(-p.pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	<-p.done
	return nil
}

// Start launches helperPath through Proton with helperEnv. ctx only guards
// setup before spawn; canceling it later does not kill a running game. The
// caller owns the returned Process and must call Wait.
func Start(ctx context.Context, p Proton, helperPath string, helperEnv []string) (*Process, error) {
	cmd, err := p.command(ctx, helperPath, helperEnv)
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%w: could not start proton", ErrProton)
	}
	proc := &Process{pid: cmd.Process.Pid, done: make(chan struct{})}
	go func() {
		proc.waitErr = cmd.Wait()
		close(proc.done)
	}()
	return proc, nil
}
