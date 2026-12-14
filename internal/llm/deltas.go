package llm

import (
	"encoding/json"
	"sync"
)

// StreamDeltas runs one local chat, handing its reader's notifications
// to onDelta on this goroutine, in order, even on a call error. The call
// owns cancellation. text extracts each piece (empty: ignore) on the
// reader, even for a nil onDelta, so it can time arrivals, not deliveries.
func StreamDeltas[M any](onDelta func(string), text func(M) string,
	call func(notify func(M)) (json.RawMessage, error)) (json.RawMessage, error) {
	var mu sync.Mutex
	ready := sync.NewCond(&mu)
	var pending []string
	var done bool
	streaming := onDelta != nil
	notify := func(m M) {
		mu.Lock()
		defer mu.Unlock()
		if done { // late notification
			return
		}
		if s := text(m); s != "" && streaming {
			pending = append(pending, s)
			if len(pending) == 1 {
				ready.Signal()
			}
		}
	}

	var raw json.RawMessage
	var err error
	go func() {
		raw, err = call(notify)
		mu.Lock()
		done = true
		ready.Signal()
		mu.Unlock()
	}()

	var batch []string
	for {
		mu.Lock()
		for !done && len(pending) == 0 {
			ready.Wait()
		}
		// Give the reader the previous batch's storage. It can keep
		// filling the queue while onDelta runs, without sharing a slice.
		batch, pending = pending, batch[:0]
		last := done
		mu.Unlock()
		for _, s := range batch {
			onDelta(s)
		}
		if last {
			return raw, err
		}
		clear(batch)
	}
}
