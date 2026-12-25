// Package tapo is a client for the TP-Link Tapo cloud API, reverse-engineered
// from the Tapo Android app (com.tplink.iot 3.20.512).
package tapo

// Values hardcoded in the Tapo Android app (wq0.a.g/h/i, u.d()).
const (
	ClientID   = "4d11b6b9d5ea4d19a829adbb9714b057"
	SecretKey  = "6ed7d97f3e73467f8a5bab90b577ba4c"
	LoginBase  = "https://n-wap.i.tplinkcloud.com"
	AppType    = "TP-Link_Tapo_Android"
	AppVersion = "3.20.512"
)

// signTimestamp is fixed by the app; the cloud accepts it.
const signTimestamp = "9999999999"
