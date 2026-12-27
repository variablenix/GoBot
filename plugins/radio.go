package plugins

import (
	"github.com/variablenix/GoBot/bot"
	"github.com/variablenix/GoBot/storage"
)

type Radio struct {
	lb *listenBrainzClient
	db *storage.DB
}

func (*Radio) Name() string       { return "radio" }
func (*Radio) Commands() []string { return []string{"radio"} }
func (*Radio) Help() string {
	return "!radio [ListenBrainz username] — show a live radio track when the source reports a station"
}
func (p *Radio) Init(_ bot.PluginConfig, db *storage.DB) error {
	p.lb = sharedListenBrainz
	p.db = db
	return nil
}

func (p *Radio) Handle(b *bot.Bot, m bot.Message) bool {
	cmd, args, ok := bot.IsCommand(m, b.Config.CommandPrefix)
	if !ok || cmd != "radio" {
		return false
	}
	p.handlePersonalRadio(b, m, args)
	return true
}
