package plugins

import (
	"strings"
	"time"

	"github.com/variablenix/GoBot/bot"
	"github.com/variablenix/GoBot/internal/radiopresence"
	"github.com/variablenix/GoBot/storage"
)

type Radio struct {
	lb          *listenBrainzClient
	db          *storage.DB
	presenceDir string
}

func (*Radio) Name() string       { return "radio" }
func (*Radio) Commands() []string { return []string{"radio"} }
func (*Radio) Help() string {
	return "!radio [ListenBrainz username] — show a live radio track when the source reports a station"
}
func (p *Radio) Init(config bot.PluginConfig, db *storage.DB) error {
	p.lb = sharedListenBrainz
	p.db = db
	p.presenceDir = config.String("presence_dir", radiopresence.DefaultDir)
	return nil
}

func (p *Radio) Handle(b *bot.Bot, m bot.Message) bool {
	cmd, args, ok := bot.IsCommand(m, b.Config.CommandPrefix)
	if !ok || cmd != "radio" {
		return false
	}
	if strings.TrimSpace(args) == "" && p.replyWithPresence(b, m) {
		return true
	}
	p.handlePersonalRadio(b, m, args)
	return true
}

func (p *Radio) replyWithPresence(b *bot.Bot, m bot.Message) bool {
	scope, err := radiopresence.AccountScope(b.Config.NetworkName, m.Account)
	if err != nil {
		return false
	}
	report, found, err := radiopresence.Read(p.presenceDir, scope, time.Now())
	if err != nil || !found {
		return false
	}
	target := m.ReplyTarget()
	limit := min(450, 512-len("PRIVMSG "+target+" :\r\n"))
	reply := noPersonalRadioReply
	if report.Playing {
		station := truncateUTF8Bytes(cleanTerminalText(report.Station), 80)
		if station == "" {
			return false
		}
		reply = "[" + station + "] Live radio"
		if title := cleanTerminalText(report.Title); title != "" {
			reply += ": " + title
			if artist := cleanTerminalText(report.Artist); artist != "" {
				reply += " by " + artist
			}
		}
	}
	b.Send(target, truncateUTF8Bytes(reply, limit))
	return true
}
