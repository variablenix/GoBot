package plugins

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/variablenix/GoBot/bot"
)

func askRecoveryFixtureConfig() bot.PluginConfig {
	return bot.PluginConfig{"search_assist_browser_enabled": false, "duckduckgo_enabled": false,
		"wikidata_fallback": false, "search_results_enabled": false}
}

func TestAskRecoveryFindsAnswerAfterEarlyAttemptsFinish(t *testing.T) {
	old := askHTTPClient
	t.Cleanup(func() { askHTTPClient = old })
	synctest.Test(t, func(t *testing.T) {
		started, requests := time.Now(), 0
		askHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(r *http.Request) (*http.Response, error) {
			requests++
			if r.URL.Query().Get("q") != "what is ExampleWidget?" {
				t.Error("recovery changed the original question")
			}
			if time.Since(started) < 3*time.Second {
				return newPluginResponse(200, `<html>No generated answer yet</html>`), nil
			}
			return newPluginResponse(200, `DDG.deep.deepPayload={"instantAnswers":[{"data":{"answer":"ExampleWidget is a manual instrument.","sources":[{"article":{"link":"https://example.org/widget"}}]}}]};`), nil
		})}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		source, found := (&Ask{}).findSource(ctx, "what is ExampleWidget?", askRecoveryFixtureConfig())
		if !found || source.Provider != "search_assist" || source.URL != "https://example.org/widget" {
			t.Fatalf("early empty replies lost the delayed answer: found=%t requests=%d", found, requests)
		}
		if requests > 6 || time.Since(started) >= 5*time.Second {
			t.Fatal("recovery exceeded its bounded request/time budget")
		}
	})
}

func TestAskRecoveryReservesTimeForSlowFallback(t *testing.T) {
	oldAsk, oldWeb, oldAPI := askHTTPClient, askWebHTTPClient, apiHTTPClient
	t.Cleanup(func() { askHTTPClient, askWebHTTPClient, apiHTTPClient = oldAsk, oldWeb, oldAPI })
	synctest.Test(t, func(t *testing.T) {
		started := time.Now()
		askHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host == "duckduckgo.com" && time.Since(started) >= 12*time.Second {
				return newPluginResponse(200, `DDG.deep.deepPayload={"instantAnswers":[{"data":{"answer":"ExampleWidget is a manual instrument."}}]};`), nil
			}
			return newPluginResponse(200, `{}`), nil
		})}
		askWebHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(*http.Request) (*http.Response, error) {
			return newPluginResponse(503, ""), nil
		})}
		apiHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(r *http.Request) (*http.Response, error) {
			<-r.Context().Done()
			return nil, r.Context().Err()
		})}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		source, found := (&Ask{}).findSource(ctx, "what is ExampleWidget?", bot.PluginConfig{"search_assist_browser_enabled": false})
		if !found || !strings.Contains(source.Summary, "manual instrument") || ctx.Err() != nil {
			t.Fatalf("slow fallback consumed the entire recovery window: found=%t elapsed=%s", found, time.Since(started))
		}
	})
}

func TestAskRecoveryPreservesOriginalSlowFallback(t *testing.T) {
	oldAsk, oldWeb, oldAPI := askHTTPClient, askWebHTTPClient, apiHTTPClient
	t.Cleanup(func() { askHTTPClient, askWebHTTPClient, apiHTTPClient = oldAsk, oldWeb, oldAPI })
	synctest.Test(t, func(t *testing.T) {
		askHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(*http.Request) (*http.Response, error) {
			return newPluginResponse(200, `{}`), nil
		})}
		askWebHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(*http.Request) (*http.Response, error) {
			return newPluginResponse(503, ""), nil
		})}
		apiHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(r *http.Request) (*http.Response, error) {
			timer := time.NewTimer(17 * time.Second)
			defer timer.Stop()
			select {
			case <-r.Context().Done():
				return nil, r.Context().Err()
			case <-timer.C:
				return newPluginResponse(200, `{"title":"ExampleWidget","extract":"ExampleWidget is a manual instrument.","content_urls":{"desktop":{"page":"https://en.wikipedia.org/wiki/ExampleWidget"}}}`), nil
			}
		})}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		source, found := (&Ask{}).findSource(ctx, "what is ExampleWidget?", bot.PluginConfig{"search_assist_browser_enabled": false})
		if !found || source.Provider != "wikipedia" || ctx.Err() != nil {
			t.Fatal("recovery discarded an original fallback that was still within its deadline")
		}
	})
}

