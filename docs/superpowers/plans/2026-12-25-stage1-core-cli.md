# Stage 1 — Core + CLI Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A cross-platform `tapo-go` command that signs in to the Tapo cloud, lists cameras, and streams any camera through a local URL that mpv/VLC can play (`login`, `logout`, `list`, `serve`, `play`, `capture`).

**Architecture:** `internal/tapo` (cloud client + signing + embedded CA) → `internal/relay` (relay negotiation, raw-TLS pull session, multipart parser) → `internal/media` (TS PID filter, raw H.264 sync) → `internal/hub` (per-camera lifecycle, rotation, fan-out) → `internal/server` (HTTP TS endpoints) → `cmd/tapo-go`. Credentials in the OS keychain via `internal/store`.

**Tech Stack:** Go 1.27 stdlib, `github.com/zalando/go-keyring`, `golang.org/x/term`.

**Spec:** `docs/superpowers/specs/2026-12-25-tapo-go-design.md` (protocol reference section is normative; the old app in `~/tapo_cam_viewer` is the tie-breaker).

## Global Constraints

- Module path `tapo-go`; `go 1.27`; `CGO_ENABLED=0`; must build for linux/windows/darwin × amd64/arm64 (`make cross`).
- Stage-1 dependencies: only `github.com/zalando/go-keyring` and `golang.org/x/term`.
- Certificate verification is never disabled (no `InsecureSkipVerify`); no plain-HTTP requests to TP-Link hosts.
- No OS-specific commands or paths outside `cmd/tapo-go/player.go`'s per-OS player lookup; use `filepath`, `os.UserConfigDir`.
- Keychain service name `tapo-go`; never read the old app's keychain entries.
- Default listen address `127.0.0.1:8080`; any non-loopback listen requires an access key.
- Protocol strings exactly as the spec's protocol reference (headers, JSON control messages incl. spaces, boundaries).
- Tests are offline by default; live checks only with `TAPO_USER`/`TAPO_PASS` (or `TAPO_CAPTURE`) set by the user.
- Every commit message ends with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus

1. Relay rotation every ~60 s while watching → the player keeps playing without reconnecting (Task 8 `TestHub_RotationKeepsViewer`).
2. Player closed / Ctrl+C during the 2–4 s negotiation → no relay session left running (Task 8 `TestHub_CloseDuringNegotiation`).
3. Camera offline or relay refusing → bounded retries, clear error, HTTP 502 / non-zero exit (Task 8 `TestHub_GivesUpAfterMaxFailures`, Task 9 `TestServer_GiveUp502`).
4. Saved session expired days later → silent re-login with the stored password, else "run `tapo-go login`" (Task 3 `TestRestore_*`).
5. Paused or slow player → bounded memory, other viewers unaffected, resumes at the next keyframe (Task 8 `TestHub_SlowViewerSkipsToKeyframe`, GOP cap).

---

### Task 1: Module scaffold, request signing, embedded CA

**Files:**
- Create: `go.mod`, `Makefile`, `.gitignore`, `internal/tapo/consts.go`, `internal/tapo/sign.go`, `internal/tapo/tls.go`, `internal/tapo/tapo_merged_ca.pem` (copy of `~/tapo_cam_viewer/assets/tapo_merged_ca.pem`)
- Test: `internal/tapo/sign_test.go`, `internal/tapo/tls_test.go`

**Interfaces:**
- Produces:
  - consts: `ClientID = "4d11b6b9d5ea4d19a829adbb9714b057"`, `SecretKey = "6ed7d97f3e73467f8a5bab90b577ba4c"`, `LoginBase = "https://n-wap.i.tplinkcloud.com"`, `AppType = "TP-Link_Tapo_Android"`, `AppVersion = "3.20.512"`
  - `func SignHeaders(urlPath string, body []byte, nonce string) map[string]string` — keys `Content-MD5`, `X-Authorization`, `signature-required`; nil/empty body signs `{}`
  - `func NewNonce() string` — RFC 4122 v4 from `crypto/rand`
  - `func RootCAs() (*x509.CertPool, error)` — system pool (empty pool if unavailable) + embedded PEM
  - `func TLSConfig() *tls.Config` — `RootCAs()`, `MinVersion: tls.VersionTLS12`

- [ ] **Step 1: Scaffold**

`go mod init tapo-go` (go 1.27). `Makefile` targets: `test` (`go test ./...`), `vet`, `cross` (`CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -o /dev/null ./...` for linux/windows/darwin × amd64/arm64), `dist` (same into `dist/tapo-go-$os-$arch[.exe]` from `./cmd/tapo-go`). `.gitignore`: `dist/`, `captures/`, `*.bin`.

- [ ] **Step 2: Write the failing tests**

```go
func TestSignHeaders_Golden(t *testing.T) {
	h := SignHeaders("/api/v2/account/login", []byte("{}"), "00000000-0000-4000-8000-000000000000")
	// golden values computed with openssl (md5 -binary | base64; sha1 -hmac SecretKey)
	if h["Content-MD5"] != "mZFLkyvTelC5g8XnyQrpOw==" { t.Fatal(h["Content-MD5"]) }
	want := "Timestamp=9999999999, Nonce=00000000-0000-4000-8000-000000000000, AccessKey=4d11b6b9d5ea4d19a829adbb9714b057, Signature=3aa1448138c13e806dd35097883c96453152f738"
	if h["X-Authorization"] != want { t.Fatalf("got %s", h["X-Authorization"]) }
	if h["signature-required"] != "true" { t.Fatal("missing signature-required") }
}
func TestSignHeaders_EmptyBodySignsBraces(t *testing.T) // SignHeaders(p, nil, n) == SignHeaders(p, []byte("{}"), n)
func TestNewNonce_V4(t *testing.T)                     // matches ^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$, two calls differ
func TestRootCAs_EmbeddedBundle(t *testing.T)          // embedded PEM parses to 10 certs, one with Subject.CommonName "TP-Link Cloud Root CA"; RootCAs() returns non-nil pool
func TestTLSConfig_Verifies(t *testing.T)              // InsecureSkipVerify == false, RootCAs != nil, MinVersion == tls.VersionTLS12
```

- [ ] **Step 3: Run** `go test ./internal/tapo/` → FAIL (undefined).
- [ ] **Step 4: Implement** `consts.go`, `sign.go` (signature = hex(hmac-sha1(SecretKey, md5b64+"\n"+"9999999999"+"\n"+nonce+"\n"+urlPath))), `tls.go` (`//go:embed tapo_merged_ca.pem`).
- [ ] **Step 5: Run** `go test ./internal/tapo/ && make cross` → PASS.
- [ ] **Step 6: Commit** `git add -A && git commit -m "Scaffold module, request signing, embedded TP-Link CA"`.

---

### Task 2: Cloud client — models, login, device list, passthrough, camera lookup

**Files:**
- Create: `internal/tapo/models.go`, `internal/tapo/client.go`, `internal/tapo/login.go`, `internal/tapo/devices.go`, `internal/tapo/find.go`
- Test: `internal/tapo/login_test.go`, `internal/tapo/devices_test.go`, `internal/tapo/find_test.go`

