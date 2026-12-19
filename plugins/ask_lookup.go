package plugins

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/variablenix/GoBot/bot"
)

const (
	askHedgeDelay       = 650 * time.Millisecond
	askAssistPreference = 200 * time.Millisecond
	askRecoveryWindow   = 4 * time.Second
	askRecoveryDelay    = 750 * time.Millisecond
)

type askAssistStopKey struct{}
type askAssistStopState struct{ stopped atomic.Bool }

func askAssistStopped(ctx context.Context) bool {
	state, _ := ctx.Value(askAssistStopKey{}).(*askAssistStopState)
	return state != nil && state.stopped.Load()
}

type askLookupTask struct {
	delay  time.Duration
	lookup func(context.Context) (askSource, bool)
}

func (p *Ask) findSource(ctx context.Context, question string, cfg bot.PluginConfig) (askSource, bool) {
	if ctx.Err() != nil {
		return askSource{}, false
	}
	if !cfg.Bool("search_assist_enabled", true) {
		return p.findSourceSequential(ctx, question, cfg)
	}
	ctx = context.WithValue(ctx, askAssistStopKey{}, &askAssistStopState{})
	return p.findSourcePass(ctx, question, cfg, false)
}

func (p *Ask) findSourcePass(ctx context.Context, question string, cfg bot.PluginConfig, recovering bool) (askSource, bool) {
	// Give a healthy lightweight Search Assist request a head start. Its
	// existing normalized retries and final original-question recovery remain
	// available, but cannot hold independent answer providers behind a slow
	// request or an unavailable browser.
	tasks := []askLookupTask{{lookup: func(ctx context.Context) (askSource, bool) {
		if recovering {
			return askRecoverSearchAssist(ctx, question)
		}
		return p.findSourceSequential(ctx, question, bot.PluginConfig{
			"search_assist_browser_enabled": false, "search_results_enabled": false,
			"duckduckgo_enabled": false, "wikidata_fallback": false,
		})
	}}}
	if !recovering && cfg.Bool("search_assist_browser_enabled", true) {
		tasks = append(tasks, askLookupTask{delay: askHedgeDelay, lookup: func(ctx context.Context) (askSource, bool) {
			step, cancel := askBrowserStepContext(ctx)
			defer cancel()
			return askDuckDuckGoRenderedSearchAssist(step, question, cfg.String("browser_path", ""), cfg.Bool("search_results_enabled", true))
		}})
	}
	if cfg.Bool("duckduckgo_enabled", true) || cfg.Bool("wikidata_fallback", true) || cfg.Bool("search_results_enabled", true) {
		fallbackCfg := make(bot.PluginConfig, len(cfg)+2)
		for key, value := range cfg {
			fallbackCfg[key] = value
		}
		fallbackCfg["search_assist_enabled"] = false
		fallbackCfg["search_assist_browser_enabled"] = false
		tasks = append(tasks, askLookupTask{delay: askHedgeDelay, lookup: func(ctx context.Context) (askSource, bool) {
			return p.findSourceOnce(ctx, question, fallbackCfg)
		}})
	}
	if recovering {
		return askRaceSources(ctx, tasks, askAssistPreference)
	}
	return askRaceSourcesWithRecovery(ctx, tasks, askAssistPreference, func(ctx context.Context) (askSource, bool) {
		if askAssistStopped(ctx) && !cfg.Bool("duckduckgo_enabled", true) &&
			!cfg.Bool("wikidata_fallback", true) && !cfg.Bool("search_results_enabled", true) {
			return askSource{}, false
		}
		if !askWaitForRetry(ctx, askRecoveryDelay) {
			return askSource{}, false
		}
		// One HTTP-only second chance; original fallbacks retain their deadlines
		// and may still win. Never recursively recover or restart the browser.
		recoveryCtx, cancel := context.WithTimeout(ctx, askRecoveryWindow)
		defer cancel()
		return p.findSourcePass(recoveryCtx, question, cfg, true)
	})
}

