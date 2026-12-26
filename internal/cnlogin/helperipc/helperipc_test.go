// SPDX-License-Identifier: GPL-3.0-or-later

package helperipc

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

const testTimeout = 3 * time.Second

func listenTest(t *testing.T, opts Options) (*Server, string, []byte) {
	t.Helper()
	s, err := Listen(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	env := s.Env()
	if len(env) != 2 {
		t.Fatalf("env entries = %d", len(env))
	}
	if env[0] != EndpointEnv+"="+s.Endpoint() {
		t.Fatal("endpoint env mismatch")
	}
	prefix := TokenEnv + "="
	if !strings.HasPrefix(env[1], prefix) {
		t.Fatal("token env missing")
	}
	token, err := decodeToken(strings.TrimPrefix(env[1], prefix))
	if err != nil || len(token) != tokenSize {
		t.Fatal("token env invalid")
	}
	return s, s.Endpoint(), token
}

func acceptAsync(s *Server, ctx context.Context) <-chan struct {
	conn io.ReadWriteCloser
	err  error
} {
	out := make(chan struct {
		conn io.ReadWriteCloser
		err  error
	}, 1)
	go func() {
		conn, err := s.Accept(ctx)
		out <- struct {
			conn io.ReadWriteCloser
			err  error
		}{conn, err}
	}()
	return out
}

func serverTokenIsZero(s *Server) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range s.token {
		if b != 0 {
			return false
		}
	}
	return true
}

func serverIsClosed(s *Server) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

func waitResult(t *testing.T, ch <-chan struct {
	conn io.ReadWriteCloser
	err  error
}) (io.ReadWriteCloser, error) {
	t.Helper()
	select {
	case res := <-ch:
		return res.conn, res.err
	case <-time.After(testTimeout):
		t.Fatal("operation did not settle")
		return nil, nil
	}
}

func TestHandshakeAndEnvLifecycle(t *testing.T) {
	s, endpoint, token := listenTest(t, Options{})
	if !strings.HasPrefix(endpoint, "127.0.0.1:") {
		t.Fatalf("endpoint is not loopback: %q", endpoint)
	}
	accepted := acceptAsync(s, context.Background())
	client, err := Connect(context.Background(), endpoint, token)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer client.Close()
	serverConn, err := waitResult(t, accepted)
	if err != nil || serverConn == nil {
		t.Fatalf("accept: conn=%v err=%v", serverConn, err)
	}
	defer serverConn.Close()
	if !serverIsClosed(s) || !serverTokenIsZero(s) {
		t.Fatal("server did not finalize session after authentication")
	}
	if c, err := net.DialTimeout("tcp", endpoint, 100*time.Millisecond); err == nil {
		_ = c.Close()
		t.Fatal("listener still accepting after authentication")
	}

	if _, err := client.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	var got [5]byte
	if err := readExact(serverConn, got[:]); err != nil || string(got[:]) != "hello" {
		t.Fatalf("stream corrupted after handshake: %q %v", got[:], err)
	}
}

