package plugins

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/variablenix/GoBot/bot"
)

func TestAskDefinitionRecoversWithPublicSearch(t *testing.T) {
	oldAsk, oldWeb, oldAPI := askHTTPClient, askWebHTTPClient, apiHTTPClient
	t.Cleanup(func() { askHTTPClient, askWebHTTPClient, apiHTTPClient = oldAsk, oldWeb, oldAPI })
	askHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(*http.Request) (*http.Response, error) {
		return newPluginResponse(200, `{}`), nil
	})}
	apiHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(*http.Request) (*http.Response, error) {
		return newPluginResponse(404, `{}`), nil
	})}
	var searches atomic.Int32
	askWebHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "www.bing.com" {
			searches.Add(1)
			if r.URL.Query().Get("q") != "what is ExampleWidget?" {
				t.Error("fallback changed the question")
			}
			return newPluginResponse(200, `<li class="b_algo"><h2><a href="https://example.org/widget">ExampleWidget explained</a></h2><div class="b_caption"><p>ExampleWidget is a manual measuring instrument.</p></div></li>`), nil
		}
		return newPluginResponse(200, `<meta name="description" content="ExampleWidget is a manual measuring instrument.">`), nil
	})}
	for _, assist := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		source, found := (&Ask{}).findSource(ctx, "what is ExampleWidget?", bot.PluginConfig{
			"search_assist_enabled": assist, "search_assist_browser_enabled": false,
		})
		cancel()
		if !found || source.Provider != "search_result" || source.URL != "https://example.org/widget" || !strings.Contains(source.Summary, "manual measuring instrument") {
			t.Fatalf("definition fell through to a bare link: %+v found=%t", source, found)
		}
	}
	if searches.Load() != 2 {
		t.Fatalf("public searches=%d, want 2", searches.Load())
	}
}

func TestAskDefinitionPreservesSuccessfulProvidersAndOptOuts(t *testing.T) {
	oldAsk, oldWeb, oldAPI := askHTTPClient, askWebHTTPClient, apiHTTPClient
	t.Cleanup(func() { askHTTPClient, askWebHTTPClient, apiHTTPClient = oldAsk, oldWeb, oldAPI })
	apiHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(*http.Request) (*http.Response, error) {
		return newPluginResponse(404, `{}`), nil
	})}
	askWebHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(*http.Request) (*http.Response, error) {
		t.Error("public search should not run on this path")
		return newPluginResponse(503, ""), nil
	})}
	for _, test := range []struct {
		name, question, payload string
		search, wantFound       bool
	}{
		{"instant-answer", "what is ExampleWidget?", `{"AbstractText":"ExampleWidget is a manual instrument."}`, true, true},
		{"search-disabled", "what is ExampleWidget?", `{}`, false, false},
		{"relationship", "who created ExampleWidget?", `{}`, true, false},
		{"date", "when was ExampleWidget released?", `{}`, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			askHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(*http.Request) (*http.Response, error) {
				return newPluginResponse(200, test.payload), nil
			})}
			source, found := (&Ask{}).findSource(t.Context(), test.question, bot.PluginConfig{
				"search_assist_enabled": false, "search_assist_browser_enabled": false,
				"search_results_enabled": test.search, "wikidata_fallback": false,
			})
			if found != test.wantFound || found && !strings.Contains(source.Summary, "manual instrument") {
				t.Fatalf("existing provider or opt-out changed: found=%t", found)
			}
		})
	}
}

func TestAskDefinitionSearchRequiresTheWholeSubject(t *testing.T) {
	for _, test := range []struct {
		question, text string
		want           bool
	}{
		{"what is Go?", "Google search and GoKart racing.", false},
		{"what is Go?", "Go is an open-source programming language.", true},
		{"what is Example Widget?", "Example is a sample.", false},
		{"what is Example Widget?", "EXAMPLE-WIDGET is a manual instrument.", true},
		{"what is ExampleWidget?", "OtherExampleWidget is a different product.", false},
		{"what is ExampleWidget?", "ExampleWidget: a manual instrument.", true},
	} {
		if got := askDefinitionRelevant(test.question, test.text); got != test.want {
			t.Errorf("subject match=%t, want %t for %q", got, test.want, test.text)
		}
	}
	results := []askRenderedSearchResult{
		{Title: "Unrelated first result", URL: "https://example.org/unrelated", Snippet: "Other products."},
		{Title: "ExampleWidget", URL: "http://127.0.0.1/private", Snippet: "ExampleWidget is a manual instrument."},
		{Title: "ExampleWidget", URL: "https://example.org/widget", Snippet: "ExampleWidget is a manual instrument."},
	}
	selected, found := selectAskSearchResult("what is ExampleWidget?", results)
	if !found || selected.URL != "https://example.org/widget" {
		t.Fatal("unrelated or private definition result selected")
	}
}

func TestAskDefinitionKeepsSnippetWhenOriginLosesSubject(t *testing.T) {
	old := askWebHTTPClient
	t.Cleanup(func() { askWebHTTPClient = old })
	askWebHTTPClient = &http.Client{Transport: newPluginRoundTripper(func(r *http.Request) (*http.Response, error) {
		if deadline, ok := r.Context().Deadline(); !ok || time.Until(deadline) > 600*time.Millisecond {
			t.Error("origin refresh is not bounded")
		}
		return newPluginResponse(200, `<meta name="description" content="Subscribe to our newsletter.">`), nil
	})}
	source, found := fetchAskSearchResult(t.Context(), askRenderedSearchResult{
		Title: "ExampleWidget", URL: "https://example.org/widget",
		Snippet: "ExampleWidget is a manual instrument.",
	}, "what is ExampleWidget?")
	if !found || !strings.Contains(source.Summary, "manual instrument") || strings.Contains(source.Summary, "newsletter") {
		t.Fatal("origin boilerplate replaced the relevant definition snippet")
	}
}