**Interfaces:**
- Consumes: Task 1 `SignHeaders`, `NewNonce`, `TLSConfig`, consts.
- Produces:
  - `type Session struct` — fields/JSON tags: `Username "username"`, `Token "token"`, `RefreshToken "refreshToken,omitempty"`, `AccountID "accountId,omitempty"`, `Region "region,omitempty"`, `CountryCode "countryCode,omitempty"`, `AppServerURLV2 "appServerUrlV2"`, `AppServerURL "appServerUrl,omitempty"`, `AccountAPIURL "accountApiUrl,omitempty"`, `TerminalUUID "terminalUuid"`
  - `type Device struct` — `DeviceID "deviceId"`, `DeviceType "deviceType"`, `Model "deviceModel"`, `Alias "alias"`, `Status int "status"`, `HwVersion "deviceHwVer"`, `FwVersion "fwVer"`, `Role "roleType"`, `Category "category"`, `IP "ip"`, `MAC "deviceMac"`, `DeviceName "deviceName"`, `AppServerURL "appServerUrl"`, `AppServerURLV2 "appServerUrlV2"`
  - `func (d Device) IsCamera() bool` — type contains `IPCAMERA` (case-insensitive) or `camera` in type/model/category, or model matches `^C\d{2,3}`
  - `func (d Device) Name() string` — Alias, else DeviceName, else DeviceID
  - `func (d Device) Slug() string` — lowercase Name, runs of non-`[a-z0-9]` → `-`, trimmed `-`; empty → lowercase DeviceID
  - `type APIError struct{ Where string; Code int; Msg string }`, `Error()` = `tapo: <Where>: error <Code>: <Msg>`; `func IsOffline(err error) bool` (Code -20571)
  - `type Client struct{ HTTP *http.Client; LoginBase string }`; `func NewClient() *Client` (TLSConfig, 30 s timeout)
  - `func (c *Client) Login(ctx context.Context, username, password, terminalUUID string) (*Session, error)`
  - `func (c *Client) Devices(ctx context.Context, s *Session) ([]Device, error)`
  - `func (c *Client) Passthrough(ctx context.Context, s *Session, d Device, method string, params map[string]any) (map[string]any, error)`
  - `func FindCamera(devices []Device, query string) (Device, error)` — cameras only; order: exact DeviceID, case-insensitive Name, Slug, unique case-insensitive substring of Name; errors name the candidates

Request rules (spec "Login" / "Authenticated cloud calls"): every call is signed with the URL path; JSON errors are `errorCode` or `error_code` ≠ 0 → `*APIError`; non-JSON → error with HTTP status. With a session, query params `token, appName=TP-Link_Tapo_Android, appVer=3.20.512, termID, ospf=Android, locale=en_US, brand=TPLINK, termMeta=1, termName=Linux Desktop, model=Linux` are added (keep these values: they are what the cloud has accepted). Login body exactly as `tapo_api_client.dart` `login()` (`platform "Android"`, `terminalName "Linux Desktop"`, `terminalMeta "Linux"`, `refreshTokenNeeded true`, `supportBindAccount false`). User-Agent `Tapo AndroidClient/3.20.512`.

- [ ] **Step 1: Write the failing tests** (all against `httptest.NewServer`, `Client{HTTP: srv.Client(), LoginBase: srv.URL}`)

```go
func TestLogin_Flow(t *testing.T)
// server: /api/v2/account/getAccountStatusAndUrl asserts body appType=="TP-Link_Tapo_Android", cloudUserName=="me@x";
//   returns {"error_code":0,"result":{"accountApiUrl":"<srv.URL>"}}
// /api/v2/account/login asserts cloudPassword=="pw", terminalUUID=="T-1", platform=="Android", appVersion=="3.20.512",
//   refreshTokenNeeded==true; re-computes SignHeaders(r.URL.Path, body, nonceFromHeader) and requires equal X-Authorization;
//   returns result {token:"tok", refreshToken:"rt", appServerUrlV2:"https://n-aps1-wap.i.tplinkcloud.com", accountId:"a1", regionCode:"ap"}
// assert Session{Username:"me@x", Token:"tok", RefreshToken:"rt", AppServerURLV2:..., AccountAPIURL: srv.URL, TerminalUUID:"T-1", Region:"ap", AccountID:"a1"}
func TestLogin_CloudError(t *testing.T)      // login returns {"error_code":-20601,"msg":"wrong pw"} → errors.As *APIError with Code -20601
func TestLogin_NoToken(t *testing.T)         // result without token → error
func TestDevices_QueryAndBody(t *testing.T)  // asserts query token=tok, appName, appVer, termID=T-1, ospf, brand, locale; no "token" header; body {"index":0,"limit":100};
                                             // returns a C200 SMART.IPCAMERA + a HOMEWIFISYSTEM Deco → len 2, [0].IsCamera(), ![1].IsCamera()
func TestPassthrough_UsesDeviceHost(t *testing.T) // device.AppServerURLV2 = srv2.URL; srv2 asserts /api/v2/common/passthrough, X-Source "tapo-app", X-Brand "TPLINK",
                                             // X-Client-Id "T-1", User-Agent "p2p-client-native/0.0.1", body {"requestData":{"method":"getLedStatus","params":{}},"deviceId":"D1"};
                                             // returns {"error_code":0,"result":{"response":{"error_code":0,"result":{"enabled":"on"}}}} → map["enabled"]=="on"
func TestPassthrough_DeviceError(t *testing.T) // response.error_code -40401 → *APIError Code -40401
func TestPassthrough_Offline(t *testing.T)     // top-level {"error_code":-20571,"msg":"Device is offline"} → IsOffline(err)
func TestIsCamera(t *testing.T)   // table: {SMART.IPCAMERA,C100}:true {HOMEWIFISYSTEM,Deco X20}:false {"",C210}:true {"",CX}:false
func TestSlug(t *testing.T)       // "Front Door"→"front-door", "  Garage #2 "→"garage-2", alias ""+DeviceName ""→lower(DeviceID)
func TestFindCamera(t *testing.T) // by ID; "front door"; "front-door"; "gar" (unique) ; "o" ambiguous → error mentions both names;
                                  // "zzz" → error lists available names; non-camera devices never match
```

- [ ] **Step 2: Run** `go test ./internal/tapo/` → FAIL.
- [ ] **Step 3: Implement** the files above; `postJSON(ctx, url string, body any, s *Session, extra map[string]string) (map[string]any, error)` is the shared private helper.
- [ ] **Step 4: Run** `go test ./internal/tapo/` → PASS.
- [ ] **Step 5: Commit** `"Cloud client: login, device list, passthrough, camera lookup"`.

---

### Task 3: Keychain store, sign-in and session restore

**Files:**
- Create: `internal/store/store.go`, `internal/store/account.go`
- Test: `internal/store/store_test.go`, `internal/store/account_test.go`

