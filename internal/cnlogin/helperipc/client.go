// SPDX-License-Identifier: GPL-3.0-or-later

package helperipc

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"time"
)

// Connect dials the loopback helper endpoint, verifies the server's proof and
// returns the authenticated stream. ctx bounds setup only; closing the returned
// stream is the caller's responsibility. The handshake has a 5 second ceiling.
func Connect(ctx context.Context, endpoint string, token []byte) (io.ReadWriteCloser, error) {
	if len(token) != tokenSize {
		return nil, errHandshake
	}
	host, _, err := net.SplitHostPort(endpoint)
	if err != nil {
		return nil, errHandshake
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return nil, errHandshake
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(DefaultHandshakeTimeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	dialCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	dialer := net.Dialer{Timeout: DefaultHandshakeTimeout}
	conn, err := dialer.DialContext(dialCtx, "tcp", endpoint)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, errors.Join(errHandshake, ctxErr)
		}
		return nil, errHandshake
	}
	keep := false
	defer func() {
		if !keep {
			_ = conn.Close()
		}
	}()
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, errHandshake
	}

	var serverHello [serverHelloSize]byte
	defer clear(serverHello[:])
	if err := readExact(conn, serverHello[:]); err != nil {
		return nil, errHandshake
	}
	if string(serverHello[:len(handshakeMagic)]) != handshakeMagic {
		return nil, errHandshake
	}
	serverNonce := serverHello[len(handshakeMagic):]

	var clientNonce [nonceSize]byte
	if _, err := rand.Read(clientNonce[:]); err != nil {
		return nil, errHandshake
	}
	defer clear(clientNonce[:])
	var clientHello [clientHelloSize]byte
	defer clear(clientHello[:])
	copy(clientHello[:len(handshakeMagic)], handshakeMagic)
	copy(clientHello[len(handshakeMagic):len(handshakeMagic)+nonceSize], clientNonce[:])
	clientProof := proof(token, clientProofLabel, serverNonce, clientNonce[:])
	copy(clientHello[len(handshakeMagic)+nonceSize:], clientProof[:])
	clear(clientProof[:])
	if err := writeAll(conn, clientHello[:]); err != nil {
		return nil, errHandshake
	}

	var serverProof [proofSize]byte
	defer clear(serverProof[:])
	if err := readExact(conn, serverProof[:]); err != nil {
		return nil, errHandshake
	}
	expected := proof(token, serverProofLabel, serverNonce, clientNonce[:])
	valid := hmac.Equal(serverProof[:], expected[:])
	clear(expected[:])
	if !valid {
		return nil, errHandshake
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		return nil, errHandshake
	}
	keep = true
	return conn, nil
}