func TestWrongTokenAndStalledConnectionDoNotBlockValidHelper(t *testing.T) {
	s, endpoint, token := listenTest(t, Options{HandshakeTimeout: time.Second, StartTimeout: 3 * time.Second})
	accepted := acceptAsync(s, context.Background())

	wrong := append([]byte(nil), token...)
	wrong[0] ^= 0xff
	if _, err := Connect(context.Background(), endpoint, wrong); err == nil {
		t.Fatal("wrong token accepted")
	}
	if serverIsClosed(s) || serverTokenIsZero(s) {
		t.Fatal("single failed handshake cleared session state")
	}

	stalled, err := net.DialTimeout("tcp", endpoint, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer stalled.Close()
	time.Sleep(20 * time.Millisecond)

	client, err := Connect(context.Background(), endpoint, token)
	if err != nil {
		t.Fatalf("valid helper blocked by invalid connection: %v", err)
	}
	defer client.Close()
	serverConn, err := waitResult(t, accepted)
	if err != nil || serverConn == nil {
		t.Fatalf("accept: conn=%v err=%v", serverConn, err)
	}
	defer serverConn.Close()
	if !serverTokenIsZero(s) || !serverIsClosed(s) {
		t.Fatal("session not finalized after valid authentication")
	}
	// Drain the server hello if it was sent, then require the stalled peer to be closed.
	_ = stalled.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	_, err = io.Copy(io.Discard, stalled)
	if err != nil {
		t.Fatalf("stalled peer was not closed: %v", err)
	}
}

func TestOversizedPreAuthInputRejectedWithoutBlocking(t *testing.T) {
	s, endpoint, token := listenTest(t, Options{HandshakeTimeout: time.Second, StartTimeout: 3 * time.Second})
	accepted := acceptAsync(s, context.Background())

	raw, err := net.DialTimeout("tcp", endpoint, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	_ = raw.SetWriteDeadline(time.Now().Add(time.Second))
	_, _ = raw.Write(bytes.Repeat([]byte{'x'}, 4096))

	client, err := Connect(context.Background(), endpoint, token)
	if err != nil {
		t.Fatalf("valid helper blocked after oversized input: %v", err)
	}
	defer client.Close()
	serverConn, err := waitResult(t, accepted)
	if err != nil || serverConn == nil {
		t.Fatalf("accept: conn=%v err=%v", serverConn, err)
	}
	defer serverConn.Close()
	if !serverTokenIsZero(s) {
		t.Fatal("token not cleared")
	}
}

func TestConcurrentHandshakesOnlyOneSucceeds(t *testing.T) {
	const clients = 6
	s, endpoint, token := listenTest(t, Options{HandshakeTimeout: 2 * time.Second, StartTimeout: 4 * time.Second, MaxPending: clients + 2})
	accepted := acceptAsync(s, context.Background())

	start := make(chan struct{})
	type result struct {
		conn io.ReadWriteCloser
		err  error
	}
	results := make(chan result, clients)
	var wg sync.WaitGroup
	for range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			conn, err := Connect(context.Background(), endpoint, token)
			results <- result{conn, err}
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	successes := 0
	for res := range results {
		if res.err == nil && res.conn != nil {
			successes++
			_ = res.conn.Close()
		} else if res.conn != nil {
			_ = res.conn.Close()
		}
	}
	if successes != 1 {
		t.Fatalf("successful handshakes = %d, want 1", successes)
	}
	serverConn, err := waitResult(t, accepted)
	if err != nil || serverConn == nil {
		t.Fatalf("accept: conn=%v err=%v", serverConn, err)
	}
	_ = serverConn.Close()
	if !serverIsClosed(s) || !serverTokenIsZero(s) {
		t.Fatal("session not finalized after concurrent handshakes")
	}
}

func TestMaxPendingRejectsOverflowAndKeepsToken(t *testing.T) {
	s, endpoint, token := listenTest(t, Options{MaxPending: 1, HandshakeTimeout: time.Second, StartTimeout: 3 * time.Second})
	accepted := acceptAsync(s, context.Background())

	first, err := net.DialTimeout("tcp", endpoint, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	time.Sleep(20 * time.Millisecond)

	second, err := net.DialTimeout("tcp", endpoint, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_ = second.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if _, err := io.Copy(io.Discard, second); err != nil {
		t.Fatalf("overflow connection not rejected: %v", err)
	}
	_ = second.Close()
	if serverIsClosed(s) || serverTokenIsZero(s) {
		t.Fatal("overflow cleanup touched session state")
	}

	_ = first.Close()
	deadline := time.Now().Add(time.Second)
	var client io.ReadWriteCloser
	for {
		client, err = Connect(context.Background(), endpoint, token)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("valid helper did not succeed after slot released: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	defer client.Close()
	serverConn, err := waitResult(t, accepted)
	if err != nil || serverConn == nil {
		t.Fatalf("accept: conn=%v err=%v", serverConn, err)
	}
	_ = serverConn.Close()
}

func TestAcceptTimeoutReleasesResources(t *testing.T) {
	t.Run("start_timeout", func(t *testing.T) {
		s, endpoint, _ := listenTest(t, Options{StartTimeout: 120 * time.Millisecond, HandshakeTimeout: time.Second})
		raw, err := net.DialTimeout("tcp", endpoint, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer raw.Close()
		accepted := acceptAsync(s, context.Background())
		_, err = waitResult(t, accepted)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("accept timeout error = %v", err)
		}
		if !serverIsClosed(s) || !serverTokenIsZero(s) {
			t.Fatal("timeout did not release session state")
		}
		if c, err := net.DialTimeout("tcp", endpoint, 100*time.Millisecond); err == nil {
			_ = c.Close()
			t.Fatal("listener still open after timeout")
		}
		_ = raw.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
		if _, err := io.Copy(io.Discard, raw); err != nil {
			t.Fatalf("pending connection not closed after timeout: %v", err)
		}
	})

	t.Run("context_cancel", func(t *testing.T) {
		s, endpoint, _ := listenTest(t, Options{StartTimeout: 5 * time.Second, HandshakeTimeout: time.Second})
		ctx, cancel := context.WithCancel(context.Background())
		accepted := acceptAsync(s, ctx)
		time.Sleep(20 * time.Millisecond)
		cancel()
		_, err := waitResult(t, accepted)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("accept cancel error = %v", err)
		}
		if !serverIsClosed(s) || !serverTokenIsZero(s) {
			t.Fatal("cancel did not release session state")
		}
		if c, err := net.DialTimeout("tcp", endpoint, 100*time.Millisecond); err == nil {
			_ = c.Close()
			t.Fatal("listener still open after cancel")
		}
	})

	t.Run("pre_cancel", func(t *testing.T) {
		s, _, _ := listenTest(t, Options{})
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := s.Accept(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("pre-cancel error = %v", err)
		}
		if !serverIsClosed(s) || !serverTokenIsZero(s) {
			t.Fatal("pre-cancel leaked session state")
		}
	})
}

func TestCloseDuringAcceptReleasesResources(t *testing.T) {
	s, endpoint, _ := listenTest(t, Options{HandshakeTimeout: time.Second, StartTimeout: 5 * time.Second})
	accepted := acceptAsync(s, context.Background())
	time.Sleep(20 * time.Millisecond)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	_, err := waitResult(t, accepted)
	if !errors.Is(err, errClosed) {
		t.Fatalf("close during accept = %v", err)
	}
	if !serverTokenIsZero(s) {
		t.Fatal("close did not clear token")
	}
	if c, err := net.DialTimeout("tcp", endpoint, 100*time.Millisecond); err == nil {
		_ = c.Close()
		t.Fatal("listener still open after close")
	}
}

func TestConnectRejectsNonLoopbackAndBadToken(t *testing.T) {
	if _, err := Connect(context.Background(), "192.0.2.1:1", make([]byte, tokenSize)); err == nil {
		t.Fatal("non-loopback endpoint accepted")
	}
	if _, err := Connect(context.Background(), "127.0.0.1:1", []byte("short")); err == nil {
		t.Fatal("short token accepted")
	}
}

func TestTakeEnvClearsInvalidAndValidValues(t *testing.T) {
	token := bytes.Repeat([]byte{7}, tokenSize)
	t.Setenv(EndpointEnv, "127.0.0.1:12345")
	t.Setenv(TokenEnv, encodeToken(token))
	cfg, err := TakeEnv()
	if err != nil || cfg.Endpoint != "127.0.0.1:12345" || !bytes.Equal(cfg.Token, token) {
		t.Fatalf("TakeEnv valid = %+v %v", cfg, err)
	}
	clear(cfg.Token)
	if _, ok := os.LookupEnv(EndpointEnv); ok {
		t.Fatal("endpoint env survived TakeEnv")
	}
	if _, ok := os.LookupEnv(TokenEnv); ok {
		t.Fatal("token env survived TakeEnv")
	}

	t.Setenv(EndpointEnv, "127.0.0.1:12345")
	t.Setenv(TokenEnv, "not-a-valid-token")
	if _, err := TakeEnv(); err == nil {
		t.Fatal("malformed token env accepted")
	}
	if _, ok := os.LookupEnv(EndpointEnv); ok {
		t.Fatal("endpoint env survived malformed TakeEnv")
	}
	if _, ok := os.LookupEnv(TokenEnv); ok {
		t.Fatal("token env survived malformed TakeEnv")
	}
}
