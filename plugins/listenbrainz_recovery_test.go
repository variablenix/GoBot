package plugins

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/variablenix/GoBot/bot"
	"github.com/variablenix/GoBot/storage"
)

func TestListenBrainzPMThenChannelReusesFreshSuccess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db, err := storage.Open(filepath.Join(t.TempDir(), "music.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		calls := 0
		p := newTestListenBrainz(t, db, func(*http.Request) (*http.Response, error) {
			calls++
			if calls > 1 {
				return newPluginResponse(502, ""), nil
			}
			return newPluginResponse(200, lbCurrentFixture), nil
		})
		sent := make(chan bot.Outgoing, 4)
		b := &bot.Bot{Config: bot.Config{CommandPrefix: "!", NetworkName: "primary"},
			Queue: bot.NewQueue(1000, 20, func(m bot.Outgoing) { sent <- m })}
		for _, message := range []bot.Message{
			{Nick: "Alice", Account: "listener", Target: "Echo", Text: "!np music_fan"},
			{Nick: "Alice", Account: "listener", Target: "#music", IsChannel: true, Text: "!np"},
		} {
			if !p.Handle(b, message) {
				t.Fatal("now-playing command was not handled")
			}
		}
		b.Queue.Drain(t.Context())
		first, second := <-sent, <-sent
		if calls != 1 || first.Target != "Alice" || second.Target != "#music" ||
			!strings.Contains(first.Text, "is listening to") || second.Text != first.Text {
			t.Fatalf("fresh PM result was not reused in channel: calls=%d, first=%+v, second=%+v", calls, first, second)
		}
	})
}

func TestListenBrainzSlowHealthyCurrentKeepsOriginalBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		p := newTestListenBrainz(t, nil, func(r *http.Request) (*http.Response, error) {
			calls++
			select {
			case <-time.After(3 * time.Second):
				return newPluginResponse(200, lbCurrentFixture), nil
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
		})
		start := time.Now()
		reply := listenBrainzReply(t, p, "primary", "listener", "Alice", "!np music_fan")
		if calls != 1 || time.Since(start) != 3*time.Second || !strings.Contains(reply, "is listening to") {
			t.Fatalf("recovery shortened a healthy request's budget: calls=%d reply=%s", calls, reply)
		}
	})
}

func TestListenBrainzCurrentTransientRetryHonorsCooldown(t *testing.T) {
	for _, seconds := range []int{0, 2, 30} {
		t.Run(fmt.Sprintf("retry_after_%d", seconds), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				calls := 0
				p := newTestListenBrainz(t, nil, func(r *http.Request) (*http.Response, error) {
					calls++
					if calls == 1 {
						res := newPluginResponse(503, "")
						if seconds > 0 {
							res.Header.Set("Retry-After", fmt.Sprint(seconds))
						}
						return res, nil
					}
					if !strings.HasSuffix(r.URL.Path, "/playing-now") {
						t.Error("current retry unexpectedly became a history lookup")
					}
					return newPluginResponse(200, lbCurrentFixture), nil
				})
				start := time.Now()
				reply := listenBrainzReply(t, p, "primary", "listener", "Alice", "!np music_fan")
				if seconds == 30 {
					if calls != 1 || time.Since(start) != p.timeout || !strings.Contains(reply, "timed out") {
						t.Fatal("long provider cooldown was bypassed or ignored the command deadline")
					}
				} else if calls != 2 || !strings.Contains(reply, "is listening to") || time.Since(start) != time.Duration(max(seconds, 1))*time.Second {
					t.Fatalf("current-track retry failed or violated spacing: calls=%d reply=%s", calls, reply)
				}
			})
		})
	}
}

