package bot

import (
	"context"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestQueueDrainWaitsForInFlightSendAndPreservesOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started, release := make(chan struct{}), make(chan struct{})
		var releaseOnce sync.Once
		releaseSend := func() { releaseOnce.Do(func() { close(release) }) }
		defer releaseSend()
		sent := make(chan string, 2)
		q := NewQueue(1000, 1, func(o Outgoing) {
			if o.Text == "one" {
				close(started)
				<-release
			}
			sent <- o.Text
		})
		q.Enqueue(Outgoing{Text: "one"})
		q.Enqueue(Outgoing{Text: "two"})
		<-started
		drained := make(chan struct{})
		go func() {
			q.Drain(context.Background())
			close(drained)
		}()
		synctest.Wait()
		select {
		case <-drained:
			t.Fatal("Drain returned before the in-flight send finished")
		default:
		}
		releaseSend()
		<-drained
		if len(sent) != 2 || <-sent != "one" || <-sent != "two" {
			t.Fatal("drain lost or reordered accepted messages")
		}
	})
}

func TestQueueDrainCancellationWhileSendIsInFlight(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started, release := make(chan struct{}), make(chan struct{})
		sent := make(chan string, 2)
		q := NewQueue(1000, 1, func(o Outgoing) {
			if o.Text == "one" {
				close(started)
				<-release
			}
			sent <- o.Text
		})
		q.Enqueue(Outgoing{Text: "one"})
		q.Enqueue(Outgoing{Text: "two"})
		<-started
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		before := time.Now()
		q.Drain(ctx)
		if time.Since(before) != time.Second {
			close(release)
			t.Fatal("Drain did not honor cancellation while a send was blocked")
		}
		close(release)
		q.Drain(context.Background())
		if len(sent) != 2 || <-sent != "one" || <-sent != "two" {
			t.Fatal("a later drain did not finish the accepted messages in order")
		}
	})
}

func TestQueueConcurrentDrainRejectsNewWork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sent := make(chan int, 20)
		q := NewQueue(0.01, 1, func(o Outgoing) { sent <- int(o.Text[0]) })
		for i := range 20 {
			if !q.Enqueue(Outgoing{Text: string(rune(i + 65))}) {
				t.Fatal("queue rejected work before shutdown")
			}
		}
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() { q.Drain(context.Background()) })
		}
		wg.Wait()
		if q.Enqueue(Outgoing{Text: "late"}) {
			t.Fatal("queue accepted work after shutdown")
		}
		if len(sent) != 20 {
			t.Fatalf("sent %d messages, want 20", len(sent))
		}
		for i := range 20 {
			if got := <-sent; got != i+65 {
				t.Fatalf("message %d arrived out of order: %d", i, got)
			}
		}
	})
}

func TestQueueDrainDeadlineWhileAnotherDrainerIsSending(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
		q := NewQueue(0.01, 1, func(Outgoing) {
			close(started)
			<-release
		})
		q.Enqueue(Outgoing{Text: "queued"})
		go func() {
			q.Drain(context.Background())
			close(finished)
		}()
		<-started
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		before := time.Now()
		q.Drain(ctx)
		close(release)
		<-finished
		if time.Since(before) != time.Second {
			t.Fatal("Drain ignored its deadline while waiting for another drainer")
		}
	})
}
