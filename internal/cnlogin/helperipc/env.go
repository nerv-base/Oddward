// SPDX-License-Identifier: GPL-3.0-or-later

package helperipc

import "os"

// Config is the helper-side connection material read from the dedicated
// runner environment.
type Config struct {
	Endpoint string
	Token    []byte
}

// TakeEnv reads and immediately removes the helper endpoint and token from the
// process environment. Removal happens even when the values are missing or
// malformed, so a later game launch cannot inherit them through os.Environ.
func TakeEnv() (Config, error) {
	endpoint, endpointOK := os.LookupEnv(EndpointEnv)
	tokenText, tokenOK := os.LookupEnv(TokenEnv)
	_ = os.Unsetenv(EndpointEnv)
	_ = os.Unsetenv(TokenEnv)
	if !endpointOK || !tokenOK || endpoint == "" {
		return Config{}, errConfig
	}
	token, err := decodeToken(tokenText)
	if err != nil {
		return Config{}, err
	}
	return Config{Endpoint: endpoint, Token: token}, nil
}
