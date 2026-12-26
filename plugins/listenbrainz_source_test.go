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

func TestListenBrainzLounge24SourceLabel(t *testing.T) {
	for _, test := range []struct {
		name, info string
		label      bool
	}{
		{"media player", `{"media_player":"Lounge24 Radio"}`, true},
		{"submission client", `{"submission_client":"Lounge24 Radio"}`, true},
		{"both", `{"media_player":"Lounge24 Radio","submission_client":"Lounge24 Radio"}`, true},
		{"case and surrounding spaces", `{"media_player":"  lounge24 RADIO  "}`, true},
		{"other field has wrong type", `{"media_player":123,"submission_client":"Lounge24 Radio"}`, true},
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
			if calls != 1 || !strings.Contains(reply, `is listening to "Example Song" by Example Artist`) {
				t.Fatalf("optional source metadata changed lookup behavior: calls=%d reply=%q", calls, reply)
			}
			if got := strings.HasPrefix(reply, "🎵 [Lounge24 Radio] music_fan "); got != test.label {
				t.Fatalf("wrong source label: want=%v reply=%q", test.label, reply)
			}
			if strings.Count(reply, "[Lounge24 Radio]") > 1 || strings.Contains(reply, "127.0.0.1") ||
				strings.ContainsAny(reply, "\r\n\x00\x03\u202e\ufe0f") || !utf8.ValidString(reply) {
				t.Fatalf("source metadata leaked into output: %q", reply)
			}
		})
	}
}

func TestListenBrainzLounge24PreservesStatusAndAliases(t *testing.T) {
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
						return newPluginResponse(200, listenBrainzSourceFixture(`{"submission_client":"Lounge24 Radio"}`)), nil
					})
					reply := listenBrainzReply(t, p, "primary", "listener", "Alice", "!"+command+" music_fan")
					want := "last played"
					if mode == "current" {
						want = "is listening to"
					}
					if !strings.HasPrefix(reply, "🎵 [Lounge24 Radio] music_fan "+want) ||
						strings.Contains(reply, "now playing unavailable") != (mode == "current unavailable") ||
						!strings.Contains(reply, "https://listenbrainz.org/user/music_fan/") {
						t.Fatalf("station label changed track status or lost the profile link: %q", reply)
					}
				})
			})
		}
	}
}

func TestListenBrainzLounge24LabelSurvivesBoundsAndCache(t *testing.T) {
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
				if !strings.HasPrefix(reply, "🎵 [Lounge24 Radio] ") || !utf8.ValidString(reply) ||
					len("PRIVMSG "+target+" :"+reply+"\r\n") > 512 || strings.ContainsAny(reply, "\r\n\x00\x03\ufe0f\u200d\u202e") {
					t.Fatalf("unsafe or truncated station label: %q", reply)
				}
				if username == "music_fan" && !strings.Contains(reply, "https://listenbrainz.org/user/music_fan/") {
					t.Fatal("label displaced the canonical profile URL")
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
	if reply := formatListenBrainz("#music", "Lounge24 Radio", []listenBrainzListen{listen}, true, ""); strings.Contains(reply, "[Lounge24 Radio]") {
		t.Fatal("station was inferred from a username, title, or artist")
	}
	if reply := formatListenBrainz("#music", "music_fan", nil, false, ""); strings.Contains(reply, "[Lounge24 Radio]") {
		t.Fatal("empty history was given a station label")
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
		if calls != 2 || !strings.HasPrefix(first, "🎵 [Lounge24 Radio] ") || strings.Contains(second, "[Lounge24 Radio]") {
			t.Fatal("station identification stuck to an unrelated later listen")
		}
	})
}
