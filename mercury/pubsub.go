package mercury

import (
	"strings"
	"sync"
)

// pubSub fans out control-port lines to subscribers, optionally filtered by
// prefix. Publish/Subscribe/Close are all safe to call concurrently with
// each other, including after Close (they become no-ops rather than racing
// or blocking forever).
type pubSub struct {
	in        chan string
	req       chan subscriber
	done      chan struct{}
	closeOnce *sync.Once
}

type subscriber struct {
	c        chan<- string
	quit     <-chan struct{}
	prefixes []string
}

func (s subscriber) wants(v string) bool {
	if s.prefixes == nil {
		return true
	}
	for _, prefix := range s.prefixes {
		if strings.HasPrefix(v, prefix) {
			return true
		}
	}
	return false
}

func newPubSub() pubSub {
	pb := pubSub{
		in:        make(chan string),
		req:       make(chan subscriber),
		done:      make(chan struct{}),
		closeOnce: new(sync.Once),
	}
	go func() {
		var subscribers []subscriber
		defer func() {
			for _, r := range subscribers {
				close(r.c)
			}
		}()
		for {
			select {
			case v := <-pb.in:
				for i := 0; i < len(subscribers); i++ {
					s := subscribers[i]
					// Prune already-canceled subscribers on every publish,
					// not just ones whose prefix happens to match v: a
					// subscriber only ever watching for one event (e.g.
					// "DISCONNECTED") would otherwise sit here, holding its
					// channel, until that specific event eventually
					// recurs — which may be never for a canceled call.
					select {
					case <-s.quit:
						subscribers = append(subscribers[:i], subscribers[i+1:]...)
						i--
						continue
					default:
					}
					if !s.wants(v) {
						continue
					}
					select {
					case <-s.quit:
						subscribers = append(subscribers[:i], subscribers[i+1:]...)
						i--
					case s.c <- v:
					case <-pb.done:
						return
					}
				}
			case req := <-pb.req:
				subscribers = append(subscribers, req)
			case <-pb.done:
				return
			}
		}
	}()
	return pb
}

// Close shuts the pubSub down, closing every subscriber's channel. Safe to
// call more than once, and safe to call concurrently with Publish/Subscribe.
func (pb pubSub) Close() { pb.closeOnce.Do(func() { close(pb.done) }) }

// Publish delivers v to every current subscriber that wants it. A no-op
// after Close (never blocks waiting for a dispatcher that has shut down).
func (pb pubSub) Publish(v string) {
	select {
	case pb.in <- v:
	case <-pb.done:
	}
}

// Subscribe returns a channel receiving future published lines matching any
// of the given prefixes (or all lines if no prefix is given), and a cancel
// function. After Close, the returned channel is already closed.
func (pb pubSub) Subscribe(prefix ...string) (<-chan string, func()) {
	c := make(chan string, 1)
	q := make(chan struct{}, 1)
	select {
	case pb.req <- subscriber{c, q, prefix}:
	case <-pb.done:
		close(c)
	}
	return c, func() {
		select {
		case q <- struct{}{}:
		default:
		}
	}
}