**Interfaces:**
- Consumes: Task 2 `tapo.Session`, `tapo.Device`, `*tapo.APIError`.
- Produces:
  - `const Service = "tapo-go"`; keychain keys `terminal-uuid`, `session` (JSON), `password`
  - `type Keyring interface{ Get(service, user string) (string, error); Set(service, user, secret string) error; Delete(service, user string) error }`
  - `var ErrNotFound`, `var ErrSignedOut = errors.New("not signed in: run `tapo-go login`")`, `var ErrNotSaved` (signed in but keychain write failed)
  - `func New() *Store` (go-keyring adapter; `keyring.ErrNotFound` → `ErrNotFound`), `func NewWith(kr Keyring) *Store`
  - `func (s *Store) TerminalUUID() (string, error)` — create + persist a v4 UUID when missing; stable afterwards
  - `func (s *Store) SaveSession(sess *tapo.Session, password string) error` — `""` deletes any stored password
  - `func (s *Store) LoadSession() (*tapo.Session, string, error)` — `ErrNotFound` when absent
  - `func (s *Store) Clear() error` — removes session + password, keeps terminal UUID; missing entries are not errors
  - `type Cloud interface{ Login(ctx context.Context, user, pass, termUUID string) (*tapo.Session, error); Devices(ctx context.Context, s *tapo.Session) ([]tapo.Device, error) }`
  - `func SignIn(ctx context.Context, c Cloud, st *Store, user, pass string, remember bool) (*tapo.Session, error)` — on keychain failure returns the session **and** an error wrapping `ErrNotSaved`; if `TerminalUUID()` fails it uses a fresh in-memory UUID
  - `func Restore(ctx context.Context, c Cloud, st *Store) (*tapo.Session, error)` — rules: no session → `ErrSignedOut`; `Devices` (8 s timeout) OK → stored session; `*tapo.APIError` → re-login with stored password + same terminal UUID, save, return; no password → error wrapping `ErrSignedOut`; any other error (network) → stored session unchanged

- [ ] **Step 1: Write the failing tests** (in-memory `memKeyring` fake with optional `failSet`; fake `Cloud` counting calls)

```go
func TestTerminalUUID_Stable(t *testing.T)            // two calls equal, v4 format, persisted under "terminal-uuid"
func TestSaveLoad_RoundTrip(t *testing.T)            // SaveSession(s,"pw") → LoadSession == (s,"pw"); SaveSession(s,"") → password ""
func TestClear_KeepsTerminalUUID(t *testing.T)       // after Clear: LoadSession → ErrNotFound; TerminalUUID unchanged; Clear twice OK
func TestRestore_NoSession(t *testing.T)             // errors.Is(err, ErrSignedOut)
func TestRestore_Valid(t *testing.T)                 // Devices ok → same session, Login never called
func TestRestore_ExpiredWithPassword(t *testing.T)   // Devices → &tapo.APIError{Code:-20651}; Login called with (username,"pw",stored TerminalUUID); new session saved
func TestRestore_ExpiredNoPassword(t *testing.T)     // errors.Is(err, ErrSignedOut)
func TestRestore_NetworkError(t *testing.T)          // Devices → errors.New("dial tcp: timeout") → stored session, Login not called
func TestSignIn_NoRemember(t *testing.T)             // remember=false → no password stored, session stored
func TestSignIn_KeychainFailure(t *testing.T)        // failSet → session != nil && errors.Is(err, ErrNotSaved)
```

- [ ] **Step 2: Run** `go test ./internal/store/` → FAIL.
- [ ] **Step 3: Implement**; `go get github.com/zalando/go-keyring@v0.2.9`.
- [ ] **Step 4: Run** `go test ./internal/store/ && make cross` → PASS.
- [ ] **Step 5: Commit** `"Keychain store, sign-in and session restore"`.

---

### Task 4: Relay negotiation

**Files:**
- Create: `internal/relay/negotiate.go`
- Test: `internal/relay/negotiate_test.go`

**Interfaces:**
- Consumes: `tapo.Session`, `tapo.Device`, `*tapo.APIError`, `tapo.TLSConfig`.
- Produces:
  - `type StreamInfo struct{ URL, Host, Path, AuthToken, ClientUUID, ClientModel string }` — `Host` = URL authority (`host[:port]`), `Path` = `path?query`, `AuthToken` = login token, `ClientUUID` = terminal UUID, `ClientModel` = `Model` else `DeviceType`
  - `type Negotiator struct{ HTTP *http.Client; BaseURL func(region string) string; Calls int; Pause time.Duration; Resolution string }`
  - `func NewNegotiator(c *http.Client) *Negotiator` — BaseURL `https://{region}-cipc-api.i.tplinkcloud.com`, Calls 2, Pause 2 s, Resolution `VGA`
  - `func Region(appServerURLV2 string) string` — `^n-([a-z0-9]+)-wap` on the host, default `aps1`
  - `func (n *Negotiator) StreamInfo(ctx context.Context, s *tapo.Session, d tapo.Device) (*StreamInfo, error)` — POSTs `/v2/relay/request` `Calls` times with `Pause` between, uses the last answer; `result` or `data` object; `relayUrl` else `relayBussinessUrl`

Headers and body exactly per spec "Relay negotiation" (`X-Request-Signature` = 10 random chars from `[0-9a-zA-Z]`, fresh per call).

- [ ] **Step 1: Write the failing tests**

```go
func TestRegion(t *testing.T) // "https://n-aps1-wap.i.tplinkcloud.com"→"aps1"; "https://n-euw1-wap-gw.tplinkcloud.com"→"euw1"; "https://x.example"→"aps1"
func TestStreamInfo_RequestShape(t *testing.T)
// server asserts POST /v2/relay/request; Authorization=="tok"; User-Agent=="Tapo_APP/3.20.512_Android/Android 15";
// X-Client-Id=="T-1"; X-Source=="tapo-app"; X-Brand=="TPLINK"; X-Ca-Type=="cloud-self"; X-Request-Signature =~ ^[0-9A-Za-z]{10}$;
// body (decoded with UseNumber) equals {"deviceId":"D1","deviceType":"SMART.IPCAMERA","playerId":"T-1","cloudType":2,"rootCaVer":"1",
//   "dataTimeoutCount":0,"streamType":0,"preConnection":0,"resolution":"VGA"};
// returns {"error_code":0,"result":{"relayUrl":"https://relay.example:443/relayservice?deviceid=D1&type=video"}}
// n := &Negotiator{HTTP: srv.Client(), BaseURL: func(string) string { return srv.URL }, Calls: 2, Pause: 0, Resolution: "VGA"}
// assert hits==2, info.Host=="relay.example:443", info.Path=="/relayservice?deviceid=D1&type=video", AuthToken=="tok", ClientModel=="C200"
func TestStreamInfo_UsesLastAnswer(t *testing.T)        // first answer url A, second url B → info.URL == B
func TestStreamInfo_BussinessURLFallback(t *testing.T)  // only relayBussinessUrl → used
func TestStreamInfo_APIError(t *testing.T)              // {"error_code":-1100,"msg":"invalid params"} → *tapo.APIError Code -1100
func TestStreamInfo_NoURL(t *testing.T)                 // result {} → error mentioning relayUrl
func TestStreamInfo_CancelDuringPause(t *testing.T)     // Pause 5 s, cancel after first call → returns context.Canceled within 200 ms
```

