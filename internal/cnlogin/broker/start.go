// SPDX-License-Identifier: GPL-3.0-or-later

package broker

import (
	"context"
	"io"
)

// StartConn sends the start request over an already authenticated stream, such
// as a helperipc connection. It validates root as a Windows game install path.
// On error it closes conn. If an start request may have been delivered without
// an observed result, ErrUnobserved is returned and the caller must not claim
// that the game did not start.
func StartConn(ctx context.Context, conn io.ReadWriteCloser, root string) (*Client, error) {
	return startClient(ctx, conn, root)
}

func startClient(ctx context.Context, conn io.ReadWriteCloser, root string) (*Client, error) {
	c := newClient(conn)
	if !validRoot(root) {
		_ = c.Close()
		return nil, errProtocol
	}
	if err := c.call(ctx, "start", startPayload{Root: root}); err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}
