// Package feishinradio reads Feishin v1.17's local remote-control snapshots.
// After optional authentication it sends no player-control messages.
package feishinradio

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/variablenix/GoBot/internal/radiopresence"
	"golang.org/x/net/websocket"
)

const (
	SnapshotTimeout = 3 * time.Second
	maxPayload      = 2 << 20
	maxEvents       = 24
)

// Snapshot never connects to any address other than loopback. Feishin's
// own server binding is controlled by Feishin, not by this adapter.
func Snapshot(ctx context.Context, port int, user, password string) (radiopresence.Report, error) {
	if port < 1 || port > 65535 || strings.ContainsRune(user, ':') || strings.ContainsRune(password, ':') ||
		(user == "") != (password == "") || len(user)+len(password) > 1024 {
		return radiopresence.Report{}, errors.New("invalid local Feishin port or credentials")
	}
	ctx, cancel := context.WithTimeout(ctx, SnapshotTimeout)
	defer cancel()
	host := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	config, err := websocket.NewConfig("ws://"+host+"/", "http://"+host+"/")
	if err != nil {
		return radiopresence.Report{}, err
	}
	conn, err := config.DialContext(ctx)
	if err != nil {
		return radiopresence.Report{}, errors.New("cannot connect to local Feishin Remote")
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return radiopresence.Report{}, err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()
	conn.MaxPayloadBytes = maxPayload
	if user != "" {
		auth := base64.StdEncoding.EncodeToString([]byte(user + ":" + password))
		if err := websocket.JSON.Send(conn, struct {
			Event  string `json:"event"`
			Header string `json:"header"`
		}{"authenticate", "Basic " + auth}); err != nil {
			return radiopresence.Report{}, errors.New("cannot authenticate to local Feishin Remote")
		}
	}
	return readSnapshot(conn)
}

func readSnapshot(conn *websocket.Conn) (radiopresence.Report, error) {
	var status string
	var radio struct {
		Active  *bool  `json:"isActive"`
		Station string `json:"stationName"`
	}
	for i := 0; i < maxEvents; i++ {
		var event struct {
			Kind string          `json:"event"`
			Data json.RawMessage `json:"data"`
		}
		if err := websocket.JSON.Receive(conn, &event); err != nil {
			return radiopresence.Report{}, errors.New("no complete radio snapshot from Feishin Remote")
		}
		switch event.Kind {
		case "state":
			var state struct {
				Status string `json:"status"`
			}
			if json.Unmarshal(event.Data, &state) != nil {
				return radiopresence.Report{}, errors.New("invalid Feishin playback state")
			}
			status = state.Status
		case "playback":
			if json.Unmarshal(event.Data, &status) != nil {
				return radiopresence.Report{}, errors.New("invalid Feishin playback status")
			}
		case "radio-status":
			radio.Active, radio.Station = nil, ""
			if json.Unmarshal(event.Data, &radio) != nil || radio.Active == nil {
				return radiopresence.Report{}, errors.New("invalid Feishin radio status")
			}
		}
		if radio.Active == nil {
			continue
		}
		// Feishin's radio-active flag means a stream is selected, even
		// when paused. Require an independent playing status as well.
		if !*radio.Active || status == "paused" || status == "stopped" {
			return radiopresence.Report{}, nil
		}
		if status == "playing" && strings.TrimSpace(radio.Station) != "" {
			raw, err := json.Marshal(radiopresence.Report{Playing: true, Station: radio.Station})
			if err != nil {
				return radiopresence.Report{}, err
			}
			return radiopresence.Decode(raw)
		}
	}
	return radiopresence.Report{}, errors.New("no complete radio snapshot from Feishin Remote")
}
