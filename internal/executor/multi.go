package executor

import (
	"context"
	"fmt"
	"sync"
)

// Sender defines the interface for sending a bundle to a builder.
type Sender interface {
	// Name returns a short name for logging/diagnostics (e.g., "puissant", "blockrazor").
	Name() string
	SendBundle(ctx context.Context, txs []string, opts ...Option) (string, error)
}

// MultiSender sends a bundle to multiple builders concurrently and returns
// the first successful result. If all fail, returns a combined error.
type MultiSender struct {
	senders []Sender
}

// Name implements Sender.
func (m *MultiSender) Name() string { return "multi" }

// Underlying returns a copy of the underlying senders.
func (m *MultiSender) Underlying() []Sender {
	if m == nil {
		return nil
	}
	out := make([]Sender, len(m.senders))
	copy(out, m.senders)
	return out
}

// NewMultiSender constructs a MultiSender from one or more senders.
func NewMultiSender(senders ...Sender) *MultiSender {
	// Defensive copy
	ss := make([]Sender, 0, len(senders))
	for _, s := range senders {
		if s != nil {
			ss = append(ss, s)
		}
	}
	return &MultiSender{senders: ss}
}

// SendBundle submits to all configured builders in parallel.
func (m *MultiSender) SendBundle(ctx context.Context, txs []string, opts ...Option) (string, error) {
	if len(m.senders) == 0 {
		return "", fmt.Errorf("no builders configured")
	}

	ctx2, cancel := context.WithCancel(ctx)
	defer cancel()

	type res struct {
		name string
		hash string
		err  error
	}

	resCh := make(chan res, len(m.senders))
	var wg sync.WaitGroup
	for _, s := range m.senders {
		wg.Add(1)
		go func(s Sender) {
			defer wg.Done()
			h, err := s.SendBundle(ctx2, txs, opts...)
			resCh <- res{name: s.Name(), hash: h, err: err}
		}(s)
	}

	var aggErr error
	for i := 0; i < len(m.senders); i++ {
		r := <-resCh
		if r.err == nil && r.hash != "" {
			cancel()
			return r.hash, nil
		}
		if r.err != nil {
			if aggErr == nil {
				aggErr = fmt.Errorf("[%s] %w", r.name, r.err)
			} else {
				aggErr = fmt.Errorf("%v; [%s] %w", aggErr, r.name, r.err)
			}
		}
	}

	wg.Wait()
	if aggErr == nil {
		aggErr = fmt.Errorf("bundle submission failed without explicit error")
	}
	return "", aggErr
}
