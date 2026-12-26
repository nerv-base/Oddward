// SPDX-License-Identifier: GPL-3.0-or-later

// Package helperipc authenticates a loopback byte stream between a launcher
// process and a cnhelper process running under Wine. It performs a one-time
// token challenge/response handshake and then hands the stream to the broker
// frame protocol. It does not provide frame encryption, heartbeats or
// reconnection.
package helperipc
