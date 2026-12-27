package plugins

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"unicode/utf8"

	"github.com/variablenix/GoBot/bot"
	"github.com/variablenix/GoBot/storage"
)

func personalRadioFixture(info string) string {
	return `{"payload":{"playing_now":true,"listens":[{"track_metadata":{"track_name":"Example Song","artist_name":"Example Artist","additional_info":` + info + `}}]}}`
}

func personalRadioReply(t *testing.T, p *Radio, config bot.Config, m bot.Message) string {
	t.Helper()
	replies := make(chan bot.Outgoing, 2)
	b := &bot.Bot{Config: config, Queue: bot.NewQueue(1000, 20, func(reply bot.Outgoing) { replies <- reply })}
	handled := p.Handle(b, m)
	b.Queue.Drain(t.Context())
	if !handled || len(replies) != 1 {
		t.Fatalf("handled=%v replies=%d", handled, len(replies))
	}
	reply := <-replies
	if reply.Target != m.ReplyTarget() {
		t.Fatalf("reply was routed to %q instead of %q", reply.Target, m.ReplyTarget())
	}
	return reply.Text
}

func TestPersonalRadioLiveOnly(t *testing.T) {
	const noStation = "No radio signal yet. Did you forget to tune in?"
	const broadcastOnly = noPersonalRadioReply + " Lounge24 only sent a broadcast update."
	for _, tc := range []struct {
		name, body, want string
		status, calls    int
	}{
		{"third-party station", personalRadioFixture(`{"station_name":"Metal \u202eFM\ufe0f","origin_url":"https://stream.example/live?token=secret"}`), `[Metal FM] music_fan is listening to "Example Song" by Example Artist`, 200, 1},
		{"radio domain", personalRadioFixture(`{"music_service":"somafm.com"}`), "[SomaFM]", 200, 1},
		{"radio origin", personalRadioFixture(`{"origin_url":"https://stream.radioparadise.com/rock"}`), "[Radio Paradise]", 200, 1},
		{"radio service name", personalRadioFixture(`{"music_service_name":" Radio Paradise "}`), "[Radio Paradise]", 200, 1},
		{"player-reported Lounge24", personalRadioFixture(`{"submission_client":"Example Player","station_name":"Lounge24 Radio"}`),
			`[Lounge24 Radio] music_fan is listening to "Example Song" by Example Artist`, 200, 1},
		{"jazz station with player metadata", personalRadioFixture(`{"media_player":"Feishin","station_name":"Example Jazz Radio"}`),
			`[Example Jazz Radio] music_fan is listening to "Example Song" by Example Artist`, 200, 1},
		{"Navidrome without station", personalRadioFixture(`{"artist_mbids":[],"artist_names":["Example Artist"],"duration_ms":180000,"submission_client":"navidrome","submission_client_version":"1.0","tracknumber":4}`),
			noStation, 200, 1},
		{"on-demand source", personalRadioFixture(`{"music_service_name":"Spotify","music_service":"spotify.com","origin_url":"https://open.spotify.com/track/test","station_name":false}`), noStation, 200, 1},
		{"lookalike", personalRadioFixture(`{"origin_url":"https://somafm.com.other.example/live","music_service_name":"Unofficial SomaFM clone"}`), noStation, 200, 1},
		{"station URL is not its name", personalRadioFixture(`{"radio_station":"https://station.example/?token=secret"}`), noStation, 200, 1},
		{"station scrobbler", personalRadioFixture(`{"submission_client":"Lounge24 Radio","station_name":"Lounge24 Radio"}`), broadcastOnly, 200, 1},
		{"no active track", lbEmptyFixture, noStation, 200, 1},
		{"Feishin radio without a submitted entry", `{"payload":{"playing_now":true,"listens":[]}}`, noStation, 200, 1},
		{"invalid live flag", strings.Replace(lbCurrentFixture, "true", "false", 1), "temporarily unavailable", 200, 2},
		{"temporarily unavailable", `{}`, "temporarily unavailable", 502, 2},
		{"rate limited", `{}`, "rate limit reached", 429, 1},
		{"missing user", `{}`, "user not found", 404, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				calls := 0
				lb := newTestListenBrainz(t, nil, func(r *http.Request) (*http.Response, error) {
					calls++
					if r.Method != http.MethodGet || r.URL.String() != "https://api.listenbrainz.org/1/user/music_fan/playing-now" ||
						r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
						t.Error("expected only unauthenticated requests to the fixed now-playing endpoint")
					}
					return newPluginResponse(tc.status, tc.body), nil
				})
				p := &Radio{lb: lb.client}
				reply := personalRadioReply(t, p, bot.Config{CommandPrefix: "!"}, bot.Message{
					Nick: "Alice", Target: "#music", IsChannel: true, Text: "!radio music_fan",
				})
				if calls != tc.calls || !strings.Contains(reply, tc.want) ||
					strings.Contains(reply, "last played") || strings.Contains(reply, "token=secret") || strings.ContainsAny(reply, "\u202e\ufe0f") {
					t.Fatalf("calls=%d, reply=%q; want %d calls and %q", calls, reply, tc.calls, tc.want)
				}
				if (tc.want == noStation || tc.want == broadcastOnly) &&
					(strings.Contains(reply, "Example Song") || strings.Contains(reply, "Example Artist") || strings.Contains(reply, "is listening to")) {
					t.Fatalf("track without personal station metadata leaked into the radio reply: %q", reply)
				}
				if tc.status != 200 && strings.Contains(reply, noStation) {
					t.Fatalf("upstream failure was reported as no station: %q", reply)
				}
			})
		})
	}
}