func TestListenBrainzSharedLookupCancellationIsIsolated(t *testing.T) {
	for _, cancelLeader := range []bool{false, true} {
		t.Run(fmt.Sprintf("cancel_leader_%v", cancelLeader), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var calls atomic.Int32
				started, release := make(chan struct{}), make(chan struct{})
				p := newTestListenBrainz(t, nil, func(r *http.Request) (*http.Response, error) {
					if calls.Add(1) == 1 {
						close(started)
						select {
						case <-r.Context().Done():
							return nil, r.Context().Err()
						case <-release:
						}
					}
					return newPluginResponse(200, lbCurrentFixture), nil
				})
				leaderCtx, leaderCancel := context.WithCancel(t.Context())
				defer leaderCancel()
				followerCtx, followerCancel := context.WithCancel(t.Context())
				defer followerCancel()
				leader, follower := make(chan error, 1), make(chan error, 1)
				go func() {
					_, _, _, err := p.client.lookup(leaderCtx, "music_fan")
					leader <- err
				}()
				<-started
				go func() {
					_, playing, _, err := p.client.lookup(followerCtx, "music_fan")
					if err == nil && !playing {
						err = errors.New("lost current playing status")
					}
					follower <- err
				}()
				synctest.Wait()
				wantCalls := int32(1)
				if cancelLeader {
					leaderCancel()
					if err := <-leader; !errors.Is(err, context.Canceled) {
						t.Fatalf("leader ignored cancellation: %v", err)
					}
					if err := <-follower; err != nil {
						t.Fatalf("follower inherited leader cancellation: %v", err)
					}
					wantCalls = 2
				} else {
					followerCancel()
					if err := <-follower; !errors.Is(err, context.Canceled) {
						t.Fatalf("waiting follower ignored cancellation: %v", err)
					}
					close(release)
					if err := <-leader; err != nil {
						t.Fatalf("canceling follower canceled leader: %v", err)
					}
				}
				if calls.Load() != wantCalls || len(p.client.work) != 0 {
					t.Fatal("cancellation leaked or duplicated shared work")
				}
			})
		})
	}
}

func TestListenBrainzIncompleteResultsAreNotCached(t *testing.T) {
	for _, failure := range []string{"empty", "partial", "invalid", "not_found", "throttled"} {
		t.Run(failure, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				healthy := false
				calls := 0
				p := newTestListenBrainz(t, nil, func(r *http.Request) (*http.Response, error) {
					calls++
					if healthy || (failure == "partial" && strings.HasSuffix(r.URL.Path, "/listens")) {
						return newPluginResponse(200, lbCurrentFixture), nil
					}
					switch failure {
					case "empty":
						return newPluginResponse(200, lbEmptyFixture), nil
					case "partial":
						return newPluginResponse(503, ""), nil
					case "invalid":
						return newPluginResponse(200, `{}`), nil
					case "not_found":
						return newPluginResponse(404, ""), nil
					default:
						return newPluginResponse(429, ""), nil
					}
				})
				_, _, _, _ = p.client.lookup(t.Context(), "music_fan")
				if len(p.client.cache) != 0 {
					t.Fatal("incomplete result was cached")
				}
				before := calls
				healthy = true
				listens, playing, unavailable, err := p.client.lookup(t.Context(), "music_fan")
				if err != nil || len(listens) != 1 || !playing || unavailable || calls != before+1 {
					t.Fatal("prior failure or empty history masked provider recovery")
				}
			})
		})
	}
}

func TestListenBrainzCacheIsBoundedAndNeverServesExpiredTrack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		p := newTestListenBrainz(t, nil, func(*http.Request) (*http.Response, error) {
			calls++
			return newPluginResponse(200, lbCurrentFixture), nil
		})
		for i := range 128 {
			p.client.cache[fmt.Sprintf("profile_%d", i)] = listenBrainzCached{expires: time.Now().Add(time.Hour)}
		}
		_, _, _, err := p.client.lookup(t.Context(), "music_fan")
		if err != nil || len(p.client.cache) != 128 {
			t.Fatal("public-profile cache exceeded its size bound")
		}
		p.client.next = time.Now().Add(time.Hour)
		if _, playing, _, err := p.client.lookup(t.Context(), "music_fan"); err != nil || !playing || calls != 1 {
			t.Fatal("fresh cached success made another request during provider cooldown")
		}
		time.Sleep(5 * time.Second)
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if listens, playing, _, err := p.client.lookup(ctx, "music_fan"); !errors.Is(err, context.DeadlineExceeded) || len(listens) != 0 || playing || calls != 1 {
			t.Fatal("expired track was served as current or provider cooldown was bypassed")
		}
	})
}

