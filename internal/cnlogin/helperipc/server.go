// SPDX-License-Identifier: GPL-3.0-or-later

package helperipc

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"sync"
	"time"
)

const (
	// DefaultHandshakeTimeout bounds one connection's whole handshake.
	DefaultHandshakeTimeout = 5 * time.Second
	// DefaultStartTimeout bounds the whole listen/accept/handshake phase from
	// Listen until a helper is accepted. It does not bound game startup after
	// Accept returns.
	DefaultStartTimeout = 30 * time.Second
	// DefaultMaxPending bounds concurrent unauthenticated handshakes.
	DefaultMaxPending = 4
)

// Options configures a helper listener. Zero fields use the defaults above.
type Options struct {
	HandshakeTimeout time.Duration
	StartTimeout     time.Duration
	MaxPending       int
}

type authResult struct {
	conn net.Conn
	err  error
}

// Server is one loopback helper-authentication listener. Accept consumes and
// closes it. It has no peer-UID check: loopback TCP has no SO_PEERCRED, and
// same-UID processes are treated as inside the trust boundary.
type Server struct {
	opts     Options
	ln       net.Listener
	endpoint string
	deadline time.Time

	mu       sync.Mutex
	token    [tokenSize]byte
	pending  map[net.Conn]struct{}
	closed   bool
	claimed  bool
	closedCh chan struct{}
	closeOne sync.Once
}

// Listen binds 127.0.0.1:0, generates a one-time session token and starts the
// startup timeout. Call Env before Accept succeeds, pass those variables only
// to the helper process environment, and close the Server if setup aborts.
func Listen(opts Options) (*Server, error) {
	if opts.HandshakeTimeout <= 0 {
		opts.HandshakeTimeout = DefaultHandshakeTimeout
	}
	if opts.StartTimeout <= 0 {
		opts.StartTimeout = DefaultStartTimeout
	}
	if opts.MaxPending <= 0 {
		opts.MaxPending = DefaultMaxPending
	}
	token, err := newToken()
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		clear(token[:])
		return nil, errHandshake
	}
	s := &Server{
		opts:     opts,
		ln:       ln,
		endpoint: ln.Addr().String(),
		deadline: time.Now().Add(opts.StartTimeout),
		pending:  make(map[net.Conn]struct{}),
		closedCh: make(chan struct{}),
	}
	s.token = token
	clear(token[:])
	return s, nil
}

// Endpoint reports the loopback TCP endpoint.
func (s *Server) Endpoint() string { return s.endpoint }

// Env returns the dedicated environment variables for the helper process. It
// must be called before Accept succeeds; after authentication the session token
// is cleared.
func (s *Server) Env() []string {
	s.mu.Lock()
	token := s.token
	s.mu.Unlock()
	text := encodeToken(token[:])
	clear(token[:])
	return []string{
		EndpointEnv + "=" + s.endpoint,
		TokenEnv + "=" + text,
	}
}

// Close aborts an unaccepted session, closes the listener and all pending
// handshakes, and clears the session token. It is idempotent and never closes a
// connection already returned by Accept.
func (s *Server) Close() error {
	s.closeOne.Do(func() {
		close(s.closedCh)
		s.cleanup()
	})
	return nil
}

