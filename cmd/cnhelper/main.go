// SPDX-License-Identifier: GPL-3.0-or-later
//go:build windows

// Command cnhelper is the thin Windows helper started inside the game's Wine
// prefix. It owns only the SDK host, fixed game launch and broker forwarding;
// accounts, HTTP and UI stay in the platform launcher process.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/nerv-base/Oddward/internal/cnlogin/broker"
	"github.com/nerv-base/Oddward/internal/cnlogin/helperipc"
)

func main() {
	if len(os.Args) != 1 {
		fmt.Fprintln(os.Stderr, "cnhelper: unexpected arguments")
		os.Exit(1)
	}
	if err := run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "cnhelper: failed")
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := helperipc.TakeEnv()
	if err != nil {
		return err
	}
	defer clear(cfg.Token)
	conn, err := helperipc.Connect(ctx, cfg.Endpoint, cfg.Token)
	clear(cfg.Token)
	if err != nil {
		return err
	}
	return broker.Serve(ctx, conn)
}