func TestListenBrainzTransientInvalidResponseRecovers(t *testing.T) {
	for _, endpoint := range []string{"playing-now", "listens"} {
		t.Run(endpoint, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				calls := 0
				var starts []time.Time
				p := newTestListenBrainz(t, nil, func(r *http.Request) (*http.Response, error) {
					starts = append(starts, time.Now())
					if endpoint == "listens" && strings.HasSuffix(r.URL.Path, "/playing-now") {
						return newPluginResponse(200, lbEmptyFixture), nil
					}
					if !strings.HasSuffix(r.URL.Path, "/"+endpoint) {
						t.Errorf("retried the wrong endpoint: %s", r.URL.Path)
					}
					calls++
					if calls == 1 {
						return newPluginResponse(200, `{`), nil
					}
					return newPluginResponse(200, lbCurrentFixture), nil
				})
				reply := listenBrainzReply(t, p, "primary", "listener", "Alice", "!np music_fan")
				want := "is listening to"
				if endpoint == "listens" {
					want = "last played"
				}
				if calls != 2 || !strings.Contains(reply, want) {
					t.Fatalf("invalid response required another command: calls=%d, reply=%s", calls, reply)
				}
				for i := 1; i < len(starts); i++ {
					if starts[i].Sub(starts[i-1]) < time.Second {
						t.Fatal("recovery bypassed provider request spacing")
					}
				}
			})
		})
	}
}

func TestListenBrainzOverlappingLookupsShareWork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		started, release := make(chan struct{}), make(chan struct{})
		p := newTestListenBrainz(t, nil, func(*http.Request) (*http.Response, error) {
			if calls.Add(1) == 1 {
				close(started)
			}
			<-release
			return newPluginResponse(200, lbCurrentFixture), nil
		})
		var wg sync.WaitGroup
		lookup := func(ctx context.Context) {
			defer wg.Done()
			listens, playing, unavailable, err := p.client.lookup(ctx, "music_fan")
			if err != nil || len(listens) != 1 || !playing || unavailable {
				t.Errorf("shared lookup failed: playing=%v unavailable=%v err=%v", playing, unavailable, err)
			}
		}
		wg.Add(1)
		go lookup(t.Context())
		<-started
		wg.Add(2)
		go lookup(t.Context())
		go lookup(t.Context())
		synctest.Wait()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, _, _, err := p.client.lookup(ctx, "music_fan"); !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled follower ignored cancellation: %v", err)
		}
		close(release)
		wg.Wait()
		if calls.Load() != 1 {
			t.Fatalf("overlapping requests duplicated upstream work: %d", calls.Load())
		}
	})
}

func TestListenBrainzSuccessCacheExpiresAndSeparatesProfiles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		p := newTestListenBrainz(t, nil, func(*http.Request) (*http.Response, error) {
			calls++
			return newPluginResponse(200, strings.ReplaceAll(lbCurrentFixture, "Example Song", fmt.Sprintf("Song %d", calls))), nil
		})
		first, _, _, err := p.client.lookup(t.Context(), "music_fan")
		if err != nil {
			t.Fatal(err)
		}
		first[0].Metadata.Track = "modified caller copy"
		second, _, _, err := p.client.lookup(t.Context(), "music_fan")
		if err != nil || calls != 1 || second[0].Metadata.Track != "Song 1" {
			t.Fatal("cached public metadata was mutable or not reused")
		}
		other, _, _, err := p.client.lookup(t.Context(), "another_fan")
		if err != nil || calls != 2 || other[0].Metadata.Track != "Song 2" {
			t.Fatal("different public profiles shared cached results")
		}
		time.Sleep(5 * time.Second)
		fresh, _, _, err := p.client.lookup(t.Context(), "music_fan")
		if err != nil || calls != 3 || fresh[0].Metadata.Track != "Song 3" {
			t.Fatal("expired now-playing result was served as fresh")
		}
	})
}
