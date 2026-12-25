package tapo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
)

// Login signs in with email + password (the app's TCAccountRepository flow):
// resolve the regional account API, then log in there.
func (c *Client) Login(ctx context.Context, username, password, terminalUUID string) (*Session, error) {
	raw, err := c.post(ctx, "getAccountStatusAndUrl", c.LoginBase+"/api/v2/account/getAccountStatusAndUrl",
		map[string]any{"appType": AppType, "cloudUserName": username}, nil, nil)
	if err != nil {
		return nil, err
	}
	var status struct {
		AccountAPIURL string `json:"accountApiUrl"`
	}
	if err := json.Unmarshal(raw, &status); err != nil || status.AccountAPIURL == "" {
		return nil, errors.New("tapo: getAccountStatusAndUrl returned no accountApiUrl")
	}
	if err := checkServerURL(status.AccountAPIURL); err != nil {
		return nil, fmt.Errorf("tapo: accountApiUrl: %w", err)
	}

	raw, err = c.post(ctx, "login", status.AccountAPIURL+"/api/v2/account/login", map[string]any{
		"appType":            AppType,
		"cloudPassword":      password,
		"cloudUserName":      username,
		"terminalUUID":       terminalUUID,
		"platform":           "Android",
		"appVersion":         AppVersion,
		"terminalName":       "Linux Desktop",
		"terminalMeta":       "Linux",
		"refreshTokenNeeded": true,
		"supportBindAccount": false,
	}, nil, nil)
	if err != nil {
		return nil, err
	}
	var r struct {
		Token          string `json:"token"`
		RefreshToken   string `json:"refreshToken"`
		AccountID      string `json:"accountId"`
		RegionCode     string `json:"regionCode"`
		CountryCode    string `json:"countryCode"`
		AppServerURLV2 string `json:"appServerUrlV2"`
		AppServerURL   string `json:"appServerUrl"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("tapo: login: bad result: %w", err)
	}
	if r.Token == "" {
		return nil, errors.New("tapo: login: no token in response")
	}
	if r.AppServerURLV2 == "" {
		return nil, errors.New("tapo: login: no appServerUrlV2 in response")
	}
	if err := checkServerURL(r.AppServerURLV2); err != nil {
		return nil, fmt.Errorf("tapo: appServerUrlV2: %w", err)
	}
	return &Session{
		Username:       username,
		Token:          r.Token,
		RefreshToken:   r.RefreshToken,
		AccountID:      r.AccountID,
		Region:         r.RegionCode,
		CountryCode:    r.CountryCode,
		AppServerURLV2: r.AppServerURLV2,
		AppServerURL:   r.AppServerURL,
		AccountAPIURL:  status.AccountAPIURL,
		TerminalUUID:   terminalUUID,
	}, nil
}

// checkServerURL accepts a server address the cloud handed us only over
// https (the password and token travel to it); plain http is allowed only
// to this machine, for tests.
func checkServerURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("not a server address: %q", raw)
	}
	switch {
	case u.Scheme == "https":
		return nil
	case u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()):
		return nil
	}
	return fmt.Errorf("refusing %q: the server must use https", raw)
}
