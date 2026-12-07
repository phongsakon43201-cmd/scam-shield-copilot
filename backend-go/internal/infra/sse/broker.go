package sse

import (
	"sync"

	"scam-shield-copilot/backend-go/internal/domain"
)

// Broker manages thread-safe per-Guardian SSE subscriber channels.
type Broker struct {
	mu          sync.RWMutex
	subscribers map[string]map[chan domain.SSEAlertEvent]struct{}
}

// NewBroker constructs a new SSE Broker.
func NewBroker() *Broker {
	return &Broker{
		subscribers: make(map[string]map[chan domain.SSEAlertEvent]struct{}),
	}
}

// Subscribe registers a new buffered subscriber channel for a Guardian household
// and returns the receive-only channel along with a safe unsubscribe function.
func (b *Broker) Subscribe(guardianID string) (<-chan domain.SSEAlertEvent, func()) {
	ch := make(chan domain.SSEAlertEvent, 32)

	b.mu.Lock()
	if b.subscribers[guardianID] == nil {
		b.subscribers[guardianID] = make(map[chan domain.SSEAlertEvent]struct{})
	}
	b.subscribers[guardianID][ch] = struct{}{}
	b.mu.Unlock()

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			b.mu.Lock()
			if subs, ok := b.subscribers[guardianID]; ok {
				delete(subs, ch)
				if len(subs) == 0 {
					delete(b.subscribers, guardianID)
				}
			}
			close(ch)
			b.mu.Unlock()
		})
	}

	return ch, unsubscribe
}

// Publish fans out an alert event to all active subscribers of the owning Guardian household only.
func (b *Broker) Publish(guardianID string, event domain.SSEAlertEvent) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	subs, ok := b.subscribers[guardianID]
	if !ok {
		return
	}
	for ch := range subs {
		select {
		case ch <- event:
		default:
			// Drop if subscriber buffer is full to avoid blocking call processing.
		}
	}
}

// SubscriberCount returns the number of active SSE subscribers for a Guardian household.
func (b *Broker) SubscriberCount(guardianID string) int {
	b.mu.RLock()
	defer b.mu.RUnlock()

	return len(b.subscribers[guardianID])
}