func TestRadioCommandsExcludeRetiredAliases(t *testing.T) {
	p := &Radio{}
	if got := p.Commands(); len(got) != 1 || got[0] != "radio" {
		t.Fatalf("radio commands = %v, want [radio]", got)
	}
	b := &bot.Bot{Config: bot.Config{CommandPrefix: "!"}}
	for _, cmd := range []string{"!l24", "!LOUNGE24", "!np"} {
		if p.Handle(b, bot.Message{Nick: "Alice", Target: "#music", IsChannel: true, Text: cmd}) {
			t.Errorf("radio handled %q", cmd)
		}
	}
}

func TestPersonalRadioSavedProfileScopeAndOptOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db, err := storage.Open(filepath.Join(t.TempDir(), "music.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var users []string
		lb := newTestListenBrainz(t, db, func(r *http.Request) (*http.Response, error) {
			users = append(users, r.URL.Path)
			return newPluginResponse(200, personalRadioFixture(`{"radio_station":"Rock FM"}`)), nil
		})
		// Save through the existing !np command, not through !radio.
		_ = listenBrainzReply(t, lb, "primary", "listener", "Alice", "!np music_fan")
		p := &Radio{lb: lb.client, db: db}
		cfg := bot.Config{CommandPrefix: ".", NetworkName: "primary",
			PluginOverrides: map[string]map[string]bool{"#quiet": {"listenbrainz": false}}}
		m := bot.Message{Nick: "Renamed", Account: "listener", Target: "Echo", Text: ".radio"}
		for _, call := range []struct {
			cfg  bot.Config
			m    bot.Message
			want string
		}{
			{cfg, m, "[Rock FM] music_fan"},
			{cfg, bot.Message{Nick: "Renamed", Account: "listener", Target: "Echo", Text: ".radio other_user"}, "[Rock FM] other_user"},
			{cfg, m, "[Rock FM] music_fan"},
			{cfg, bot.Message{Nick: "Renamed", Account: "unrelated", Target: "Echo", Text: ".radio"}, "usage: .radio"},
			{bot.Config{CommandPrefix: ".", NetworkName: "secondary"}, m, "usage: .radio"},
			{cfg, bot.Message{Nick: "Renamed", Account: "listener", Target: "#QUIET", IsChannel: true, Text: ".radio"}, "disabled here"},
		} {
			if reply := personalRadioReply(t, p, call.cfg, call.m); !strings.Contains(reply, call.want) {
				t.Fatalf("reply=%q; want %q", reply, call.want)
			}
		}
		if got := strings.Join(users, ","); got != "/1/user/music_fan/playing-now,/1/user/music_fan/playing-now,/1/user/other_user/playing-now,/1/user/music_fan/playing-now" {
			t.Fatalf("unexpected lookups: %v", users)
		}
	})
}

func TestPersonalRadioLongReplyPreservesStationAndProfile(t *testing.T) {
	body := strings.Replace(personalRadioFixture(`{"radio_station":"Rock FM"}`), "Example Song", strings.Repeat("曲", 500), 1)
	lb := newTestListenBrainz(t, nil, func(*http.Request) (*http.Response, error) {
		return newPluginResponse(200, body), nil
	})
	target := "#" + strings.Repeat("x", 180)
	reply := personalRadioReply(t, &Radio{lb: lb.client}, bot.Config{CommandPrefix: "!"},
		bot.Message{Nick: "Alice", Target: target, IsChannel: true, Text: "!radio music_fan"})
	if !utf8.ValidString(reply) || !strings.HasPrefix(reply, "[Rock FM]") ||
		len("PRIVMSG "+target+" :"+reply+"\r\n") > 512 || !strings.HasSuffix(reply, " — https://listenbrainz.org/user/music_fan/") {
		t.Fatalf("unsafe or incomplete IRC reply: %q", reply)
	}
}
