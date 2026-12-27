package plugins

import (
	"net/http"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"github.com/variablenix/GoBot/bot"
)

const radioFixture = `{"station":{"shortcode":"lounge24_radio","public_player_url":"https://other.example/player","listen_url":"https://other.example/audio"},"is_online":true,"now_playing":{"song":{"title":"Example Set","artist":"Example DJ","text":"Example DJ - Example Set"}}}`

func TestRadioCommandRouting(t *testing.T) {
	tests := []struct {
		name, command, target, replyTarget, want string
		channel, handled, fetch                  bool
	}{
		{"channel", "!l24", "#music", "#music", "Now playing: Example Set by Example DJ", true, true, true},
		{"PM", "!LOUNGE24", "Echo", "Alice", "Now playing: Example Set by Example DJ", false, true, true},
		{"arguments", "!lounge24 music_fan", "#music", "#music", "usage: !lounge24 (no username needed)", true, true, false},
		{"ListenBrainz command", "!np", "#music", "", "", true, false, false},
		{"ordinary text", "radio", "#music", "", "", true, false, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			p := &Radio{client: newRadioClient(newPluginRoundTripper(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != http.MethodGet || r.URL.Scheme != "https" || r.URL.Host != "radio.aklein.studio" ||
					r.URL.Path != "/api/nowplaying/lounge24_radio" || r.URL.RawQuery != "" ||
					r.Header.Get("Accept") != "application/json" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
					t.Error("unexpected request; radio should only request the fixed public JSON feed without credentials")
				}
				return newPluginResponse(http.StatusOK, radioFixture), nil
			}))}
			sent := make(chan bot.Outgoing, 10)
			b := &bot.Bot{Config: bot.Config{CommandPrefix: "!"}, Queue: bot.NewQueue(1000, 20, func(m bot.Outgoing) { sent <- m })}
			handled := p.Handle(b, bot.Message{Nick: "Alice", Target: test.target, IsChannel: test.channel, Text: test.command})
			b.Queue.Drain(t.Context())
			if handled != test.handled || (calls == 1) != test.fetch || calls > 1 || (len(sent) == 1) != test.handled || len(sent) > 1 {
				t.Fatalf("handled=%v calls=%d replies=%d", handled, calls, len(sent))
			}
			if !handled {
				return
			}
			reply := <-sent
			if reply.Target != test.replyTarget || !strings.Contains(reply.Text, test.want) {
				t.Fatalf("unexpected reply: %+v", reply)
			}
			if test.fetch && (!strings.HasPrefix(reply.Text, radioPrefix) || !strings.HasSuffix(reply.Text, radioStationPage) || strings.Contains(reply.Text, "other.example")) {
				t.Fatalf("reply did not use the fixed station link: %s", reply.Text)
			}
		})
	}
}

func TestRadioStatusResponses(t *testing.T) {
	for _, test := range []struct {
		name, body, want string
		code             int
	}{
		{"offline with stale track", strings.Replace(radioFixture, `"is_online":true`, `"is_online":false`, 1), "Station is offline", 200},
		{"online without metadata", `{"station":{"shortcode":"lounge24_radio"},"is_online":true,"now_playing":null}`, "Station is online, but no current track is listed", 200},
		{"fallback to display text", strings.Replace(radioFixture, `"title":"Example Set"`, `"title":""`, 1), "Now playing: Example DJ - Example Set", 200},
		{"no artist", strings.Replace(radioFixture, `"artist":"Example DJ"`, `"artist":""`, 1), "Now playing: Example Set", 200},
		{"terminal controls", strings.Replace(radioFixture, "Example Set", `Example \u000304Set\u202e\uFE0F\r\n`, 1), "Now playing: Example Set by Example DJ", 200},
		{"missing status", `{}`, radioUnavailable, 200},
		{"wrong station", strings.Replace(radioFixture, "lounge24_radio", "other_radio", 1), radioUnavailable, 200},
		{"invalid JSON", `<html>`, radioUnavailable, 200},
		{"trailing JSON", radioFixture + `{}`, radioUnavailable, 200},
		{"oversize response", radioFixture + strings.Repeat(" ", radioMaxBody), radioUnavailable, 200},
		{"redirect", "", radioUnavailable, 302},
		{"provider error", "", radioUnavailable, 503},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			client := newRadioClient(newPluginRoundTripper(func(*http.Request) (*http.Response, error) {
				calls++
				res := newPluginResponse(test.code, test.body)
				res.Header.Set("Location", "https://other.example/audio")
				return res, nil
			}))
			got := client.status(t.Context())
			if calls != 1 || got != test.want || !strings.HasSuffix(formatRadioReply("#music", got), radioStationPage) {
				t.Fatalf("calls=%d status=%q, want %q and a station link", calls, got, test.want)
			}
		})
	}
}

