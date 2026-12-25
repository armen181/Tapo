package relay

import (
	"bytes"
	"fmt"
	"net"
	"strconv"
	"strings"
)

// Multipart boundaries. The client always sends ClientBoundary; the relay
// has been seen answering with either.
const (
	ClientBoundary = "--client-stream-boundary--"
	DeviceBoundary = "--device-stream-boundary--"
)

// Control messages, byte-for-byte as the Tapo app sends them.
const (
	HeartbeatJSON      = `{"type": "notification", "params": {"event_type": "heartbeat"}}`
	StreamSequenceJSON = `{"type": "notification", "params": {"event_type": "stream_sequence"}}`
)

// Quality selects the camera stream: the relay's resolution names.
type Quality string

const (
	QualityHD Quality = "HD"  // main stream
	QualitySD Quality = "VGA" // sub stream
)

// PreviewJSON asks the relay to start the live preview at quality q
// (empty means SD).
func PreviewJSON(seq int, q Quality) string {
	if q == "" {
		q = QualitySD
	}
	return `{"type": "request", "seq": ` + strconv.Itoa(seq) +
		`, "params": {"preview": {"streams": [0, 1], "channels": [0], "resolutions": ["` + string(q) + `"], "audio": ["default"]}}}`
}

// StopJSON ends the preview so the relay frees the camera right away.
func StopJSON(seq int) string {
	return `{"type": "request", "seq": ` + strconv.Itoa(seq) + `, "params": {"stop": "preview"}}`
}

// Header is one extra part header, kept in order.
type Header struct{ Key, Value string }

// JSONPart frames a JSON control message as one part of the request body.
func JSONPart(json string, extra ...Header) []byte {
	var b bytes.Buffer
	b.WriteString("--" + ClientBoundary + "\r\n")
	b.WriteString("Content-Type: application/json\r\n")
	fmt.Fprintf(&b, "Content-Length: %d\r\n", len(json))
	for _, h := range extra {
		b.WriteString(h.Key + ": " + h.Value + "\r\n")
	}
	b.WriteString("\r\n")
	b.WriteString(json)
	b.WriteString("\r\n")
	return b.Bytes()
}

// RequestHead is the HTTP head of the endless pull POST followed by the
// first (hello) part. lineEnd is "\r\n", or "\n" as the Dart app sent it.
func RequestHead(info *StreamInfo, lineEnd string) []byte {
	lines := []string{
		"POST " + info.Path + " HTTP/1.1",
		"User-Agent: Client=TP-Link_Tapo_Android Android Tapo_APP/1.3",
		"Host: " + hostHeader(info.Host),
		"Keep-Relay: 300",
		"Accept: */*",
		"Content-Type: multipart/mixed; boundary=" + ClientBoundary,
		"Content-Length: 9223372036854775807",
		"X-token: " + info.AuthToken,
		"X-Client-Model: " + info.ClientModel,
		"X-Client-UUID: " + info.ClientUUID,
		"X-Redirect-Times: 0",
		"X-Pull-Mode: 2",
		"X-Version: 2.0",
		"X-Arrive-Latency: 0",
		"Connection: keep-alive",
		"",
	}
	var b bytes.Buffer
	for _, l := range lines {
		b.WriteString(l + lineEnd)
	}
	b.Write(JSONPart(HeartbeatJSON))
	return b.Bytes()
}

// hostHeader drops the default HTTPS port, like Dart's Uri.authority did.
func hostHeader(authority string) string {
	host, port, err := net.SplitHostPort(authority)
	if err != nil || port != "443" {
		return authority
	}
	if strings.Contains(host, ":") {
		return "[" + host + "]"
	}
	return host
}
