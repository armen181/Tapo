package tapo

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Session is the cloud session after a successful login. JSON field names
// match the Flutter app's stored session.
type Session struct {
	Username       string `json:"username"`
	Token          string `json:"token"`
	RefreshToken   string `json:"refreshToken,omitempty"`
	AccountID      string `json:"accountId,omitempty"`
	Region         string `json:"region,omitempty"`
	CountryCode    string `json:"countryCode,omitempty"`
	AppServerURLV2 string `json:"appServerUrlV2"`
	AppServerURL   string `json:"appServerUrl,omitempty"`
	AccountAPIURL  string `json:"accountApiUrl,omitempty"`
	TerminalUUID   string `json:"terminalUuid"`
}

// Device is one entry of getDeviceListByPage.
type Device struct {
	DeviceID       string `json:"deviceId"`
	DeviceType     string `json:"deviceType"`
	Model          string `json:"deviceModel"`
	Alias          string `json:"alias"`
	Status         int    `json:"status"`
	HwVersion      string `json:"deviceHwVer"`
	FwVersion      string `json:"fwVer"`
	Role           string `json:"roleType"`
	Category       string `json:"category"`
	IP             string `json:"ip"`
	MAC            string `json:"deviceMac"`
	DeviceName     string `json:"deviceName"`
	AppServerURL   string `json:"appServerUrl"`
	AppServerURLV2 string `json:"appServerUrlV2"`
}

var tapoCamModel = regexp.MustCompile(`^C\d{2,3}`)

// IsCamera reports whether the device is a Tapo camera.
func (d Device) IsCamera() bool {
	t := strings.ToLower(d.DeviceType)
	if strings.Contains(t, "ipcamera") || strings.Contains(t, "camera") ||
		strings.Contains(strings.ToLower(d.Model), "camera") ||
		strings.Contains(strings.ToLower(d.Category), "camera") {
		return true
	}
	return tapoCamModel.MatchString(strings.TrimSpace(d.Model))
}

// Name is the human-readable name: alias, else device name, else id.
func (d Device) Name() string {
	if s := strings.TrimSpace(d.Alias); s != "" {
		return s
	}
	if s := strings.TrimSpace(d.DeviceName); s != "" {
		return s
	}
	return d.DeviceID
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// Slug is a URL- and shell-friendly name: "Front Door" → "front-door".
func (d Device) Slug() string {
	if s := slugify(d.Name()); s != "" {
		return s
	}
	return strings.ToLower(d.DeviceID)
}

func slugify(s string) string {
	return strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

// APIError is an error code returned by the Tapo cloud or by a device.
type APIError struct {
	Where string
	Code  int
	Msg   string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("tapo: %s: error %d: %s", e.Where, e.Code, e.Msg)
}

// CodeDeviceOffline is the cloud's "Device is offline" error.
const CodeDeviceOffline = -20571

// IsOffline reports whether err says the device is offline.
func IsOffline(err error) bool {
	var e *APIError
	return errors.As(err, &e) && e.Code == CodeDeviceOffline
}

// IsAuthError reports a cloud error code that means the session is no
// longer valid (sign in again); the Tapo app's CloudException list.
func IsAuthError(code int) bool {
	switch code {
	case -23029, -23003, -20684, -20681, -20677, -20676, -20675, -20661, -20651, -20615, -20607, -20004, -10306,
		-5001: // the IoT platform's "token expired"
		return true
	}
	return false
}