func TestRadioCacheCoalescesAndDoesNotServeStaleTracks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started, release := make(chan struct{}), make(chan struct{})
		calls := 0
		client := newRadioClient(newPluginRoundTripper(func(*http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				close(started)
				<-release
				return newPluginResponse(200, radioFixture), nil
			}
			if calls == 2 {
				return newPluginResponse(503, ""), nil
			}
			return newPluginResponse(200, strings.ReplaceAll(radioFixture, "Example Set", "Next Set")), nil
		}))
		results := make(chan string, 2)
		go func() { results <- client.status(t.Context()) }()
		<-started
		go func() { results <- client.status(t.Context()) }()
		synctest.Wait()
		close(release)
		for range 2 {
			if got := <-results; got != "Now playing: Example Set by Example DJ" {
				t.Fatalf("parallel lookup did not share result: %q", got)
			}
		}
		if calls != 1 {
			t.Fatalf("expected one request for overlapping commands: %d", calls)
		}
		time.Sleep(radioCacheTTL)
		for range 2 {
			if got := client.status(t.Context()); got != radioUnavailable {
				t.Fatalf("refresh failure repeated a previous track as live: %q", got)
			}
		}
		if calls != 2 {
			t.Fatal("refresh failure was not briefly shared")
		}
		time.Sleep(radioCacheTTL)
		if got := client.status(t.Context()); got != "Now playing: Next Set by Example DJ" || calls != 3 {
			t.Fatalf("failed to recover after expiry: calls=%d status=%q", calls, got)
		}
	})
}

func TestRadioHandlerTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &Radio{client: newRadioClient(newPluginRoundTripper(func(r *http.Request) (*http.Response, error) {
			<-r.Context().Done()
			return nil, r.Context().Err()
		}))}
		sent := make(chan bot.Outgoing, 2)
		b := &bot.Bot{Config: bot.Config{CommandPrefix: "!"}, Queue: bot.NewQueue(1000, 20, func(m bot.Outgoing) { sent <- m })}
		start := time.Now()
		handled := p.Handle(b, bot.Message{Nick: "Alice", Target: "Echo", Text: "!l24"})
		elapsed := time.Since(start)
		b.Queue.Drain(t.Context())
		if !handled || elapsed != radioTimeout || len(sent) != 1 || (<-sent).Text != formatRadioReply("Alice", radioUnavailable) {
			t.Fatalf("slow endpoint did not produce one bounded fallback: handled=%v elapsed=%v", handled, elapsed)
		}
	})
}

func TestRadioReplyFitsIRCWithCompleteStationLink(t *testing.T) {
	for _, target := range []string{"#music", "#" + strings.Repeat("x", 180)} {
		reply := formatRadioReply(target, "Now playing: "+strings.Repeat("界", 500))
		if !utf8.ValidString(reply) || len("PRIVMSG "+target+" :"+reply+"\r\n") > 512 || !strings.HasSuffix(reply, "… — "+radioStationPage) {
			t.Fatalf("invalid or truncated station link: %q", reply)
		}
	}
}

func TestLiveRadio(t *testing.T) {
	if testing.Short() || os.Getenv("GOBOT_LIVE_RADIO") != "1" {
		t.Skip("set GOBOT_LIVE_RADIO=1 for a public metadata-only check")
	}
	sent := make(chan bot.Outgoing, 2)
	b := &bot.Bot{Config: bot.Config{CommandPrefix: "!"}, Queue: bot.NewQueue(1000, 20, func(m bot.Outgoing) { sent <- m })}
	p := &Radio{}
	if err := p.Init(nil, nil); err != nil {
		t.Fatal(err)
	}
	handled := p.Handle(b, bot.Message{Nick: "tester", Target: "#test", IsChannel: true, Text: "!lounge24"})
	b.Queue.Drain(t.Context())
	if !handled || len(sent) != 1 {
		t.Fatal("expected one radio reply")
	}
	reply := (<-sent).Text
	if !strings.HasPrefix(reply, radioPrefix+"Now playing: ") || !strings.HasSuffix(reply, radioStationPage) {
		t.Fatal("public metadata did not yield a current track and station link")
	}
	t.Log("public station metadata returned a current track and the fixed station link")
}