func askRecoverSearchAssist(ctx context.Context, question string) (askSource, bool) {
	for _, delay := range []time.Duration{0, 800 * time.Millisecond, 1500 * time.Millisecond} {
		if askAssistStopped(ctx) || !askWaitForRetry(ctx, delay) {
			break
		}
		step, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
		source, found := askDuckDuckGoSearchAssistOnce(step, question, duckDuckGoSearchAssistURL(question))
		cancel()
		if found {
			return source, true
		}
	}
	return askSource{}, false
}

// askRaceSources returns the first usable answer, with a short preference
// window for Search Assist. It cancels and joins losing tasks before returning
// so lookups cannot outlive a request or accumulate orphaned browser workers.
func askRaceSources(parent context.Context, tasks []askLookupTask, preference time.Duration) (askSource, bool) {
	return askRaceSourcesWithRecovery(parent, tasks, preference, nil)
}

func askRaceSourcesWithRecovery(parent context.Context, tasks []askLookupTask, preference time.Duration, recovery func(context.Context) (askSource, bool)) (askSource, bool) {
	if parent.Err() != nil || len(tasks) == 0 {
		return askSource{}, false
	}
	ctx, cancel := context.WithCancel(parent)
	type outcome struct {
		source askSource
		found  bool
	}
	results := make(chan outcome, len(tasks)+1)
	var workers sync.WaitGroup
	defer func() {
		cancel()
		workers.Wait()
	}()
	for _, task := range tasks {
		workers.Add(1)
		go func() {
			defer workers.Done()
			if !askWaitForRetry(ctx, task.delay) {
				results <- outcome{}
				return
			}
			source, found := runAskLookup(ctx, task.lookup)
			results <- outcome{source, found && source.Summary != ""}
		}()
	}
	var fallback askSource
	found := false
	deadline, bounded := ctx.Deadline()
	if !bounded || time.Until(deadline) < 6*time.Second {
		recovery = nil
	}
	var recoveryTimer *time.Timer
	var recoveryDue <-chan time.Time
	if recovery != nil && time.Until(deadline) >= 12*time.Second {
		recoveryTimer = time.NewTimer(time.Until(deadline) - askRecoveryWindow)
		recoveryDue = recoveryTimer.C
		defer recoveryTimer.Stop()
	}
	remaining, recoveryStarted := len(tasks), false
	startRecovery := func() {
		if recovery == nil || recoveryStarted || found || ctx.Err() != nil || time.Until(deadline) < 2*time.Second {
			return
		}
		recoveryStarted = true
		recoveryDue = nil
		if recoveryTimer != nil {
			recoveryTimer.Stop()
		}
		remaining++
		workers.Add(1)
		go func() {
			defer workers.Done()
			source, found := runAskLookup(ctx, recovery)
			results <- outcome{source, found && source.Summary != ""}
		}()
	}
	var timer *time.Timer
	var preferenceExpired <-chan time.Time
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	for remaining > 0 {
		select {
		case result := <-results:
			remaining--
			if result.found {
				if result.source.Provider == "search_assist" {
					return result.source, true
				}
				if !found {
					fallback, found = result.source, true
					timer = time.NewTimer(preference)
					preferenceExpired = timer.C
				}
			}
			if remaining == 0 && !found {
				startRecovery()
			}
		case <-recoveryDue:
			recoveryDue = nil
			startRecovery()
		case <-preferenceExpired:
			return fallback, found
		case <-ctx.Done():
			return fallback, found
		}
	}
	return fallback, found
}

// Provider workers run outside the bot's normal command-handler panic guard.
// Keep an upstream failure confined to its lane, without logging query data.
func runAskLookup(ctx context.Context, lookup func(context.Context) (askSource, bool)) (source askSource, found bool) {
	defer func() {
		if recover() != nil {
			source, found = askSource{}, false
		}
	}()
	return lookup(ctx)
}