- [ ] **Step 2: Run** `go test ./internal/relay/` → FAIL.
- [ ] **Step 3: Implement** `negotiate.go`.
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `"Relay negotiation"`.

---

### Task 5: Relay wire format — request head, control parts, multipart parser

**Files:**
- Create: `internal/relay/wire.go`, `internal/relay/multipart.go`
- Test: `internal/relay/wire_test.go`, `internal/relay/multipart_test.go`

**Interfaces:**
- Consumes: Task 4 `StreamInfo`.
- Produces:
  - `const ClientBoundary = "--client-stream-boundary--"`, `const DeviceBoundary = "--device-stream-boundary--"`
  - `const HeartbeatJSON = `{"type": "notification", "params": {"event_type": "heartbeat"}}`` (63 bytes), `const StreamSequenceJSON = `{"type": "notification", "params": {"event_type": "stream_sequence"}}``
  - `func PreviewJSON(seq int) string` → `{"type": "request", "seq": <seq>, "params": {"preview": {"streams": [0, 1], "channels": [0], "resolutions": ["VGA"], "audio": ["default"]}}}`
  - `func StopJSON(seq int) string` → `{"type": "request", "seq": <seq>, "params": {"stop": "preview"}}`
  - `type Header struct{ Key, Value string }`; `func JSONPart(json string, extra ...Header) []byte` → `"--" + ClientBoundary + "\r\n" + "Content-Type: application/json\r\n" + "Content-Length: <len>\r\n" + extras ("K: V\r\n") + "\r\n" + json + "\r\n"`
  - `func RequestHead(info *StreamInfo, lineEnd string) []byte` — lines (each + lineEnd), in order: `POST <Path> HTTP/1.1`, `User-Agent: Client=TP-Link_Tapo_Android Android Tapo_APP/1.3`, `Host: <Host>`, `Keep-Relay: 300`, `Accept: */*`, `Content-Type: multipart/mixed; boundary=--client-stream-boundary--`, `Content-Length: 9223372036854775807`, `X-token: <AuthToken>`, `X-Client-Model: <ClientModel>`, `X-Client-UUID: <ClientUUID>`, `X-Redirect-Times: 0`, `X-Pull-Mode: 2`, `X-Version: 2.0`, `X-Arrive-Latency: 0`, `Connection: keep-alive`, then an empty line (lineEnd), then `JSONPart(HeartbeatJSON)`
  - `type PartInfo struct{ ContentType string; Length int /* -1 = unknown */; Sequence int /* 0 = absent */; Video, TS bool }`
  - `type Parser struct{ OnStatus func(code int); OnPart func(PartInfo); OnVideo func(b []byte, ts bool); OnJSON func(body []byte) }` (nil callbacks allowed)
  - `func (p *Parser) Feed(data []byte)`, `func (p *Parser) Reset()`

Parser algorithm (port of `_onUpstreamData`/`_feedMultipart`):
1. Until the first `\r\n\r\n`: buffer the HTTP head; parse the status code from the first line → `OnStatus`.
2. `wantBoundary`: find the earliest occurrence of either boundary string; none → keep only the last `len(boundary)` bytes.
3. `headers`: up to `\r\n\r\n` (more than 8192 bytes without it → drop buffer, back to step 2). Parse `Content-Type` (lowercased, trimmed; may be empty), `Content-Length`, `X-Data-Sequence`, case-insensitive. `TS = ct contains "mp2t" || "mpeg"`; `TS` sets `seenTS` for the session; `Video = !contains(ct,"json") && (!seenTS || !contains(ct,"audio"))`. Call `OnPart`.
4. `body`: known length → pass bytes through as they arrive (video → `OnVideo`, else accumulate) until exhausted; unknown length → body ends right before the earliest `"\r\n" + <either boundary>`; while not found, pass through all but the last `len(boundary)+2` bytes. JSON/other parts → `OnJSON(body)` once complete (non-video, non-JSON parts are discarded). Back to step 2.

`OnVideo` slices must be safe to retain (copy out of the internal buffer).

- [ ] **Step 1: Write the failing tests**

```go
func TestRequestHead_GoldenCRLF(t *testing.T) // exact bytes for info{Host:"relay.example:443", Path:"/relayservice?deviceid=D1", AuthToken:"tok", ClientUUID:"T-1", ClientModel:"C200"}
func TestRequestHead_LF(t *testing.T)         // head lines end "\n" (no "\r\n" before the blank line), trailing hello part still uses "\r\n"
func TestHeartbeatJSON_Length(t *testing.T)    // len(HeartbeatJSON)==63 and JSONPart(HeartbeatJSON) contains "Content-Length: 63\r\n"
func TestJSONPart_Extras(t *testing.T)         // JSONPart(StreamSequenceJSON, Header{"X-Data-Received","50"}, Header{"X-Session-Id","S1"}) == exact expected bytes
func TestPreviewAndStopJSON(t *testing.T)      // PreviewJSON(3), StopJSON(4) == exact strings above
// multipart: helper part(boundary, ct string, body []byte, withLength bool, seq int) []byte builds "\r\n--"+boundary+"\r\n"+headers+"\r\n"+body
func TestParser_Status(t *testing.T)              // "HTTP/1.1 200 OK\r\n...\r\n\r\n" → OnStatus(200); "HTTP/1.1 401 Unauthorized" → 401
func TestParser_TSAndJSON(t *testing.T)           // device boundary; JSON {"session_id":"S1"} + video/mp2t 376 bytes → OnJSON once == JSON; OnVideo concat == TS bytes, ts==true
func TestParser_MixedBoundaries(t *testing.T)     // part 1 device boundary, part 2 client boundary → both bodies delivered
func TestParser_NoContentLength(t *testing.T)     // video part without Content-Length → exact body (terminator not included)
func TestParser_EmptyContentType(t *testing.T)    // ct "" → PartInfo{Video:true, TS:false}, body forwarded
func TestParser_AudioAfterTS(t *testing.T)        // audio/aac before any TS → forwarded; after a mp2t part → not forwarded
func TestParser_Sequence(t *testing.T)            // "X-Data-Sequence: 42" → PartInfo.Sequence==42
func TestParser_GarbageHeadersResync(t *testing.T)// boundary + 9000 bytes without CRLFCRLF, then a valid part → valid part delivered
func TestParser_SplitInvariance(t *testing.T)     // one synthetic stream with all of the above fed whole, 1 byte at a time, and in seeded random chunks (rand.New(rand.NewPCG(1,2)))
                                                  // → identical OnVideo concat, OnJSON list, OnPart list
```

- [ ] **Step 2: Run** `go test ./internal/relay/` → FAIL.
- [ ] **Step 3: Implement** `wire.go`, `multipart.go`.
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `"Relay wire format and multipart parser"`.

---

### Task 6: TS filter and raw H.264 sync

