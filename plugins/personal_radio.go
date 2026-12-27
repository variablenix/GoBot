package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/variablenix/GoBot/bot"
	"github.com/variablenix/GoBot/storage"
)

const personalRadioTimeout = 5 * time.Second

func (p *Radio) handlePersonalRadio(b *bot.Bot, m bot.Message, args string) {
	target := m.ReplyTarget()
	prefix := b.Config.CommandPrefix
	channel := ""
	if m.IsChannel {
		channel = m.Target
	}
	if !b.PluginEnabledForChannel("listenbrainz", channel) {
		b.Send(target, "Personal radio lookups require the ListenBrainz plugin, which is disabled here")
		return
	}

	username := strings.TrimSpace(args)
	if username == "" && p.db != nil {
		key := scopedKey(b.Config.NetworkName, "", pluginIdentity(m))
		raw, err := p.db.Get(listenBrainzBucket, key)
		if (err == nil && storage.Decode(raw, &username) != nil) || (err != nil && !errors.Is(err, storage.ErrNotFound)) {
			b.Send(target, "Cannot read saved ListenBrainz username; supply "+prefix+"radio <username>")
			return
		}
	}
	if !validListenBrainzUser(username) {
		b.Send(target, "usage: "+prefix+"radio <ListenBrainz username> (or save your default with "+prefix+"listenbrainz <username>)")
		return
	}
	select {
	case p.lb.slots <- struct{}{}:
		defer func() { <-p.lb.slots }()
	default:
		b.Send(target, "ListenBrainz is busy; please try again shortly")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), personalRadioTimeout)
	defer cancel()
	listens, err := p.lb.getPlayingNow(ctx, username, true)
	if err != nil {
		switch {
		case errors.Is(err, errListenBrainzUser):
			b.Send(target, "ListenBrainz user not found; check the username on listenbrainz.org")
		case errors.Is(err, errListenBrainzRate):
			b.Send(target, "ListenBrainz rate limit reached; please try again later")
		default:
			b.Send(target, "ListenBrainz now-playing information is temporarily unavailable")
		}
		return
	}
	if len(listens) == 0 {
		b.Send(target, boundListenBrainzReply(target, username, "ListenBrainz has no live playback update for "+cleanTerminalText(username), ""))
		return
	}
	metadata := listens[0].Metadata
	track := fmt.Sprintf("%q by %s", cleanTerminalText(metadata.Track), cleanTerminalText(metadata.Artist))
	var reply string
	switch {
	case metadata.Source.lounge24:
		// The station's own scrobbler reports that the broadcast is live,
		// even if this user isn't listening to it.
		reply = "[Lounge24 Radio broadcast; personal playback unconfirmed] " + track
	case metadata.Source.radioStation == "":
		// A listening client may report a track with no radio metadata at
		// all. Show the live ListenBrainz track, not a guessed station.
		reply = "[Station not reported] " + cleanTerminalText(username) + " is listening to " + track
	default:
		reply = "[" + metadata.Source.radioStation + "] " + cleanTerminalText(username) + " is listening to " + track
	}
	b.Send(target, boundListenBrainzReply(target, username, reply, ""))
}

// ListenBrainz permits extra client fields, but does not define a standard
// station field. Treat explicit station names as client assertions. Generic
// music-service metadata and origin URLs alone aren't proof of radio playback,
// except for known radio services. Never fetch or expose a client-submitted URL.
func personalRadioStation(station, stationName, service, serviceName, origin json.RawMessage) string {
	decode := func(field json.RawMessage) string {
		var value string
		_ = json.Unmarshal(field, &value)
		return value
	}
	for _, field := range []json.RawMessage{station, stationName} {
		label := cleanTerminalText(decode(field))
		if label != "" && !strings.Contains(label, "://") {
			return truncateUTF8Bytes(label, 80)
		}
	}
	classify := func(host string) string {
		host = strings.ToLower(strings.TrimSuffix(host, "."))
		switch {
		case host == "somafm.com" || strings.HasSuffix(host, ".somafm.com"):
			return "SomaFM"
		case host == "radioparadise.com" || strings.HasSuffix(host, ".radioparadise.com"):
			return "Radio Paradise"
		default:
			return ""
		}
	}
	// music_service is normally the provider's bare canonical domain.
	if station := classify(strings.TrimSpace(decode(service))); station != "" {
		return station
	}
	// Some clients submit the documented display name instead of a domain.
	switch strings.ToLower(strings.TrimSpace(decode(serviceName))) {
	case "somafm":
		return "SomaFM"
	case "radio paradise":
		return "Radio Paradise"
	}
	if u, err := url.Parse(decode(origin)); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil {
		return classify(u.Hostname())
	}
	return ""
}
