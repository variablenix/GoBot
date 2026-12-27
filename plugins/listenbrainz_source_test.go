package plugins

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"
)

func listenBrainzSourceFixture(info string) string {
	return `{"payload":{"listens":[{"track_metadata":{"track_name":"Example Song","artist_name":"Example Artist","additional_info":` + info + `}}]}}`
}

func TestListenBrainzLabelsIdentifiedRadioSources(t *testing.T) {
	for _, test := range []struct {
		name, info string
		radio      bool
	}{
		{"media player", `{"media_player":"Lounge24 Radio"}`, true},
		{"submission client", `{"submission_client":"Lounge24 Radio"}`, true},
		{"both", `{"media_player":"Lounge24 Radio","submission_client":"Lounge24 Radio"}`, true},
		{"case and surrounding spaces", `{"media_player":"  lounge24 RADIO  "}`, true},
		{"other field has wrong type", `{"media_player":123,"submission_client":"Lounge24 Radio"}`, true},
		{"explicit station", `{"station_name":"Example Jazz Radio","media_player":"Feishin"}`, true},
		{"known radio service", `{"music_service":"somafm.com"}`, true},
		{"explicit radio station", `{"radio_station":"Example FM"}`, true},
		{"unsafe station", `{"station_name":"https://private.example/stream?token=secret"}`, false},
		{"injected label", `{"station_name":"Radio] Fake [Label"}`, false},
		{"radio URL lookalike", `{"origin_url":"https://somafm.com.example.com/track"}`, false},
		{"on-demand service", `{"music_service":"spotify.com"}`, false},
		{"no source", `{}`, false},
		{"null source", `null`, false},
		{"array source", `[]`, false},
		{"number source", `42`, false},
		{"boolean source", `true`, false},
		{"string source", `"Lounge24 Radio"`, false},
		{"wrong field types", `{"media_player":["Lounge24 Radio"],"submission_client":true}`, false},
		{"null fields", `{"media_player":null,"submission_client":null}`, false},
		{"other player", `{"media_player":"Example Player","submission_client":"Example Scrobbler"}`, false},
		{"substring is not identification", `{"media_player":"Not Lounge24 Radio","submission_client":"Lounge24 Radio backup"}`, false},
		{"URL is not identification", `{"origin_url":"http://127.0.0.1/Lounge24 Radio"}`, false},
		{"unrelated metadata is not identification", `{"comment":"Lounge24 Radio"}`, false},
		{"terminal controls are not identification", `{"media_player":"Lounge24 Radio\u0003\u202e\ufe0f"}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			p := newTestListenBrainz(t, nil, func(*http.Request) (*http.Response, error) {
				calls++
				return newPluginResponse(200, listenBrainzSourceFixture(test.info)), nil
			})
			reply := listenBrainzReply(t, p, "primary", "listener", "Alice", "!np music_fan")
			if calls != 1 || strings.HasPrefix(reply, "🎵 [") != test.radio ||
				!strings.Contains(reply, `"Example Song" by Example Artist`) {
				t.Fatalf("wrong source handling: radio=%v calls=%d reply=%q", test.radio, calls, reply)
			}
			if strings.Contains(reply, "private.example") || strings.Contains(reply, "127.0.0.1") ||
				strings.ContainsAny(reply, "\r\n\x00\x03\u202e\ufe0f") || !utf8.ValidString(reply) {
				t.Fatalf("source metadata leaked into output: %q", reply)
			}
		})
	}
}

func TestListenBrainzBroadcastHistoryIsNotLive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newTestListenBrainz(t, nil, func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, "/playing-now") {
				return newPluginResponse(200, strings.Replace(lbCurrentFixture, "true", "false", 1)), nil
			}
			return newPluginResponse(200, listenBrainzSourceFixture(`{"submission_client":"Lounge24 Radio","station_name":"Incorrect FM"}`)), nil
		})
		reply := listenBrainzReply(t, p, "primary", "listener", "Alice", "!np music_fan")
		if reply != `🎵 [Lounge24 Radio] Last reported broadcast: "Example Song" by Example Artist — https://listenbrainz.org/user/music_fan/` {
			t.Fatalf("history mistaken for personal playback or a live broadcast: %q", reply)
		}
	})
}

func TestListenBrainzStationLabels(t *testing.T) {
	for info, want := range map[string]string{
		`{"radio_station":"Café\u0003\ufe0f\u202e FM"}`:              "Café FM",
		`{"origin_url":"https://stream.radioparadise.com/private"}`:  "Radio Paradise",
		`{"music_service":"somafm.com"}`:                             "SomaFM",
		`{"station_name":"Lounge24 Radio","media_player":"Feishin"}`: "Lounge24 Radio",
	} {
		p := newTestListenBrainz(t, nil, func(*http.Request) (*http.Response, error) {
			return newPluginResponse(200, listenBrainzSourceFixture(info)), nil
		})
		reply := listenBrainzReply(t, p, "primary", "listener", "Alice", "!np music_fan")
		if reply != "🎵 ["+want+`] music_fan is listening to "Example Song" by Example Artist — https://listenbrainz.org/user/music_fan/` {
			t.Fatalf("unexpected station reply: %q", reply)
		}
	}
}

