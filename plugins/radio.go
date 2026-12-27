package plugins

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/variablenix/GoBot/bot"
	"github.com/variablenix/GoBot/storage"
)

const (
	radioHost        = "https://radio.aklein.studio"
	radioStation     = "lounge24_radio"
	radioEndpoint    = radioHost + "/api/nowplaying/" + radioStation
	radioStationPage = radioHost + "/public/" + radioStation
	radioPrefix      = "[Lounge24 Radio] "
	radioUnavailable = "Now-playing information is temporarily unavailable"
	radioTimeout     = 4 * time.Second
	radioCacheTTL    = 5 * time.Second
	radioMaxBody     = 128 << 10
)

var sharedRadio = newRadioClient(nil)

type Radio struct {
	client *radioClient
	lb     *listenBrainzClient
	db     *storage.DB
}

func (*Radio) Name() string       { return "radio" }
func (*Radio) Commands() []string { return []string{"radio", "l24", "lounge24"} }
func (*Radio) Help() string {
	return "!radio [ListenBrainz username] — your current radio stream; !l24 or !lounge24 — what's live on Lounge24 Radio (no username)"
}
func (p *Radio) Init(_ bot.PluginConfig, db *storage.DB) error {
	p.client = sharedRadio
	p.lb = sharedListenBrainz
	p.db = db
	return nil
}

func (p *Radio) Handle(b *bot.Bot, m bot.Message) bool {
	cmd, args, ok := bot.IsCommand(m, b.Config.CommandPrefix)
	if !ok {
		return false
	}
	switch cmd {
	case "radio":
		p.handlePersonalRadio(b, m, args)
		return true
	case "l24", "lounge24":
	default:
		return false
	}
	if args != "" {
		b.Send(m.ReplyTarget(), "usage: "+b.Config.CommandPrefix+cmd+" (no username needed)")
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), radioTimeout)
	defer cancel()
	b.Send(m.ReplyTarget(), formatRadioReply(m.ReplyTarget(), p.client.status(ctx)))
	return true
}

func formatRadioReply(target, status string) string {
	limit := min(450, 512-len("PRIVMSG "+target+" :\r\n"))
	const tail = " — " + radioStationPage
	if limit < len(radioPrefix)+len(tail)+1 {
		if limit >= len(radioStationPage) {
			return radioStationPage
		}
		// No full URL can fit a target this long. Never send a broken link.
		return truncateUTF8Bytes(radioPrefix+status, limit)
	}
	return truncateUTF8Bytes(radioPrefix+status, limit-len(tail)) + tail
}

type radioClient struct {
	http *http.Client
	gate chan struct{}

	// Cache one station across IRC networks, guarded by gate.
	cached string
	until  time.Time
}

func newRadioClient(transport http.RoundTripper) *radioClient {
	return &radioClient{
		http: &http.Client{
			Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		gate: make(chan struct{}, 1),
	}
}

func (c *radioClient) status(ctx context.Context) string {
	select {
	case c.gate <- struct{}{}:
		defer func() { <-c.gate }()
	case <-ctx.Done():
		return radioUnavailable
	}
	if ctx.Err() != nil {
		return radioUnavailable
	}
	if time.Now().Before(c.until) {
		return c.cached
	}
	// Briefly reuse all outcomes to bound upstream traffic during outages as
	// well as on success. Never return a previous track after refresh fails.
	c.cached = c.fetchStatus(ctx)
	c.until = time.Now().Add(radioCacheTTL)
	return c.cached
}

func (c *radioClient) fetchStatus(ctx context.Context) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, radioEndpoint, nil)
	if err != nil {
		return radioUnavailable
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "GoBot/1.0 ( https://github.com/variablenix/GoBot )")
	res, err := c.http.Do(req)
	if err != nil {
		return radioUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return radioUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, radioMaxBody+1))
	if err != nil || len(raw) > radioMaxBody {
		return radioUnavailable
	}
	var data struct {
		Station struct {
			Shortcode string `json:"shortcode"`
		} `json:"station"`
		Online  *bool `json:"is_online"`
		Playing struct {
			Song struct {
				Title  string `json:"title"`
				Artist string `json:"artist"`
				Text   string `json:"text"`
			} `json:"song"`
		} `json:"now_playing"`
	}
	if json.Unmarshal(raw, &data) != nil || data.Station.Shortcode != radioStation || data.Online == nil {
		return radioUnavailable
	}
	if !*data.Online {
		return "Station is offline"
	}
	song := data.Playing.Song
	if title := cleanTerminalText(song.Title); title != "" {
		status := "Now playing: " + title
		if artist := cleanTerminalText(song.Artist); artist != "" {
			status += " by " + artist
		}
		return status
	}
	if title := cleanTerminalText(song.Text); title != "" {
		return "Now playing: " + title
	}
	return "Station is online, but no current track is listed"
}