func TestAskRecoveryMissIsBounded(t *testing.T) {
	old := askHTTPClient
	t.Cleanup(func() { askHTTPClient = old })
	synctest.Test(t, func(t *testing.T) {
		requests, started := 0, time.Now()
		askHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(*http.Request) (*http.Response, error) {
			requests++
			return newPluginResponse(200, `<html>No generated answer</html>`), nil
		})}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		if source, found := (&Ask{}).findSource(ctx, "what is ExampleWidget?", askRecoveryFixtureConfig()); found || source.Summary != "" {
			t.Fatal("empty responses became an answer")
		}
		if requests != 6 || time.Since(started) > 4*time.Second {
			t.Fatalf("unbounded recovery: requests=%d elapsed=%s", requests, time.Since(started))
		}
	})
}

func TestAskRecoveryHealthyAnswerSkipsReplay(t *testing.T) {
	old := askHTTPClient
	t.Cleanup(func() { askHTTPClient = old })
	synctest.Test(t, func(t *testing.T) {
		requests, started := 0, time.Now()
		askHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(*http.Request) (*http.Response, error) {
			requests++
			return newPluginResponse(200, `DDG.deep.deepPayload={"instantAnswers":[{"data":{"answer":"An existing successful answer."}}]};`), nil
		})}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		if _, found := (&Ask{}).findSource(ctx, "an example question", bot.PluginConfig{}); !found || requests != 1 || time.Since(started) != 0 {
			t.Fatalf("healthy answer was delayed or repeated: found=%t requests=%d", found, requests)
		}
	})
}

func TestAskRecoveryHangingAttemptLeavesAnotherChance(t *testing.T) {
	old := askHTTPClient
	t.Cleanup(func() { askHTTPClient = old })
	synctest.Test(t, func(t *testing.T) {
		requests := 0
		askHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(r *http.Request) (*http.Response, error) {
			requests++
			if requests <= 3 {
				return newPluginResponse(200, `<html>No generated answer</html>`), nil
			}
			if requests == 4 {
				<-r.Context().Done()
				return nil, r.Context().Err()
			}
			return newPluginResponse(200, `DDG.deep.deepPayload={"instantAnswers":[{"data":{"answer":"A recovered sourced answer."}}]};`), nil
		})}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		if _, found := (&Ask{}).findSource(ctx, "an example question", askRecoveryFixtureConfig()); !found || requests != 5 {
			t.Fatalf("one hanging request consumed all recovery attempts: found=%t requests=%d", found, requests)
		}
	})
}

func TestAskRecoveryCancellationJoinsActiveAttempt(t *testing.T) {
	old := askHTTPClient
	t.Cleanup(func() { askHTTPClient = old })
	synctest.Test(t, func(t *testing.T) {
		requests, stopped := 0, make(chan struct{})
		askHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(r *http.Request) (*http.Response, error) {
			requests++
			if requests <= 3 {
				return newPluginResponse(200, `<html>No generated answer</html>`), nil
			}
			defer close(stopped)
			<-r.Context().Done()
			return nil, r.Context().Err()
		})}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		go func() { time.Sleep(2 * time.Second); cancel() }()
		if _, found := (&Ask{}).findSource(ctx, "an example question", askRecoveryFixtureConfig()); found || requests != 4 || ctx.Err() == nil {
			t.Fatal("cancellation did not stop recovery")
		}
		select {
		case <-stopped:
		default:
			t.Fatal("a recovery worker outlived the command")
		}
	})
}

func TestAskRecoveryCanRecoverPublicFallback(t *testing.T) {
	oldAsk, oldWeb := askHTTPClient, askWebHTTPClient
	t.Cleanup(func() { askHTTPClient, askWebHTTPClient = oldAsk, oldWeb })
	synctest.Test(t, func(t *testing.T) {
		searches := 0
		askHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(*http.Request) (*http.Response, error) {
			return newPluginResponse(200, `{}`), nil
		})}
		askWebHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host == "www.bing.com" {
				searches++
				if searches == 1 {
					return newPluginResponse(503, ""), nil
				}
				return newPluginResponse(200, `<li class="b_algo"><h2><a href="https://example.org/widget">ExampleWidget explained</a></h2><div class="b_caption"><p>ExampleWidget is a manual instrument.</p></div></li>`), nil
			}
			return newPluginResponse(200, `<meta name="description" content="ExampleWidget is a manual instrument.">`), nil
		})}
		cfg := askRecoveryFixtureConfig()
		cfg["search_results_enabled"] = true
		before := askRecoveryFixtureConfig()
		before["search_results_enabled"] = true
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		source, found := (&Ask{}).findSource(ctx, "what is ExampleWidget?", cfg)
		if !found || source.Provider != "search_result" || searches != 2 || !reflect.DeepEqual(cfg, before) {
			t.Fatalf("fallback recovery or opt-outs changed: found=%t searches=%d", found, searches)
		}
	})
}

