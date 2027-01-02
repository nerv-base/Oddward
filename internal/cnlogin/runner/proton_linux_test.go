// SPDX-License-Identifier: GPL-3.0-or-later
//go:build linux

package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nerv-base/Oddward/internal/cnlogin/helperipc"
)

func writeExecutable(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
}

func waitFile(t *testing.T, path string) string {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		data, err := os.ReadFile(path)
		if err == nil && len(data) > 0 {
			return string(data)
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", path)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func testProton(t *testing.T, script string, extraEnv ...string) (Proton, string) {
	t.Helper()
	dir := t.TempDir()
	proton := filepath.Join(dir, "proton")
	writeExecutable(t, proton, script)
	helper := filepath.Join(dir, "helper.exe")
	if err := os.WriteFile(helper, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := Proton{
		Path:              proton,
		CompatData:        filepath.Join(dir, "compat"),
		ClientInstallPath: filepath.Join(dir, "client"),
		Env:               extraEnv,
	}
	return cfg, helper
}

func TestToWindowsPath(t *testing.T) {
	prefix := filepath.Join(t.TempDir(), "uninitialized-prefix")
	cases := map[string]string{
		"/":                     `Z:\`,
		"/home/asuna/Games/a b": `Z:\home\asuna\Games\a b`,
		"/tmp/中文/游戏/root":       `Z:\tmp\中文\游戏\root`,
		"/home/../opt/data":     `Z:\opt\data`,
	}
	for input, want := range cases {
		got, err := ToWindowsPath(prefix, input)
		if err != nil || got != want {
			t.Errorf("ToWindowsPath(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, input := range []string{"", "relative/path", "/bad\x00path"} {
		if _, err := ToWindowsPath(prefix, input); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("ToWindowsPath(%q) error = %v", input, err)
		}
	}
}

func TestBuildEnvStripsSensitiveAndAmbientValues(t *testing.T) {
	base := []string{
		"PATH=/usr/bin",
		"PYTHONHOME=/bad",
		"PYTHONPATH=/bad",
		"STEAM_COMPAT_DATA_PATH=/old",
		"STEAM_COMPAT_CLIENT_INSTALL_PATH=/old",
		"PROTON_USE_WINED3D=1",
		"SteamAppId=from-ambient",
		helperipc.EndpointEnv + "=old",
		helperipc.TokenEnv + "=old-token",
		"ODDWARD_CNHELPER_OTHER=old",
		"DXVK_HUD=fps",
	}
	r := resolvedProto{
		compatData:        "/data",
		clientInstallPath: "/proton",
		env:               []string{"DXVK_HUD=fps", "PROTON_ENABLE_WAYLAND=1"},
	}
	helper := []string{helperipc.EndpointEnv + "=127.0.0.1:1", helperipc.TokenEnv + "=secret"}
	env, err := buildEnv(base, r, helper)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	values := map[string]string{}
	for _, entry := range env {
		key, value, _ := strings.Cut(entry, "=")
		counts[key]++
		values[key] = value
	}
	for _, dropped := range []string{"PYTHONHOME", "PYTHONPATH", "ODDWARD_CNHELPER_OTHER"} {
		if counts[dropped] != 0 {
			t.Errorf("%s was not stripped: %q", dropped, values[dropped])
		}
	}
	if values["STEAM_COMPAT_DATA_PATH"] != "/data" || values["STEAM_COMPAT_CLIENT_INSTALL_PATH"] != "/proton" {
		t.Errorf("proton environment mismatch: %v", values)
	}
	if values["PROTON_USE_WINED3D"] != "0" || values["DXVK_HUD"] != "fps" || values["PROTON_ENABLE_WAYLAND"] != "1" {
		t.Errorf("overrides mismatch: %v", values)
	}
	if values["SteamAppId"] != "oddward_nte" {
		t.Errorf("SteamAppId = %q, want oddward_nte", values["SteamAppId"])
	}
	if values[helperipc.EndpointEnv] != "127.0.0.1:1" || values[helperipc.TokenEnv] != "secret" {
		t.Errorf("helper environment mismatch: %v", values)
	}
	for key, n := range counts {
		if n != 1 {
			t.Errorf("environment key %s appears %d times", key, n)
		}
	}
}

func TestStartLaunchesProtonWithHelperEnvironment(t *testing.T) {
	cfg, helper := testProton(t, `#!/bin/sh
printf '%s\n' "$@" > "$FAKE_ARGS"
env > "$FAKE_ENV"
exec sleep 30
`, "FAKE_ARGS=placeholder", "FAKE_ENV=placeholder")
	argsPath := filepath.Join(filepath.Dir(cfg.Path), "args")
	envPath := filepath.Join(filepath.Dir(cfg.Path), "env")
	cfg.Env = []string{"FAKE_ARGS=" + argsPath, "FAKE_ENV=" + envPath}

	t.Setenv("PYTHONHOME", "/bad")
	t.Setenv("SteamAppId", "from-ambient")
	t.Setenv(helperipc.TokenEnv, "ambient-token")
	helperEnv := []string{helperipc.EndpointEnv + "=127.0.0.1:9", helperipc.TokenEnv + "=fresh-token"}

	proc, err := Start(context.Background(), cfg, helper, helperEnv)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = proc.Terminate(time.Second)
	})

	args := strings.Split(strings.TrimSpace(waitFile(t, argsPath)), "\n")
	wantWin, err := ToWindowsPath(cfg.CompatData, helper)
	if err != nil {
		t.Fatal(err)
	}
	if len(args) != 2 || args[0] != "run" || args[1] != wantWin {
		t.Fatalf("proton args = %q, want run %q", args, wantWin)
	}
	if strings.Contains(strings.Join(args, " "), "fresh-token") || strings.Contains(strings.Join(args, " "), "ambient-token") {
		t.Fatal("token appeared in process arguments")
	}
	env := waitFile(t, envPath)
	for _, want := range []string{
		"STEAM_COMPAT_DATA_PATH=" + cfg.CompatData,
		"STEAM_COMPAT_CLIENT_INSTALL_PATH=" + cfg.ClientInstallPath,
		"PROTON_USE_WINED3D=0",
		"FAKE_ARGS=" + argsPath,
		helperipc.EndpointEnv + "=127.0.0.1:9",
		helperipc.TokenEnv + "=fresh-token",
	} {
		if !strings.Contains(env, want+"\n") {
			t.Errorf("helper environment missing %q", want)
		}
	}
	if strings.Contains(env, "ambient-token") || strings.Contains(env, "PYTHONHOME=") {
		t.Errorf("ambient environment leaked into helper")
	}
	if !strings.Contains(env, helperipc.TokenEnv+"=fresh-token\n") || strings.Count(env, helperipc.TokenEnv+"=") != 1 {
		t.Errorf("helper token not set exactly once")
	}
	if !strings.Contains(env, "SteamAppId=oddward_nte\n") || strings.Count(env, "SteamAppId=") != 1 {
		t.Errorf("SteamAppId not set exactly once: %q", env)
	}

	start := time.Now()
	if err := proc.Terminate(time.Second); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("Terminate took too long")
	}
	select {
	case <-proc.Done():
	case <-time.After(time.Second):
		t.Fatal("terminated process was not reaped")
	}
	_ = proc.Wait()
}

func TestStartUsesWrapperPrefixWithoutShell(t *testing.T) {
	cfg, helper := testProton(t, `#!/bin/sh
printf '%s\n' "$@" > "$FAKE_ARGS"
exit 0
`, "FAKE_ARGS=placeholder")
	dir := filepath.Join(filepath.Dir(cfg.Path), "空格 中文")
	wrapper := filepath.Join(dir, "gamescope wrapper")
	writeExecutable(t, wrapper, `#!/bin/sh
printf '%s\n' "$@" > "$WRAPPER_ARGS"
while [ "$#" -gt 0 ]; do
	arg=$1
	shift
	if [ "$arg" = "--" ]; then
		break
	fi
done
exec "$@"
`)
	argsPath := filepath.Join(filepath.Dir(cfg.Path), "args")
	wrapperArgsPath := filepath.Join(filepath.Dir(cfg.Path), "wrapper-args")
	cfg.Env = []string{"FAKE_ARGS=" + argsPath, "WRAPPER_ARGS=" + wrapperArgsPath, "MANGOHUD=1"}
	cfg.Wrapper = []string{wrapper, "--fullscreen", "--"}

	proc, err := Start(context.Background(), cfg, helper, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := proc.Wait(); err != nil {
		t.Fatalf("wrapper process failed: %v", err)
	}
	gotArgs := strings.Split(strings.TrimSpace(waitFile(t, argsPath)), "\n")
	wantWin, err := ToWindowsPath(cfg.CompatData, helper)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotArgs) != 2 || gotArgs[0] != "run" || gotArgs[1] != wantWin {
		t.Fatalf("proton args = %q, want run %q", gotArgs, wantWin)
	}
	gotWrapper := strings.Split(strings.TrimSpace(waitFile(t, wrapperArgsPath)), "\n")
	wantWrapper := []string{"--fullscreen", "--", cfg.Path, "run", wantWin}
	if strings.Join(gotWrapper, "\n") != strings.Join(wantWrapper, "\n") {
		t.Fatalf("wrapper args = %q, want %q", gotWrapper, wantWrapper)
	}
}

func TestStartValidatesConfiguration(t *testing.T) {
	dir := t.TempDir()
	proton := filepath.Join(dir, "proton")
	writeExecutable(t, proton, "#!/bin/sh\nexit 0\n")
	helper := filepath.Join(dir, "helper.exe")
	if err := os.WriteFile(helper, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	base := Proton{Path: proton, CompatData: filepath.Join(dir, "compat")}
	cases := []struct {
		name   string
		mutate func(*Proton)
		helper string
		env    []string
		want   error
	}{
		{"relative proton", func(p *Proton) { p.Path = "proton" }, helper, nil, ErrInvalidConfig},
		{"missing proton", func(p *Proton) { p.Path = filepath.Join(dir, "missing") }, helper, nil, ErrProton},
		{"relative compat", func(p *Proton) { p.CompatData = "compat" }, helper, nil, ErrInvalidConfig},
		{"relative workdir", func(p *Proton) { p.WorkDir = "work" }, helper, nil, ErrInvalidConfig},
		{"missing helper", func(p *Proton) {}, filepath.Join(dir, "missing.exe"), nil, ErrInvalidConfig},
		{"reserved extra env", func(p *Proton) { p.Env = []string{helperipc.TokenEnv + "=x"} }, helper, nil, ErrInvalidConfig},
		{"unexpected helper env", func(p *Proton) {}, helper, []string{"PYTHONHOME=/bad"}, ErrInvalidConfig},
		{"invalid extra env", func(p *Proton) { p.Env = []string{"NO_EQUALS"} }, helper, nil, ErrInvalidConfig},
		{"empty wrapper", func(p *Proton) { p.Wrapper = []string{""} }, helper, nil, ErrInvalidConfig},
		{"wrapper with NUL", func(p *Proton) { p.Wrapper = []string{"gamescope", "bad\x00arg"} }, helper, nil, ErrInvalidConfig},
		{"missing wrapper", func(p *Proton) { p.Wrapper = []string{filepath.Join(dir, "missing-wrapper")} }, helper, nil, ErrInvalidConfig},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base
			tc.mutate(&cfg)
			_, err := Start(context.Background(), cfg, tc.helper, tc.env)
			if !errors.Is(err, tc.want) {
				t.Fatalf("Start error = %v, want %v", err, tc.want)
			}
		})
	}

	nonExec := filepath.Join(dir, "nonexec")
	if err := os.WriteFile(nonExec, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := base
	cfg.Path = nonExec
	if _, err := Start(context.Background(), cfg, helper, nil); !errors.Is(err, ErrProton) {
		t.Fatalf("non-executable proton error = %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Start(ctx, base, helper, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled start error = %v", err)
	}
}

func TestFindProtonInHome(t *testing.T) {
	home := t.TempDir()
	proton := filepath.Join(home, ".local", "share", "Steam", "steamapps", "common", "Proton - Experimental", "proton")
	writeExecutable(t, proton, "#!/bin/sh\n")
	got, err := findProtonIn(home)
	if err != nil || got != proton {
		t.Fatalf("findProtonIn = %q, %v; want %q", got, err, proton)
	}

	dw := filepath.Join(home, ".local", "share", "Steam", "compatibilitytools.d", "DW-Proton Latest", "proton")
	writeExecutable(t, dw, "#!/bin/sh\n")
	got, err = findProtonIn(home)
	if err != nil || got != dw {
		t.Fatalf("findProtonIn preference = %q, %v; want DW-Proton %q", got, err, dw)
	}

	if _, err := findProtonIn(t.TempDir()); !errors.Is(err, ErrProton) {
		t.Fatalf("empty home error = %v", err)
	}
}

func TestDiscoverProtonsListsPreferredOrder(t *testing.T) {
	home := t.TempDir()
	steam := filepath.Join(home, ".local", "share", "Steam")
	classic := filepath.Join(steam, "steamapps", "common", "Proton - Experimental", "proton")
	dw := filepath.Join(steam, "compatibilitytools.d", "DW-Proton Latest", "proton")
	custom := filepath.Join(steam, "compatibilitytools.d", "CustomTool", "proton")
	for _, path := range []string{classic, dw, custom} {
		writeExecutable(t, path, "#!/bin/sh\n")
	}
	got := findProtonsIn(home)
	want := []string{dw, classic, custom}
	if len(got) != len(want) {
		t.Fatalf("findProtonsIn = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("findProtonsIn = %v, want %v", got, want)
		}
	}
}

func TestProtonRejectsReservedEnvOverrides(t *testing.T) {
	for _, entry := range []string{
		"STEAM_COMPAT_DATA_PATH=/other-prefix",
		"STEAM_COMPAT_CLIENT_INSTALL_PATH=/other-proton",
		"PROTON_USE_WINED3D=1",
		"SteamAppId=other_app",
		"PYTHONHOME=/bad",
		"PYTHONPATH=/bad",
		"ODDWARD_CNHELPER_TOKEN=secret",
	} {
		t.Run(entry, func(t *testing.T) {
			cfg, helper := testProton(t, "#!/bin/sh\nexit 0\n", entry)
			if proc, err := Start(context.Background(), cfg, helper, nil); !errors.Is(err, ErrInvalidConfig) {
				if proc != nil {
					_ = proc.Terminate(time.Second)
				}
				t.Fatalf("Start with reserved env %q = %v, want ErrInvalidConfig", entry, err)
			}
		})
	}
}