func TestListenBrainzRadioHistoryAndAliases(t *testing.T) {
	for _, command := range (&ListenBrainz{}).Commands() {
		for _, mode := range []string{"current", "history", "current unavailable"} {
			t.Run(command+"/"+mode, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					p := newTestListenBrainz(t, nil, func(r *http.Request) (*http.Response, error) {
						if strings.HasSuffix(r.URL.Path, "/playing-now") && mode != "current" {
							if mode == "current unavailable" {
								return newPluginResponse(503, ""), nil
							}
							return newPluginResponse(200, lbEmptyFixture), nil
						}
						return newPluginResponse(200, listenBrainzSourceFixture(`{"station_name":"Example Jazz Radio"}`)), nil
					})
					reply := listenBrainzReply(t, p, "primary", "listener", "Alice", "!"+command+" music_fan")
					want := "last played"
					if mode == "current" {
						want = "is listening to"
					}
					if !strings.HasPrefix(reply, "🎵 [Example Jazz Radio] music_fan "+want+` "Example Song" by Example Artist`) ||
						strings.Contains(reply, "now playing unavailable") != (mode == "current unavailable") ||
						!strings.Contains(reply, "https://listenbrainz.org/user/music_fan/") {
						t.Fatalf("unexpected radio reply: %q", reply)
					}
				})
			})
		}
	}
}

func TestListenBrainzRadioSurvivesBoundsAndCache(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		p := newTestListenBrainz(t, nil, func(*http.Request) (*http.Response, error) {
			calls++
			return newPluginResponse(200, listenBrainzSourceFixture(`{"media_player":"Lounge24 Radio"}`)), nil
		})
		listens, playing, _, err := p.client.lookup(t.Context(), "music_fan")
		if err != nil {
			t.Fatal(err)
		}
		// Replacing one caller's metadata must not mutate the shared cached flag.
		listens[0] = listenBrainzListen{}
		cached, _, _, err := p.client.lookup(t.Context(), "music_fan")
		if err != nil || calls != 1 {
			t.Fatal("source display bypassed the fresh-result cache")
		}
		cached[0].Metadata.Track = strings.Repeat("曲\ufe0f\u200d\u202e\x03", 300)
		cached[0].Metadata.Artist = "artist\r\nINJECT"
		for _, username := range []string{"music_fan", strings.Repeat("音", 64)} {
			for _, target := range []string{"#music", "#" + strings.Repeat("x", 180)} {
				reply := formatListenBrainz(target, username, cached, playing, " (default not saved)")
				if !strings.HasPrefix(reply, "🎵 [Lounge24 Radio] Now broadcasting: ") || !utf8.ValidString(reply) ||
					!strings.HasSuffix(reply, " (default not saved)") ||
					len("PRIVMSG "+target+" :"+reply+"\r\n") > 512 || strings.ContainsAny(reply, "\r\n\x00\x03\ufe0f\u200d\u202e") {
					t.Fatalf("unsafe or truncated broadcast: %q", reply)
				}
				if username == "music_fan" && !strings.Contains(reply, "https://listenbrainz.org/user/music_fan/") {
					t.Fatal("broadcast displaced the canonical profile URL")
				}
			}
		}
	})
}

func TestListenBrainzLounge24DoesNotGuessFromTrackOrUsername(t *testing.T) {
	var listen listenBrainzListen
	if err := json.Unmarshal([]byte(`{"track_metadata":{"track_name":"Lounge24 Radio","artist_name":"Lounge24 Radio"}}`), &listen); err != nil {
		t.Fatal(err)
	}
	if reply := formatListenBrainz("#music", "Lounge24 Radio", []listenBrainzListen{listen}, true, ""); !strings.Contains(reply, `is listening to "Lounge24 Radio" by Lounge24 Radio`) {
		t.Fatal("station was inferred from a username, title, or artist")
	}
	if reply := formatListenBrainz("#music", "music_fan", nil, false, ""); !strings.Contains(reply, "has no recent listens") {
		t.Fatal("empty history was treated as radio playback")
	}
}

func TestListenBrainzLounge24SourceRefreshDoesNotStick(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		p := newTestListenBrainz(t, nil, func(*http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return newPluginResponse(200, listenBrainzSourceFixture(`{"media_player":"Lounge24 Radio"}`)), nil
			}
			return newPluginResponse(200, lbCurrentFixture), nil
		})
		first := listenBrainzReply(t, p, "primary", "listener", "Alice", "!np music_fan")
		time.Sleep(5 * time.Second)
		second := listenBrainzReply(t, p, "primary", "listener", "Alice", "!np music_fan")
		if calls != 2 || !strings.HasPrefix(first, `🎵 [Lounge24 Radio] Now broadcasting: "Example Song" by Example Artist`) ||
			!strings.HasPrefix(second, `🎵 music_fan is listening to "Example Song" by Example Artist`) {
			t.Fatal("station identification stuck to an unrelated later listen")
		}
	})
}
