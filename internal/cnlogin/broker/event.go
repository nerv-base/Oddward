// SPDX-License-Identifier: GPL-3.0-or-later

package broker

import (
	"fmt"
	"io"

	"github.com/nerv-base/Oddward/internal/cnlogin/cnproto"
)

// EventKind classifies one decoded broker event without depending on the
// Windows sdkhost package. The values mirror sdkhost.EventKind.
type EventKind uint8

const (
	EventRegistration EventKind = iota + 1
	EventQuery
	EventOpenURL
	EventGamesUserInfo
	EventActivitySetup
	EventWebViewControl
	EventJSResponse
	EventLoginRequested
	EventLogout
	EventFailure
)

// Event carries decoded SDK metadata, never a raw SDK frame. Registration keys,
// query values and web URLs are sensitive and are omitted from all formatted output.
type Event struct {
	Kind        EventKind
	ConfigKey   [16]byte
	PreLoginKey [16]byte
	Query       cnproto.Query
	OpenURL     cnproto.OpenURLRequest
	Payload     []byte
	WebControl  cnproto.WebViewControl
	JSResponse  cnproto.JSResponse
	Err         error
}

func (e Event) Format(s fmt.State, _ rune) { _, _ = io.WriteString(s, "broker event{redacted}") }

// Zero releases sensitive event values after the consumer has copied them.
func (e *Event) Zero() {
	clear(e.ConfigKey[:])
	clear(e.PreLoginKey[:])
	e.Query = cnproto.Query{}
	e.OpenURL.Zero()
	clear(e.Payload)
	e.Payload = nil
	e.WebControl.Zero()
	e.JSResponse.Zero()
}
