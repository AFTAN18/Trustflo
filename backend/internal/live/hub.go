package live

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// broadcastDelay groups a burst of votes into one update per poll.
const broadcastDelay = 100 * time.Millisecond

// Hub sends poll updates to the browsers connected to this server.
// Redis pub/sub carries each change to every server's hub.
type Hub struct {
	rdb    *redis.Client
	render func(ctx context.Context, pollID string) ([]byte, error)

	mu    sync.Mutex
	rooms map[string]*room
}

type room struct {
	clients map[chan []byte]struct{}
	pending bool
}

// NewHub takes a render function that builds the message for one poll.
func NewHub(rdb *redis.Client, render func(context.Context, string) ([]byte, error)) *Hub {
	return &Hub{rdb: rdb, render: render, rooms: map[string]*room{}}
}

// Run listens for changes until ctx ends. The Redis client reconnects by itself.
func (h *Hub) Run(ctx context.Context) {
	sub := h.rdb.Subscribe(ctx, eventsChannel)
	defer sub.Close()
	messages := sub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case m, ok := <-messages:
			if !ok {
				return
			}
			h.schedule(ctx, m.Payload)
		}
	}
}

// Join returns a channel holding only the newest update, so a slow browser
// skips old ones instead of holding everyone up.
func (h *Hub) Join(pollID string) (<-chan []byte, func()) {
	ch := make(chan []byte, 1)
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.rooms[pollID]
	if r == nil {
		r = &room{clients: map[chan []byte]struct{}{}}
		h.rooms[pollID] = r
	}
	r.clients[ch] = struct{}{}

	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(r.clients, ch)
		if len(r.clients) == 0 && h.rooms[pollID] == r {
			delete(h.rooms, pollID)
		}
	}
}

func (h *Hub) schedule(ctx context.Context, pollID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.rooms[pollID]
	if r == nil || r.pending {
		return
	}
	r.pending = true
	time.AfterFunc(broadcastDelay, func() { h.broadcast(ctx, pollID, r) })
}

func (h *Hub) broadcast(ctx context.Context, pollID string, r *room) {
	// Clear pending first, so a vote during rendering schedules another update.
	h.mu.Lock()
	r.pending = false
	h.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	msg, err := h.render(ctx, pollID)
	if err != nil {
		slog.Error("render live update", "poll", pollID, "error", err)
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range r.clients {
		select {
		case <-ch:
		default:
		}
		ch <- msg
	}
}
