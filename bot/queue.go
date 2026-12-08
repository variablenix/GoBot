package bot

import (
	"context"
	"math"
	"sync"
	"time"
)

type Outgoing struct{ Target, Text string }
type Queue struct {
	ch       chan Outgoing
	interval time.Duration
	burst    int
	send     func(Outgoing)
	done     chan struct{}
	stopped  chan struct{}
	drain    chan struct{}
	stateMu  sync.RWMutex
	once     sync.Once
}

func NewQueue(rate float64, burst int, send func(Outgoing)) *Queue {
	if rate <= 0 || math.IsNaN(rate) {
		rate = 1
	}
	if math.IsInf(rate, 1) || rate > 1000 {
		rate = 1000
	}
	if burst < 1 {
		burst = 1
	}
	interval := time.Duration(float64(time.Second) / rate)
	if interval < time.Nanosecond {
		interval = time.Nanosecond
	}
	q := &Queue{ch: make(chan Outgoing, burst*20), interval: interval, burst: burst, send: send,
		done: make(chan struct{}), stopped: make(chan struct{}), drain: make(chan struct{}, 1)}
	go q.loop()
	return q
}
func (q *Queue) Enqueue(o Outgoing) bool {
	q.stateMu.RLock()
	defer q.stateMu.RUnlock()
	select {
	case <-q.done:
		return false
	default:
	}
	select {
	case q.ch <- o:
		return true
	default:
		return false
	}
}

// Depth reports the number of messages currently waiting to be sent.
func (q *Queue) Depth() int { return len(q.ch) }

// Capacity reports the maximum number of queued outbound messages.
func (q *Queue) Capacity() int { return cap(q.ch) }

func (q *Queue) loop() {
	defer close(q.stopped)
	ticker := time.NewTicker(q.interval)
	defer ticker.Stop()
	tokens := q.burst
	for {
		select {
		case <-q.done:
			return
		case <-ticker.C:
			if tokens < q.burst {
				tokens++
			}
			if tokens > 0 {
				select {
				case o := <-q.ch:
					q.send(o)
					tokens--
				default:
				}
			}
		}
	}
}

// Drain stops accepting new messages, waits for the worker, and flushes pending
// messages in order. If ctx expires, a later call can finish the remaining work.
func (q *Queue) Drain(ctx context.Context) {
	q.once.Do(func() {
		q.stateMu.Lock()
		close(q.done)
		q.stateMu.Unlock()
	})
	// The worker may already have dequeued a message and be inside send.
	// Wait for it before flushing, so Drain cannot return early or reorder
	// queued messages ahead of that in-flight send.
	select {
	case <-q.stopped:
	case <-ctx.Done():
		return
	}
	// Multiple drain callers must not execute send concurrently. A channel
	// lock lets a caller's deadline also bound the wait for another drainer.
	select {
	case q.drain <- struct{}{}:
		defer func() { <-q.drain }()
	case <-ctx.Done():
		return
	}
	for {
		if ctx.Err() != nil {
			return
		}
		select {
		case o := <-q.ch:
			q.send(o)
		case <-ctx.Done():
			return
		default:
			return
		}
	}
}
