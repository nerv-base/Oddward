// SPDX-License-Identifier: GPL-3.0-or-later

package helperipc

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
)

const (
	// EndpointEnv names the loopback TCP endpoint passed to cnhelper by its
	// runner. It is not a sensitive value.
	EndpointEnv = "ODDWARD_CNHELPER_ENDPOINT"
	// TokenEnv names the one-time session token passed to cnhelper by its
	// runner. It must never be placed in argv, logs, files or game environment.
	TokenEnv = "ODDWARD_CNHELPER_TOKEN"

	tokenSize        = 32
	nonceSize        = 32
	proofSize        = sha256.Size
	handshakeMagic   = "ODH1"
	serverHelloSize  = len(handshakeMagic) + nonceSize
	clientHelloSize  = len(handshakeMagic) + nonceSize + proofSize
	maxPreAuthRead   = clientHelloSize
	clientProofLabel = "oddward-cnhelper/client/v1"
	serverProofLabel = "oddward-cnhelper/server/v1"
)

var (
	errHandshake = errors.New("cnlogin/helperipc: handshake failed")
	errClosed    = errors.New("cnlogin/helperipc: closed")
	errConfig    = errors.New("cnlogin/helperipc: invalid helper environment")
)

func newToken() ([tokenSize]byte, error) {
	var token [tokenSize]byte
	_, err := rand.Read(token[:])
	if err != nil {
		clear(token[:])
		return [tokenSize]byte{}, errHandshake
	}
	return token, nil
}

func encodeToken(token []byte) string {
	return base64.RawURLEncoding.EncodeToString(token)
}

func decodeToken(text string) ([]byte, error) {
	if text == "" {
		return nil, errConfig
	}
	token, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil || len(token) != tokenSize {
		clear(token)
		return nil, errConfig
	}
	return token, nil
}

func proof(token []byte, label string, serverNonce, clientNonce []byte) [proofSize]byte {
	mac := hmac.New(sha256.New, token)
	mac.Write([]byte(label))
	mac.Write(serverNonce)
	mac.Write(clientNonce)
	var out [proofSize]byte
	mac.Sum(out[:0])
	return out
}

// readExact reads exactly len(buf) bytes without buffering anything beyond
// the handshake boundary. Extra bytes remain in the stream for broker framing.
func readExact(r io.Reader, buf []byte) error {
	if len(buf) > maxPreAuthRead {
		return errHandshake
	}
	_, err := io.ReadFull(io.LimitReader(r, int64(len(buf))), buf)
	return err
}

func writeAll(w io.Writer, buf []byte) error {
	for len(buf) > 0 {
		n, err := w.Write(buf)
		if err != nil {
			return err
		}
		if n <= 0 || n > len(buf) {
			return io.ErrShortWrite
		}
		buf = buf[n:]
	}
	return nil
}
