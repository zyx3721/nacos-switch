package service

import "sync"

// Event 是 SSE 推送的事件。
type Event struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

// EventHub 维护批次进度订阅者。
type EventHub struct {
	mu   sync.RWMutex
	subs map[int64]map[chan Event]struct{}
}

// NewEventHub 创建事件中心。
func NewEventHub() *EventHub {
	return &EventHub{subs: make(map[int64]map[chan Event]struct{})}
}

// Subscribe 订阅指定批次，返回事件通道与取消函数。
func (h *EventHub) Subscribe(operationID int64) (<-chan Event, func()) {
	channel := make(chan Event, 256)
	h.mu.Lock()
	if h.subs[operationID] == nil {
		h.subs[operationID] = make(map[chan Event]struct{})
	}
	h.subs[operationID][channel] = struct{}{}
	h.mu.Unlock()

	cancel := func() {
		h.mu.Lock()
		if subscribers := h.subs[operationID]; subscribers != nil {
			if _, ok := subscribers[channel]; ok {
				delete(subscribers, channel)
				close(channel)
			}
			if len(subscribers) == 0 {
				delete(h.subs, operationID)
			}
		}
		h.mu.Unlock()
	}
	return channel, cancel
}

// Publish 向批次订阅者广播事件；慢消费者丢弃事件。
func (h *EventHub) Publish(operationID int64, event Event) {
	h.mu.RLock()
	subscribers := h.subs[operationID]
	h.mu.RUnlock()
	for channel := range subscribers {
		select {
		case channel <- event:
		default:
		}
	}
}