**Files:**
- Create: `internal/media/tsfilter.go`, `internal/media/annexb.go`, `internal/media/mediatest/mediatest.go`
- Test: `internal/media/tsfilter_test.go`, `internal/media/annexb_test.go`

**Interfaces:**
- Produces:
  - `const PacketSize = 188`
  - `func NewTSFilter() *TSFilter`; `func (f *TSFilter) Write(b []byte) []byte` (whole kept packets, freshly allocated); `func (f *TSFilter) ResetCarry()` (new upstream session; keeps PIDs); `func (f *TSFilter) VideoPID() int` (-1 unknown)
  - `func ContainsSPS(b []byte) bool` — a start code `00 00 01` followed by a NAL with `b&0x1F == 7`
  - `type AnnexBSync struct`; `func (s *AnnexBSync) Write(b []byte) []byte`; `func (s *AnnexBSync) Reset()`
  - package `mediatest`: `func Packet(pid int, pusi bool, payload []byte) []byte` (188 bytes, payload-only, 0xFF padded), `func PAT(pmtPID int) []byte`, `func PMT(pmtPID int, streams ...Stream) []byte` with `type Stream struct{ Type, PID int }`, `func H264Keyframe() []byte` (`00 00 00 01 67 …` SPS + `00 00 00 01 65 …`), `func H264Delta() []byte` (`00 00 00 01 41 …`)

TS filter rules (port of `_emit`/`_keepTsPacket`/`_parseTable`): if a chunk doesn't start with 0x47 and there is no carry, look in the first 1024 bytes for `i` with 0x47 at `i`, `i+188`, `i+376`; none → drop the chunk. Carry partial packets across writes. Keep PID 0 and PMT PIDs (parse PAT/PMT sections on PUSI packets, honouring adaptation field and pointer_field); keep only the first PMT stream with type in {0x1B, 0x24, 0x10, 0x02, 0x1F}; drop everything else. Before the video PID is known, drop non-table packets, counting them; from the 601st dropped packet on, forward everything (fallback).

AnnexB rules (port of the raw path): drop bytes until the first SPS (3- or 4-byte start code; detect across write boundaries using an 8-byte tail); output starts at that start code; after 2 MiB scanned without an SPS, pass everything through.

- [ ] **Step 1: Write the failing tests**

```go
func TestTSFilter_KeepsTablesAndVideo(t *testing.T) // PAT(0x1000), PMT(0x1000, {0x1B,0x100}, {0x90,0x101}), 3×video 0x100, 3×data 0x101
                                                    // → output == PAT+PMT+3 video packets; VideoPID()==0x100
func TestTSFilter_SplitWrites(t *testing.T)         // same input in 100-byte writes → identical output
func TestTSFilter_Realign(t *testing.T)             // 50 junk bytes + stream → output starts with the PAT packet
func TestTSFilter_NonTSDropped(t *testing.T)        // 4000 seeded random bytes without a sync grid → empty output
func TestTSFilter_DropsBeforePMT(t *testing.T)      // video 0x100 before PAT/PMT is dropped; after tables it is kept
func TestTSFilter_NoPMTFallback(t *testing.T)       // 601 video packets, no tables → exactly 1 packet forwarded
func TestTSFilter_ResetCarryKeepsPID(t *testing.T)  // tables, half a packet, ResetCarry(), video packet → video kept, half packet gone
func TestContainsSPS(t *testing.T)                  // 00 00 01 67 true; 00 00 00 01 27 true (type 7); 00 00 01 41 false; short slices false
func TestAnnexBSync_DropsUntilSPS(t *testing.T)     // junk + H264Delta() + H264Keyframe() → output == H264Keyframe()
func TestAnnexBSync_SPSAcrossWrites(t *testing.T)   // keyframe split between "…00 00" and "01 67…" → output starts 00 00 01 67
func TestAnnexBSync_GiveUp(t *testing.T)            // 2 MiB + 1 of zero-free junk → subsequent writes pass through unchanged
```

- [ ] **Step 2: Run** `go test ./internal/media/...` → FAIL.
- [ ] **Step 3: Implement**.
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `"TS PID filter and raw H.264 sync"`.

---

### Task 7: Relay pull session (raw TLS + control channel)

**Files:**
- Create: `internal/relay/session.go`
- Test: `internal/relay/session_test.go`

**Interfaces:**
- Consumes: Tasks 4–5 (`StreamInfo`, `RequestHead`, `JSONPart`, JSON constants, `Parser`), Task 1 `tapo.TLSConfig`.
- Produces:
  - `type DialOptions struct{ TLSConfig *tls.Config; LineEnd string; Heartbeat time.Duration; AckEvery int; Dial func(ctx context.Context, addr string) (net.Conn, error); Raw io.Writer; OnVideo func(b []byte, ts bool); OnEvent func(msg string) }` — defaults: `tapo.TLSConfig()`, `"\r\n"`, 15 s, 25, TLS dial to `info.Host` (port 443 if absent) with `ServerName` = hostname and a 10 s timeout
  - `func Dial(ctx context.Context, info *StreamInfo, opt DialOptions) (*Session, error)` — connect, write `RequestHead` then `JSONPart(PreviewJSON(0))`, start the reader and heartbeat goroutines; cancelling `ctx` closes the session
  - `func (s *Session) Done() <-chan struct{}`, `func (s *Session) Err() error`, `func (s *Session) BytesReceived() int64`
  - `func (s *Session) Close() error` — idempotent; best-effort `JSONPart(StopJSON(1), X-Session-Id)` with a 500 ms write deadline, then close
  - `type StatusError struct{ Code int }` — relay answered non-200; session ends with it

Behaviour: all writes serialized by a mutex. Track `session_id` from JSON parts (`"session_id"\s*:\s*"([^"]+)"`). On each video `PartInfo` with `Sequence > 0` and `Sequence - lastAck >= AckEvery`: write `JSONPart(StreamSequenceJSON, {X-Data-Received, <seq>}, {X-Session-Id, <id>} if known)`. Report status, session id and `event_type` values (except heartbeat) via `OnEvent`.

- [ ] **Step 1: Write the failing tests** (fake relay on a loopback TCP listener; `opt.Dial` dials it in plain TCP)

