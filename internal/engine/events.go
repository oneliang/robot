// Package engine provides the ReAct loop engine.
package engine

import (
	"sync"
	"time"
)

// EventType identifies the kind of event emitted during a ReAct loop.
type EventType string

const (
	EventStepStart EventType = "step_start"
	EventThinking  EventType = "thinking"
	EventText      EventType = "text"
	EventToolStart EventType = "tool_start"
	EventToolEnd   EventType = "tool_end"
	EventResponse  EventType = "response"
	EventError     EventType = "error"
	EventDone      EventType = "done"
	EventReview    EventType = "review" // L3: review step output
)

// Event represents something that happened during engine execution.
type Event struct {
	Type EventType
	Data any
	Step int
	Time time.Time
}

// EventBus provides simple pub/sub event delivery.
type EventBus struct {
	mu   sync.RWMutex
	subs map[EventType][]chan Event
}

// NewEventBus creates a new event bus.
func NewEventBus() *EventBus {
	return &EventBus{subs: make(map[EventType][]chan Event)}
}

// Subscribe returns a channel that receives events of the given types.
// If no types specified, subscribes to all events.
func (b *EventBus) Subscribe(types ...EventType) <-chan Event {
	ch := make(chan Event, 64)
	b.mu.Lock()
	defer b.mu.Unlock()

	if len(types) == 0 {
		types = []EventType{
			EventStepStart, EventThinking, EventText,
			EventToolStart, EventToolEnd, EventResponse,
			EventError, EventDone, EventReview,
		}
	}
	for _, t := range types {
		b.subs[t] = append(b.subs[t], ch)
	}
	return ch
}

// Unsubscribe removes a channel from all event types.
func (b *EventBus) Unsubscribe(ch <-chan Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for typ, subs := range b.subs {
		for i, sub := range subs {
			if sub == ch {
				b.subs[typ] = append(subs[:i], subs[i+1:]...)
				break
			}
		}
	}
}

// Publish sends an event to all subscribers.
func (b *EventBus) Publish(event Event) {
	if event.Time.IsZero() {
		event.Time = time.Now()
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, ch := range b.subs[event.Type] {
		select {
		case ch <- event:
		default:
			// Drop if subscriber is slow
		}
	}
}
