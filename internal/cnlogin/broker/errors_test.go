// SPDX-License-Identifier: GPL-3.0-or-later

package broker

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/nerv-base/Oddward/internal/cnlogin/launch"
	"github.com/nerv-base/Oddward/internal/process"
)

func TestErrorCodeMapsKnownErrorsWithoutLeakingDetails(t *testing.T) {
	cases := []struct {
		err  error
		code string
		want error
	}{
		{fmt.Errorf("%w: /secret/path denied", launch.ErrPatcherRuntime), "patcher_runtime", launch.ErrPatcherRuntime},
		{fmt.Errorf("%w: /secret/config", launch.ErrPatcherConfig), "patcher_config", launch.ErrPatcherConfig},
		{fmt.Errorf("%w: /secret/root", launch.ErrFilesMissing), "files_missing", launch.ErrFilesMissing},
		{fmt.Errorf("%w: /secret/sdk", launch.ErrUnsupportedSDK), "unsupported_sdk", launch.ErrUnsupportedSDK},
		{context.Canceled, "canceled", context.Canceled},
		{context.DeadlineExceeded, "canceled", context.Canceled},
		{process.ErrIdentityMismatch, "game_identity", process.ErrIdentityMismatch},
		{launch.ErrCloseDenied, "close_permission", launch.ErrCloseDenied},
		{errors.New("/secret/path permission denied"), "failed", errRemote},
	}
	for _, tc := range cases {
		code := errorCode(tc.err)
		if code != tc.code {
			t.Fatalf("errorCode(%v) = %q, want %q", tc.err, code, tc.code)
		}
		if strings.Contains(code, "secret") || strings.Contains(code, "denied") {
			t.Fatalf("error code leaked raw details: %q", code)
		}
		mapped, ok := replyErrorFromCode(code)
		if !ok {
			t.Fatalf("reply code %q rejected", code)
		}
		if !errors.Is(mapped, tc.want) {
			t.Fatalf("code %q mapped to %v, want %v", code, mapped, tc.want)
		}
	}
	if code := errorCode(nil); code != "" {
		t.Fatalf("nil error code = %q", code)
	}
	if _, ok := replyErrorFromCode("unknown_private_code"); ok {
		t.Fatal("unknown reply code accepted")
	}
}