```go
func TestSession_HeadPreviewHeartbeat(t *testing.T) // fake reads: head has "POST /relayservice?x=1 HTTP/1.1\r\n", "X-token: tok\r\n",
                                                   // "Content-Length: 9223372036854775807\r\n"; then hello part, then a part containing "\"preview\"";
                                                   // Heartbeat 50ms → a heartbeat part arrives within 500ms
func TestSession_VideoAndAcks(t *testing.T)        // fake writes 200 head (multipart; boundary=--device-stream-boundary--), JSON {"session_id":"S1"},
                                                   // 30 mp2t parts of 188 bytes with X-Data-Sequence 1..30 → OnVideo total 5640 bytes, ts==true;
                                                   // fake receives a part with "X-Data-Received: 25\r\n" and "X-Session-Id: S1\r\n"
func TestSession_StatusError(t *testing.T)         // "HTTP/1.1 401 Unauthorized\r\n\r\n" → Done closes; errors.As(Err(), *StatusError{401})
func TestSession_CloseSendsStop(t *testing.T)      // after S1 known, Close() → fake reads a part containing "\"stop\": \"preview\"" and "X-Session-Id: S1"; Done closed; 2nd Close nil
func TestSession_RelayCloses(t *testing.T)         // fake closes conn → Done within 1 s
func TestSession_ContextCancel(t *testing.T)       // cancel ctx → Done within 1 s, fake sees the stop part
func TestSession_RawTap(t *testing.T)              // Raw buffer == every byte the fake sent
func TestDial_VerifiesCertificates(t *testing.T)   // tls.Listen with a self-signed cert (httptest's); Dial with default opts to 127.0.0.1:port
                                                   // → error, errors.As x509.UnknownAuthorityError (or tls.CertificateVerificationError)
```

- [ ] **Step 2: Run** `go test ./internal/relay/` → FAIL.
- [ ] **Step 3: Implement** `session.go`.
- [ ] **Step 4: Run** `go test -race ./internal/relay/` → PASS.
- [ ] **Step 5: Commit** `"Relay pull session over verified TLS with control channel"`.

---

### Task 8: Hub — per-camera stream lifecycle and fan-out

**Files:**
- Create: `internal/hub/hub.go`, `internal/hub/manager.go`
- Test: `internal/hub/hub_test.go`, `internal/hub/manager_test.go`

**Interfaces:**
- Consumes: `relay.StreamInfo`; Task 6 `TSFilter`, `AnnexBSync`, `ContainsSPS`, `mediatest`; `tapo.Device`.
- Produces:
  - `type Upstream interface{ Done() <-chan struct{}; Err() error; Close() error }` (`*relay.Session` satisfies it)
  - `type Config struct{ Name string; Negotiate func(ctx context.Context) (*relay.StreamInfo, error); Dial func(ctx context.Context, info *relay.StreamInfo, onVideo func(b []byte, ts bool)) (Upstream, error); Grace time.Duration; Backoff []time.Duration; MaxFailures int; ViewerBuffer int; MaxGOPBytes int; Logf func(string, ...any) }` — defaults: Grace 10 s, Backoff 1,2,4,8 s (last repeats), MaxFailures 6, ViewerBuffer 1024 chunks, MaxGOPBytes 8 MiB
  - `type Format int` with `FormatUnknown`, `FormatTS`, `FormatH264`
  - `func New(cfg Config) *Hub`; `func (h *Hub) Subscribe() *Viewer`; `func (h *Hub) Format() Format`; `func (h *Hub) Running() bool`; `func (h *Hub) Close()` (stop now, close all viewers)
  - `type Viewer struct{ C <-chan []byte /* immutable chunks */ }`; `func (v *Viewer) Close()` (idempotent); `func (v *Viewer) Err() error` (why the hub closed `C`; nil when the viewer closed itself)
  - `func NewManager(newHub func(d tapo.Device) *Hub) *Manager`; `func (m *Manager) Hub(d tapo.Device) *Hub` (one per DeviceID, lazy); `func (m *Manager) Close()`