// Accept waits until the first connection proves knowledge of the session
// token. A per-connection handshake failure closes only that connection and
// leaves the listener and session token intact. The first authenticated
// connection exclusively owns the session: Accept closes the listener and all
// other pending connections, clears the session token and waits for handshake
// goroutines to exit before returning. The overall startup timeout comes from
// the earlier of StartTimeout and ctx.
func (s *Server) Accept(ctx context.Context) (io.ReadWriteCloser, error) {
	deadline := s.deadline
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()

	s.mu.Lock()
	alreadyClosed := s.closed
	s.mu.Unlock()
	if alreadyClosed {
		return nil, errClosed
	}
	if err := ctx.Err(); err != nil {
		s.cleanup()
		return nil, err
	}

	auth := make(chan authResult, 1)
	acceptErr := make(chan error, 1)
	acceptDone := make(chan struct{})
	sem := make(chan struct{}, s.opts.MaxPending)
	var wg sync.WaitGroup

	go func() {
		defer close(acceptDone)
		for {
			conn, err := s.ln.Accept()
			if err != nil {
				select {
				case acceptErr <- err:
				default:
				}
				return
			}
			select {
			case sem <- struct{}{}:
			default:
				_ = conn.Close()
				continue
			}
			if !s.track(conn) {
				<-sem
				_ = conn.Close()
				continue
			}
			wg.Add(1)
			go func(c net.Conn) {
				defer wg.Done()
				defer func() { <-sem }()
				defer s.untrack(c)
				if !s.handshake(ctx, c, auth) {
					_ = c.Close()
				}
			}(conn)
		}
	}()

	finishWait := func() {
		s.cleanup()
		<-acceptDone
		wg.Wait()
	}

	select {
	case res := <-auth:
		finishWait()
		if res.err != nil {
			if res.conn != nil {
				_ = res.conn.Close()
			}
			return nil, res.err
		}
		return res.conn, nil
	case <-ctx.Done():
		finishWait()
		closeLateAuth(auth)
		return nil, ctx.Err()
	case <-s.closedCh:
		finishWait()
		closeLateAuth(auth)
		return nil, errClosed
	case err := <-acceptErr:
		finishWait()
		closeLateAuth(auth)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		if errors.Is(err, net.ErrClosed) {
			return nil, errClosed
		}
		return nil, errHandshake
	}
}

func closeLateAuth(auth <-chan authResult) {
	for {
		select {
		case res := <-auth:
			if res.conn != nil {
				_ = res.conn.Close()
			}
		default:
			return
		}
	}
}

func (s *Server) track(conn net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.pending[conn] = struct{}{}
	return true
}

func (s *Server) untrack(conn net.Conn) {
	s.mu.Lock()
	delete(s.pending, conn)
	s.mu.Unlock()
}

func (s *Server) cleanup() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	clear(s.token[:])
	conns := make([]net.Conn, 0, len(s.pending))
	for conn := range s.pending {
		conns = append(conns, conn)
		delete(s.pending, conn)
	}
	s.mu.Unlock()
	_ = s.ln.Close()
	for _, conn := range conns {
		_ = conn.Close()
	}
}

// handshake returns true only for the winning connection, which has been
// removed from pending and handed to auth. Every other outcome closes conn in
// the caller.
func (s *Server) handshake(ctx context.Context, conn net.Conn, auth chan<- authResult) bool {
	s.mu.Lock()
	if s.closed || s.claimed {
		s.mu.Unlock()
		return false
	}
	token := s.token
	s.mu.Unlock()
	defer clear(token[:])

	deadline := time.Now().Add(s.opts.HandshakeTimeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return false
	}

	var serverNonce [nonceSize]byte
	if _, err := rand.Read(serverNonce[:]); err != nil {
		return false
	}
	defer clear(serverNonce[:])
	var hello [serverHelloSize]byte
	copy(hello[:len(handshakeMagic)], handshakeMagic)
	copy(hello[len(handshakeMagic):], serverNonce[:])
	if err := writeAll(conn, hello[:]); err != nil {
		return false
	}

	var clientHello [clientHelloSize]byte
	defer clear(clientHello[:])
	if err := readExact(conn, clientHello[:]); err != nil {
		return false
	}
	if string(clientHello[:len(handshakeMagic)]) != handshakeMagic {
		return false
	}
	clientNonce := clientHello[len(handshakeMagic) : len(handshakeMagic)+nonceSize]
	gotProof := clientHello[len(handshakeMagic)+nonceSize:]
	expected := proof(token[:], clientProofLabel, serverNonce[:], clientNonce)
	valid := hmac.Equal(gotProof, expected[:])
	clear(expected[:])
	if !valid {
		return false
	}

	serverProof := proof(token[:], serverProofLabel, serverNonce[:], clientNonce)
	// Claim the session before sending the server proof. Concurrent valid
	// handshakes that lose the claim must not receive a proof and appear to
	// have connected successfully.
	s.mu.Lock()
	if s.closed || s.claimed {
		s.mu.Unlock()
		clear(serverProof[:])
		return false
	}
	s.claimed = true
	clear(s.token[:])
	s.mu.Unlock()
	defer clear(serverProof[:])

	if err := writeAll(conn, serverProof[:]); err != nil {
		select {
		case auth <- authResult{err: errHandshake}:
		default:
		}
		return false
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		select {
		case auth <- authResult{err: errHandshake}:
		default:
		}
		return false
	}
	s.untrack(conn)
	auth <- authResult{conn: conn}
	return true
}