func TestAskRecoveryDoesNotReplayRefusals(t *testing.T) {
	old := askHTTPClient
	t.Cleanup(func() { askHTTPClient = old })
	for _, status := range []int{401, 403, 429, 503} {
		for _, preload := range []bool{false, true} {
			synctest.Test(t, func(t *testing.T) {
				pages, requests := 0, 0
				askHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(r *http.Request) (*http.Response, error) {
					requests++
					if r.URL.Path != "/assist.js" {
						pages++
						if preload {
							return newPluginResponse(200, `<script id="deep_preload_script" src="/assist.js"></script>`), nil
						}
					}
					response := newPluginResponse(status, "")
					response.Header.Set("Retry-After", "60")
					return response, nil
				})}
				ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
				defer cancel()
				_, found := (&Ask{}).findSource(ctx, "an example question", askRecoveryFixtureConfig())
				want := 1
				if preload {
					want = 2
				}
				if found || pages != 1 || requests != want {
					t.Fatalf("refusal replayed: status=%d preload=%t pages=%d requests=%d", status, preload, pages, requests)
				}
			})
		}
	}
}

func TestAskRecoveryRefusalStillAllowsFreeFallbacks(t *testing.T) {
	oldAsk, oldWeb := askHTTPClient, askWebHTTPClient
	t.Cleanup(func() { askHTTPClient, askWebHTTPClient = oldAsk, oldWeb })
	synctest.Test(t, func(t *testing.T) {
		requests := 0
		askHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(*http.Request) (*http.Response, error) {
			requests++
			return newPluginResponse(429, ""), nil
		})}
		askWebHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host == "www.bing.com" {
				return newPluginResponse(200, `<li class="b_algo"><h2><a href="https://example.org/widget">ExampleWidget explained</a></h2><div class="b_caption"><p>ExampleWidget is a manual instrument.</p></div></li>`), nil
			}
			return newPluginResponse(503, ""), nil
		})}
		cfg := askRecoveryFixtureConfig()
		cfg["search_results_enabled"] = true
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		source, found := (&Ask{}).findSource(ctx, "what is ExampleWidget?", cfg)
		if !found || source.Provider != "search_result" || requests != 1 {
			t.Fatal("Assist throttling suppressed an independent free fallback")
		}
	})
}

func TestAskRecoveryProducesOneReplyAndCachesSuccess(t *testing.T) {
	old := askHTTPClient
	t.Cleanup(func() { askHTTPClient = old })
	synctest.Test(t, func(t *testing.T) {
		started := time.Now()
		askHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(*http.Request) (*http.Response, error) {
			if time.Since(started) < 3*time.Second {
				return newPluginResponse(200, `<html>No generated answer yet</html>`), nil
			}
			return newPluginResponse(200, `DDG.deep.deepPayload={"instantAnswers":[{"data":{"answer":"ExampleWidget is a manual instrument.","sources":[{"article":{"link":"https://example.org/widget"}}]}}]};`), nil
		})}
		cfg := askRecoveryFixtureConfig()
		cfg["timeout_seconds"], cfg["cooldown_seconds"], cfg["cache_seconds"] = 20, 15, 300
		plugin := &Ask{}
		if err := plugin.Init(cfg, nil); err != nil {
			t.Fatal(err)
		}
		sent := make(chan bot.Outgoing, 3)
		queue := bot.NewQueue(1, 1, func(message bot.Outgoing) { sent <- message })
		defer queue.Drain(context.Background())
		b := &bot.Bot{Config: bot.Config{CommandPrefix: "!"}, Queue: queue}
		message := bot.Message{Nick: "Tester", User: "user", Host: "example.invalid", Target: "#test", IsChannel: true, Text: "!ask what is ExampleWidget?"}
		if !plugin.Handle(b, message) {
			t.Fatal("command was not handled")
		}
		queue.Drain(context.Background())
		if len(sent) != 1 {
			t.Fatalf("sent %d replies, want one", len(sent))
		}
		reply := <-sent
		if reply.Target != "#test" || !strings.Contains(reply.Text, "manual instrument") || strings.Contains(reply.Text, "cooling down") {
			t.Fatal("recovery did not produce the normal single answer")
		}
		if _, found := plugin.cached("what is ExampleWidget?", 300); !found {
			t.Fatal("recovered success was not cached")
		}
		if plugin.last[askSenderKey(message)] != started {
			t.Fatal("internal recovery consumed another sender cooldown")
		}
	})
}
