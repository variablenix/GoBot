package plugins

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/variablenix/GoBot/bot"
	"github.com/variablenix/GoBot/internal/radiopresence"
)

func TestRadioPrefersAuthenticatedPersonalPresence(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "presence")
	scope, err := radiopresence.AccountScope("ouch", "listener")
	if err != nil {
		t.Fatal(err)
	}
	if err := radiopresence.Write(dir, scope, radiopresence.Report{Playing: true, Station: "Example Jazz\ufe0f"}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	lb := newTestListenBrainz(t, nil, func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Path != "/1/user/music_fan/playing-now" {
			t.Errorf("unexpected fallback: %s", r.URL.Path)
		}
		return newPluginResponse(200, personalRadioFixture(`{"radio_station":"Example FM"}`)), nil
	})
	p := &Radio{lb: lb.client, presenceDir: dir}
	for _, check := range []struct {
		network, account, command, want string
	}{
		{"ouch", "LISTENER", "!radio", "[Example Jazz] Live radio"},
		{"elsewhere", "listener", "!radio", "usage: !radio"},
		{"ouch", "someone-else", "!radio", "usage: !radio"},
		{"ouch", "*", "!radio", "usage: !radio"},
		{"ouch", "listener", "!radio music_fan", "[Example FM]"},
	} {
		cfg := bot.Config{CommandPrefix: "!", NetworkName: check.network}
		reply := personalRadioReply(t, p, cfg, bot.Message{Nick: "Alice", Account: check.account,
			Target: "#music", IsChannel: true, Text: check.command})
		if !strings.Contains(reply, check.want) || strings.ContainsRune(reply, '\ufe0f') {
			t.Fatalf("%+v: %q", check, reply)
		}
	}
	if err := radiopresence.Write(dir, scope, radiopresence.Report{}); err != nil {
		t.Fatal(err)
	}
	reply := personalRadioReply(t, p, bot.Config{CommandPrefix: "!", NetworkName: "ouch"},
		bot.Message{Nick: "Alice", Account: "listener", Target: "Echo", Text: "!radio"})
	if !strings.Contains(reply, "No radio signal yet") || calls != 1 {
		t.Fatalf("paused report unexpectedly fell back: reply=%q upstream lookups=%d", reply, calls)
	}
}
