package relay

import (
	"strings"
	"testing"
)

var wireInfo = &StreamInfo{
	URL: "https://relay.example:443/relayservice?deviceid=D1", Host: "relay.example:443",
	Path: "/relayservice?deviceid=D1", AuthToken: "tok", ClientUUID: "T-1", ClientModel: "C200",
}

const helloPart = "----client-stream-boundary--\r\n" +
	"Content-Type: application/json\r\n" +
	"Content-Length: 63\r\n" +
	"\r\n" +
	`{"type": "notification", "params": {"event_type": "heartbeat"}}` + "\r\n"

func TestRequestHead_GoldenCRLF(t *testing.T) {
	want := "POST /relayservice?deviceid=D1 HTTP/1.1\r\n" +
		"User-Agent: Client=TP-Link_Tapo_Android Android Tapo_APP/1.3\r\n" +
		"Host: relay.example\r\n" +
		"Keep-Relay: 300\r\n" +
		"Accept: */*\r\n" +
		"Content-Type: multipart/mixed; boundary=--client-stream-boundary--\r\n" +
		"Content-Length: 9223372036854775807\r\n" +
		"X-token: tok\r\n" +
		"X-Client-Model: C200\r\n" +
		"X-Client-UUID: T-1\r\n" +
		"X-Redirect-Times: 0\r\n" +
		"X-Pull-Mode: 2\r\n" +
		"X-Version: 2.0\r\n" +
		"X-Arrive-Latency: 0\r\n" +
		"Connection: keep-alive\r\n" +
		"\r\n" + helloPart
	if got := string(RequestHead(wireInfo, "\r\n")); got != want {
		t.Fatalf("RequestHead =\n%q\nwant\n%q", got, want)
	}
}

func TestRequestHead_KeepsNonDefaultPort(t *testing.T) {
	info := *wireInfo
	info.Host = "relay.example:8443"
	if got := string(RequestHead(&info, "\r\n")); !strings.Contains(got, "\r\nHost: relay.example:8443\r\n") {
		t.Fatalf("head = %q", got)
	}
}

func TestRequestHead_LF(t *testing.T) {
	got := string(RequestHead(wireInfo, "\n"))
	head, part, ok := strings.Cut(got, "\n\n")
	if !ok || strings.Contains(head, "\r") {
		t.Fatalf("head lines must end in LF only: %q", got)
	}
	if part != helloPart {
		t.Fatalf("hello part = %q", part)
	}
}

func TestHeartbeatJSON_Length(t *testing.T) {
	if len(HeartbeatJSON) != 63 {
		t.Fatalf("len = %d", len(HeartbeatJSON))
	}
	if !strings.Contains(string(JSONPart(HeartbeatJSON)), "Content-Length: 63\r\n") {
		t.Fatal("JSONPart length header wrong")
	}
}

func TestJSONPart_Extras(t *testing.T) {
	got := string(JSONPart(StreamSequenceJSON, Header{"X-Data-Received", "50"}, Header{"X-Session-Id", "S1"}))
	want := "----client-stream-boundary--\r\n" +
		"Content-Type: application/json\r\n" +
		"Content-Length: 69\r\n" +
		"X-Data-Received: 50\r\n" +
		"X-Session-Id: S1\r\n" +
		"\r\n" +
		`{"type": "notification", "params": {"event_type": "stream_sequence"}}` + "\r\n"
	if got != want {
		t.Fatalf("JSONPart =\n%q\nwant\n%q", got, want)
	}
}

func TestPreviewAndStopJSON(t *testing.T) {
	if got, want := PreviewJSON(3, QualitySD), `{"type": "request", "seq": 3, "params": {"preview": {"streams": [0, 1], "channels": [0], "resolutions": ["VGA"], "audio": ["default"]}}}`; got != want {
		t.Fatalf("PreviewJSON = %s", got)
	}
	if got, want := StopJSON(4), `{"type": "request", "seq": 4, "params": {"stop": "preview"}}`; got != want {
		t.Fatalf("StopJSON = %s", got)
	}
}

func TestPreviewJSON_Quality(t *testing.T) {
	if got := PreviewJSON(0, QualityHD); !strings.Contains(got, `"resolutions": ["HD"]`) {
		t.Fatalf("HD preview = %s", got)
	}
	if got := PreviewJSON(0, QualitySD); !strings.Contains(got, `"resolutions": ["VGA"]`) {
		t.Fatalf("SD preview = %s", got)
	}
}
