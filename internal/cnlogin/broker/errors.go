// SPDX-License-Identifier: GPL-3.0-or-later

package broker

import (
	"context"
	"errors"

	"github.com/nerv-base/Oddward/internal/cnlogin/launch"
	"github.com/nerv-base/Oddward/internal/process"
)

// errorCode converts helper-side errors to a finite set of protocol codes.
// Raw error text and paths never cross the IPC boundary.
func errorCode(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "canceled"
	case errors.Is(err, process.ErrIdentityMismatch):
		return "game_identity"
	case errors.Is(err, launch.ErrCloseDenied):
		return "close_permission"
	case errors.Is(err, launch.ErrPatcherRuntime):
		return "patcher_runtime"
	case errors.Is(err, launch.ErrPatcherConfig):
		return "patcher_config"
	case errors.Is(err, launch.ErrFilesMissing):
		return "files_missing"
	case errors.Is(err, launch.ErrUnsupportedSDK):
		return "unsupported_sdk"
	default:
		return "failed"
	}
}

func replyErrorFromCode(code string) (error, bool) {
	switch code {
	case "":
		return nil, true
	case "failed":
		return errRemote, true
	case "canceled":
		return context.Canceled, true
	case "game_identity":
		return process.ErrIdentityMismatch, true
	case "close_permission":
		return launch.ErrCloseDenied, true
	case "patcher_runtime":
		return launch.ErrPatcherRuntime, true
	case "patcher_config":
		return launch.ErrPatcherConfig, true
	case "files_missing":
		return launch.ErrFilesMissing, true
	case "unsupported_sdk":
		return launch.ErrUnsupportedSDK, true
	default:
		return nil, false
	}
}
