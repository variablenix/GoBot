package feishinradio

import (
	"encoding/base64"
	"net"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"

	"golang.org/x/net/websocket"
)

func TestSnapshotUsesLiveRadioNotQueueMetadata(t *testing.T) {
	for _, tc := range []struct {
		name, status, radio string
		playing, bad        bool
	}{
		{"live", "playing", `{"isActive":true,"stationName":"Example Jazz"}`, true, false},
		{"paused but selected", "paused", `{"isActive":true,"stationName":"Example Jazz"}`, false, false},
		{"stopped but selected", "stopped", `{"isActive":true,"stationName":"Example Jazz"}`, false, false},
		{"regular track", "playing", `{"isActive":false}`, false, false},
		{"no status", "", `{"isActive":true,"stationName":"Example Jazz"}`, false, true},
		{"invalid station", "playing", `{"isActive":true,"stationName":"https://example.test/stream"}`, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewUnstartedServer(websocket.Handler(func(ws *websocket.Conn) {
				var auth struct{ Event, Header string }
				if err := websocket.JSON.Receive(ws, &auth); err != nil ||
					auth.Event != "authenticate" || auth.Header != "Basic "+base64.StdEncoding.EncodeToString([]byte("sample:password")) {
					t.Error("expected only the local authentication message")
					return
				}
				for _, event := range []string{
					`{"event":"state","data":{"status":"` + tc.status + `","song":{"name":"Unrelated Track"}}}`,
					`{"event":"queue-state","data":{"items":[{"name":"Unrelated Track"}]}}`,
					`{"event":"radio-status","data":` + tc.radio + `}`,
				} {
					if err := websocket.Message.Send(ws, event); err != nil {
						t.Error(err)
						return
					}
				}
			}))
			server.Listener.Close()
			var err error
			server.Listener, err = net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			server.Start()
			defer server.Close()
			u, _ := url.Parse(server.URL)
			port, _ := strconv.Atoi(u.Port())
			report, err := Snapshot(t.Context(), port, "sample", "password")
			if (err != nil) != tc.bad || report.Playing != tc.playing || report.Title != "" ||
				(tc.playing && report.Station != "Example Jazz") || (!tc.playing && report.Station != "") {
				t.Fatalf("report=%+v error=%v", report, err)
			}
		})
	}
}