Rules:
- First `Subscribe` on an idle hub starts the run loop with a fresh context. Run loop: `Negotiate` → if ctx done, stop → `Dial` → if ctx done, `Close` the upstream and stop → wait for `Done` or ctx. A session that delivered video bytes resets the failure count and re-negotiates immediately; a failed negotiate/dial or a session with no video counts as a failure and waits `Backoff[min(n-1, len-1)]`. At `MaxFailures` consecutive failures: close every viewer with `Err` = `fmt.Errorf("gave up after %d attempts: %w", n, last)` and go idle.
- Each new upstream: `filter.ResetCarry()`, `annexb.Reset()` (PIDs survive rotations).
- `onVideo(b, ts)`: route through `TSFilter` (ts) or `AnnexBSync` (raw); set `Format`; empty output → return. `key := ContainsSPS(out)`. GOP cache: key → reset to `[out]`; else append while total ≤ MaxGOPBytes (over the cap → clear until the next key). Fan-out: a viewer waiting for a key skips non-key chunks; non-blocking send; full channel → viewer waits for the next key chunk.
- `Subscribe` on a running hub: pre-fill the new viewer with the GOP cache (if it doesn't fit in ViewerBuffer, wait for the next key instead); empty cache → wait for a key. Cancels a pending grace stop.
- Last viewer `Close` → grace timer → cancel ctx, run loop closes the upstream (stop preview sent by `relay.Session.Close`).

- [ ] **Step 1: Write the failing tests** (fake `Negotiate`/`Dial`: `fakeUp{done chan struct{}; closed atomic.Bool}`, Dial records the `onVideo` callback; raw H.264 via `mediatest.H264Keyframe/Delta` unless stated)

```go
func TestHub_StartsOnFirstViewer(t *testing.T)        // Subscribe → Negotiate 1×, Dial 1×; push keyframe → viewer receives it; Format()==FormatH264
func TestHub_TSPath(t *testing.T)                     // push PAT+PMT+video packet with SPS payload (ts=true) → viewer gets filtered TS; Format()==FormatTS
func TestHub_LateJoinerGetsGOP(t *testing.T)          // push K, P1, P2 → 2nd Subscribe receives K, P1, P2 in order before live data
func TestHub_RotationKeepsViewer(t *testing.T)        // after data, close fake upstream → Negotiate 2×; new upstream data reaches the same viewer; C never closed
func TestHub_StopsAfterGrace(t *testing.T)            // Grace 50ms; Close viewer → within 200ms upstream closed, Running()==false, no further Negotiate
func TestHub_ResubscribeDuringGrace(t *testing.T)     // Close then Subscribe within Grace → upstream still open, Negotiate still 1×
func TestHub_CloseDuringNegotiation(t *testing.T)     // Negotiate blocks until released; viewer Close (Grace 10ms); release → Dial never called
func TestHub_CloseDuringDial(t *testing.T)            // Dial blocks, returns upstream after ctx cancel → that upstream is closed within 200ms
func TestHub_GivesUpAfterMaxFailures(t *testing.T)    // Negotiate always errors "boom"; Backoff [1ms]; MaxFailures 3 → C closed; Err() contains "gave up after 3" and "boom"; Negotiate 3×
func TestHub_NoDataSessionIsFailure(t *testing.T)     // upstream closes immediately without video; MaxFailures 2 → viewer Err set
func TestHub_SlowViewerSkipsToKeyframe(t *testing.T)  // ViewerBuffer 2, viewer A unread, viewer B reads all: push K,P,P,P → drain A (2 chunks);
                                                      // push P (A must not get it), push K3 → A's next chunk == K3; B received every chunk
func TestHub_GOPCap(t *testing.T)                     // MaxGOPBytes 1000: K then 10×200-byte P → late joiner waits for the next key (gets nothing until K2)
func TestManager_OneHubPerDevice(t *testing.T)        // Hub(d) twice → same pointer; different DeviceID → different
func TestManager_CloseStopsAll(t *testing.T)          // two running hubs → Close → both upstreams closed, viewers' C closed
```

- [ ] **Step 2: Run** `go test ./internal/hub/` → FAIL.
- [ ] **Step 3: Implement** `hub.go`, `manager.go`.
- [ ] **Step 4: Run** `go test -race -count=3 ./internal/hub/` → PASS.
- [ ] **Step 5: Commit** `"Per-camera hub: lifecycle, rotation, fan-out"`.

---

### Task 9: HTTP stream server

**Files:**
- Create: `internal/server/server.go`
- Test: `internal/server/server_test.go`

**Interfaces:**
- Consumes: `hub.Hub`, `hub.Viewer`, `hub.Format`, `tapo.Device`, `tapo.FindCamera`.
- Produces:
  - `type Source interface{ Cameras() []tapo.Device; Hub(d tapo.Device) *hub.Hub }`
  - `type Options struct{ AccessKey string; FirstDataTimeout time.Duration }` (`""` = no auth; timeout default 30 s)
  - `func New(src Source, opt Options) http.Handler`

Routes: `GET /api/cameras` → JSON array of `{"id","name","slug","model","status","stream"}` (cameras only, `stream` = `/cam/<slug>.ts`). `GET /cam/{name}` (`name` may end in `.ts` or `.h264`, stripped) → `FindCamera` (404 with its error text) → `Subscribe` → wait for the first chunk up to `FirstDataTimeout` (timeout → 504; `C` closed → 502 with `Viewer.Err()`), then `Content-Type: video/mp2t` (TS) or `video/h264` (raw), `Cache-Control: no-cache`, write + flush every chunk until the client disconnects or `C` closes; always `viewer.Close()`. With `AccessKey`: every request needs `?key=` or `X-Access-Key` (constant-time compare) else 401.

- [ ] **Step 1: Write the failing tests** (real `hub.New` with fake Negotiate/Dial pushing `mediatest` data; `httptest.NewServer`)

```go
func TestServer_ListCameras(t *testing.T)    // 1 camera "Front Door" + 1 Deco → JSON len 1, slug "front-door", stream "/cam/front-door.ts"
func TestServer_StreamTS(t *testing.T)       // GET /cam/front-door.ts → 200, Content-Type video/mp2t, first bytes == filtered PAT packet;
                                             // client closes → hub Running()==false after Grace (50ms)
func TestServer_StreamRaw(t *testing.T)      // raw source → Content-Type video/h264
func TestServer_UnknownCamera(t *testing.T)  // /cam/nope → 404, body lists "Front Door"
func TestServer_GiveUp502(t *testing.T)      // Negotiate always fails, MaxFailures 1 → 502, body contains "gave up"
func TestServer_FirstDataTimeout(t *testing.T) // upstream never sends; FirstDataTimeout 100ms → 504
func TestServer_AccessKey(t *testing.T)      // AccessKey "k": no key 401, ?key=x 401, ?key=k 200, header X-Access-Key: k 200
```

- [ ] **Step 2: Run** `go test ./internal/server/` → FAIL.
- [ ] **Step 3: Implement** `server.go` (Go 1.22+ `ServeMux` patterns).
- [ ] **Step 4: Run** `go test -race ./internal/server/` → PASS.
- [ ] **Step 5: Commit** `"HTTP stream server with optional access key"`.

---

### Task 10: CLI — `login`, `logout`, `list`

**Files:**
- Create: `cmd/tapo-go/main.go`, `cmd/tapo-go/app.go`, `cmd/tapo-go/cmd_login.go`, `cmd/tapo-go/cmd_list.go`
- Test: `cmd/tapo-go/main_test.go`

**Interfaces:**
- Consumes: `tapo.Client`, `store.Store`, `store.SignIn`, `store.Restore`, `tapo.FindCamera`.
- Produces:
  - `func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int`; `main()` = `os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))`
  - `type app struct{ cloud *tapo.Client; store *store.Store; in io.Reader; out, errOut io.Writer; getenv func(string) string }`; `var newApp = func(in io.Reader, out, errOut io.Writer) *app` (tests replace it)
  - `func (a *app) session(ctx context.Context) (*tapo.Session, []tapo.Device, error)` — `store.Restore` + `Devices`
  - `func signalContext() (context.Context, context.CancelFunc)` — `os.Interrupt` (+ `syscall.SIGTERM` where defined) via `signal.NotifyContext`

Behaviour: no args/`help`/`-h` → usage on stdout, exit 0; unknown command → usage on stderr, exit 2; errors → `tapo-go: <err>` on stderr, exit 1.
- `login [-email E] [-remember=true]`: email from flag, else `TAPO_USER`, else prompt `Email: `; password from `TAPO_PASS`, else `term.ReadPassword` when stdin is a terminal (prompt `Password: `), else one line from stdin. Success: `Signed in as E (N cameras)`; `ErrNotSaved` → also prints `warning: could not save to the system keychain (…); you will need to sign in again next time`.
- `logout`: `store.Clear` → `Signed out`.
- `list [-all] [-json]`: `text/tabwriter` columns `NAME  MODEL  STATUS  SLUG  ID` (cameras only unless `-all`); `-json` prints the devices array.

- [ ] **Step 1: Write the failing tests** (fake cloud `httptest` server implementing getAccountStatusAndUrl/login/getDeviceListByPage; `newApp` replaced with `tapo.Client{HTTP: srv.Client(), LoginBase: srv.URL}` + `store.NewWith(memKeyring)`)

```go
func TestRun_Usage(t *testing.T)          // run(nil) → 0, stdout contains "login", "list", "play", "serve", "capture"; run({"bogus"}) → 2
func TestRun_LoginListLogout(t *testing.T)
// run({"login","-email","me@x"}, stdin "pw\n") → 0, stdout "Signed in as me@x (1 cameras)"
// run({"list"}) → 0, stdout contains "Front Door", "front-door", not "Deco"; run({"list","-all"}) contains "Deco"
// run({"logout"}) → 0 "Signed out"; run({"list"}) → 1, stderr contains "tapo-go login"
func TestRun_LoginEnvCredentials(t *testing.T) // getenv TAPO_USER/TAPO_PASS → no prompts, exit 0
func TestRun_LoginKeychainFailure(t *testing.T)// memKeyring failSet → exit 0, stderr contains "warning: could not save"
```

- [ ] **Step 2: Run** `go test ./cmd/tapo-go/` → FAIL.
- [ ] **Step 3: Implement**; `go get golang.org/x/term`.
- [ ] **Step 4: Run** `go test ./cmd/tapo-go/ && make cross` → PASS.
- [ ] **Step 5: Commit** `"CLI: login, logout, list"`.

---

### Task 11: CLI — `serve`, `play`, `capture`

**Files:**
- Create: `cmd/tapo-go/streams.go`, `cmd/tapo-go/cmd_serve.go`, `cmd/tapo-go/cmd_play.go`, `cmd/tapo-go/cmd_capture.go`, `cmd/tapo-go/player.go`
- Test: `cmd/tapo-go/player_test.go`

**Interfaces:**
- Consumes: Tasks 4, 7, 8, 9, 10.
- Produces:
  - `func (a *app) relayOptions() relay.DialOptions` — `TAPO_RELAY_LF=1` → `LineEnd "\n"`; `-v` → `OnEvent` logs to stderr
  - `func (a *app) negotiator() *relay.Negotiator` — `TAPO_RELAY_CALLS` (int ≥1) overrides `Calls`
  - `func (a *app) manager(sess *tapo.Session, verbose bool) *hub.Manager`
  - `func findPlayer(override, goos string, lookPath func(string) (string, error), exists func(string) bool, getenv func(string) string) (path, kind string, err error)` — kind `mpv` or `vlc`; order: override (kind from base name), `mpv` on PATH; darwin `/Applications/mpv.app/Contents/MacOS/mpv`, `/opt/homebrew/bin/mpv`, `/usr/local/bin/mpv`; `vlc` on PATH; darwin `/Applications/VLC.app/Contents/MacOS/VLC`; windows `%ProgramFiles%\VideoLAN\VLC\vlc.exe`, `%ProgramFiles%\mpv\mpv.exe`. Not found → error with per-OS install hint (Linux: package manager; macOS: `brew install mpv`; Windows: `winget install mpv`)
  - `func playerArgs(kind, url, title string, f hub.Format) []string`
    - mpv: `--title=<title>`, `--force-window=immediate`, `--cache=yes`, `--demuxer-readahead-secs=3`, `--demuxer-max-bytes=64MiB`, `--demuxer-lavf-analyzeduration=10`, `--demuxer-lavf-probesize=5000000`, `--hwdec=auto-safe`, `--framedrop=vo`, `--audio=no`; raw adds `--demuxer-lavf-format=h264`, `--container-fps-override=25`, `--correct-pts=no`; URL last
    - vlc: `--network-caching=1000`, `--meta-title=<title>`; raw adds `--demux=h264`, `--h264-fps=25`; URL last

Behaviour:
- `serve [-listen 127.0.0.1:8080] [-v]`: session + devices; non-loopback host → random 16-byte hex `AccessKey`, print a warning and the key; print `http://<listen>/cam/<slug>.ts` per camera (with `?key=` when set); run `http.Server`; on signal: `Shutdown` (5 s) then `manager.Close()`.
- `play <camera> [-player PATH] [-v]`: session, `FindCamera`, server on `127.0.0.1:0`; subscribe a holding viewer, wait ≤30 s for the first chunk to learn the `Format` (viewer `Err` → exit 1 with it); start the player with `playerArgs`; drain the holding viewer in the background; exit when the player exits (its exit code is ignored) or on signal (kill the player); then shut down server + manager (sends stop preview).
- `capture <camera> [-seconds 30] [-out FILE] [-v]`: session, `FindCamera`, negotiate once, `relay.Dial` with `Raw` = the file and `OnVideo` counting bytes and TS/raw; stop after the duration or on signal; print `wrote <n> bytes to <file> (video <m> bytes, ts=<bool>)`. Default file `captures/tapo-capture-<slug>-<YYYYMMDD-HHMMSS>.bin` (create `captures/`).

- [ ] **Step 1: Write the failing tests**

```go
func TestFindPlayer(t *testing.T)
// table: linux with mpv on PATH → ("/usr/bin/mpv","mpv"); linux only vlc → vlc; darwin nothing on PATH but /Applications/mpv.app exists → that path;
// windows nothing on PATH, ProgramFiles=C:\PF, C:\PF\VideoLAN\VLC\vlc.exe exists → vlc; override "/x/mpv.exe" → kind "mpv";
// none found on windows → error contains "winget install mpv"
func TestPlayerArgs(t *testing.T)
// mpv TS: contains "--cache=yes", "--title=Front Door", last == url, no "--demuxer-lavf-format=h264";
// mpv raw: contains "--demuxer-lavf-format=h264", "--container-fps-override=25"; vlc raw: contains "--demux=h264", last == url
```

- [ ] **Step 2: Run** `go test ./cmd/tapo-go/` → FAIL.
- [ ] **Step 3: Implement**.
- [ ] **Step 4: Run** `go test -race ./... && go vet ./... && make cross` → PASS.
- [ ] **Step 5: Commit** `"CLI: serve, play, capture"`.

---

### Task 12: Builds for all systems, README, live verification

**Files:**
- Create: `README.md`, `internal/relay/capture_test.go`
- Modify: whatever the live checks prove wrong (each fix gets its own failing test first)

**Interfaces:**
- Consumes: everything above.

- [ ] **Step 1: Write the capture regression test** `TestParser_RealCapture` — skipped unless `TAPO_CAPTURE` names a file; feeds it through `Parser` + `media.TSFilter` (or `AnnexBSync` for raw) in 4 KiB chunks; asserts status 200, at least one JSON part with `session_id`, video bytes > 0, and for TS output: `VideoPID() != -1` and `ContainsSPS` somewhere in the output.
- [ ] **Step 2: README** — what it is; install (download from `dist/` or `go build ./cmd/tapo-go`); commands with examples; per-OS notes (keychain backends; installing mpv: Linux package manager, `brew install mpv`, `winget install mpv`); environment variables (`TAPO_USER`, `TAPO_PASS`, `TAPO_RELAY_LF`, `TAPO_RELAY_CALLS`, `TAPO_CAPTURE`); security notes (local-only by default, access key for LAN).
- [ ] **Step 3: Build everything** `make test vet cross dist` → all pass; `ls dist/` shows 6 binaries (`tapo-go-windows-amd64.exe` etc.); `file dist/*` shows PE / Mach-O / ELF.
- [ ] **Step 4: Live sign-in (user)** — the user runs `! ./dist/tapo-go-linux-amd64 login` (or provides `TAPO_USER`/`TAPO_PASS`). Expected: `Signed in as …`. Then `tapo-go list` shows the cameras the Flutter app showed.
- [ ] **Step 5: Live capture** `tapo-go capture <camera> -seconds 20 -v` → non-zero video bytes. **If the TLS handshake fails certificate verification:** stop, report the presented chain (`openssl s_client -connect <relay host>:443 -showcerts`), and ask; do not disable verification. If the relay rejects CRLF, retry with `TAPO_RELAY_LF=1` and make LF the default with a test. Run `TAPO_CAPTURE=<file> go test ./internal/relay/ -run RealCapture -v` → PASS.
- [ ] **Step 6: Live play** `tapo-go play <camera> -v` for ≥3 minutes (≥2 relay rotations) — user confirms smooth video and no reconnect in mpv; log shows re-negotiations. Try `TAPO_RELAY_CALLS=1`: if video starts as reliably, make 1 the default (test updated first).
- [ ] **Step 7: Close check** — quit mpv; `-v` log shows the stop-preview and no further relay activity; `serve` + two simultaneous `mpv http://127.0.0.1:8080/cam/<slug>.ts` share one relay session.
- [ ] **Step 8: Commit** `"README, capture regression test, live-verified defaults"`.
