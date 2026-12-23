package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

type liveMessage struct {
	Type    string
	Closed  bool
	Results results
}

type socket struct {
	t        *testing.T
	messages chan liveMessage
}

func dial(b *browser, path, origin string) (*websocket.Conn, *http.Response, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	url := "ws" + strings.TrimPrefix(b.app.http.URL, "http") + path
	return websocket.Dial(ctx, url, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": {origin}, "X-Forwarded-For": {b.ip}},
	})
}

// watch opens the live connection and collects its messages.
func (b *browser) watch(p pollInfo) *socket {
	b.app.t.Helper()
	conn, _, err := dial(b, pollPath(p, "/live"), testOrigin)
	if err != nil {
		b.app.t.Fatalf("dial: %v", err)
	}
	b.app.t.Cleanup(func() { _ = conn.CloseNow() })
	s := &socket{t: b.app.t, messages: make(chan liveMessage, 64)}
	go func() {
		defer close(s.messages)
		for {
			_, data, err := conn.Read(context.Background())
			if err != nil {
				return
			}
			var msg liveMessage
			if json.Unmarshal(data, &msg) != nil {
				return
			}
			s.messages <- msg
		}
	}()
	return s
}

// until reads messages until one matches.
func (s *socket) until(what string, match func(liveMessage) bool) liveMessage {
	s.t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case msg, open := <-s.messages:
			if !open {
				s.t.Fatalf("connection closed while waiting for %s", what)
			}
			if match(msg) {
				return msg
			}
		case <-timeout:
			s.t.Fatalf("no %s within 5 seconds", what)
		}
	}
}

func (s *socket) first() liveMessage {
	s.t.Helper()
	return s.until("first snapshot", func(liveMessage) bool { return true })
}

func total(n int) func(liveMessage) bool {
	return func(msg liveMessage) bool { return msg.Type == "results" && msg.Results.Total == n }
}

func TestLiveSnapshotAndUpdates(t *testing.T) {
	app := newApp(t)
	p := app.user().poll()
	ws := app.browser().watch(p)

	first := ws.first()
	if first.Type != "results" || first.Closed || first.Results.Total != 0 || len(first.Results.Options) != 2 {
		t.Fatalf("first message = %+v", first)
	}
	voter := app.browser()
	voter.vote(p, "o2")
	update := ws.until("update after vote", total(1))
	if update.Results.Options[1].Votes != 1 || update.Results.Version <= first.Results.Version {
		t.Errorf("update = %+v", update)
	}
	voter.guess(p, 30)
	ws.until("update after guess", func(msg liveMessage) bool { return msg.Results.Options[1].Guesses == 1 })
}

func TestLiveUpdateWhenTotalsWereJustDeleted(t *testing.T) {
	app := newApp(t)
	p := app.user().poll()
	app.browser().vote(p, "o1")
	ws := app.browser().watch(p)
	first := ws.first()
	if first.Results.Total != 1 {
		t.Fatalf("first total = %d", first.Results.Total)
	}

	app.dropCounts(p)
	app.browser().vote(p, "o1")
	update := ws.until("update after the rebuild", total(2))
	if update.Results.Version <= first.Results.Version {
		t.Errorf("version %d is not newer than %d, so browsers would ignore it", update.Results.Version, first.Results.Version)
	}
}

func TestLiveAnnouncesCloseAndDelete(t *testing.T) {
	app := newApp(t)
	owner := app.user()
	p := owner.poll()
	ws := app.browser().watch(p)
	ws.first()

	owner.must(204, "POST", pollPath(p, "/close"), nil)
	ws.until("closed message", func(msg liveMessage) bool { return msg.Type == "results" && msg.Closed })
	owner.must(204, "DELETE", pollPath(p, ""), nil)
	ws.until("deleted message", func(msg liveMessage) bool { return msg.Type == "deleted" })
}

func TestLiveRefusals(t *testing.T) {
	app := newApp(t)
	p := app.user().poll()
	tests := []struct {
		name, path, origin string
		status             int
	}{
		{"other site", pollPath(p, "/live"), "http://evil.test", 403},
		{"unknown poll", "/api/polls/nothing-here/live", testOrigin, 404},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn, res, err := dial(app.browser(), tt.path, tt.origin)
			if err == nil {
				_ = conn.CloseNow()
				t.Fatal("connection should be refused")
			}
			if res == nil || res.StatusCode != tt.status {
				t.Errorf("response = %v, want status %d", res, tt.status)
			}
		})
	}
}
