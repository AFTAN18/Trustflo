package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"time"

	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/AFTAN18/trustflo/backend/internal/live"
	"github.com/AFTAN18/trustflo/backend/internal/model"
	"github.com/AFTAN18/trustflo/backend/internal/store"
)

const (
	// Browsers send a short message every 25 seconds. It proves they're still
	// there and keeps hosts from treating the server as idle.
	idleTimeout  = 70 * time.Second
	writeTimeout = 5 * time.Second
)

// results lists every option in order, including those with no votes yet.
func (s *Server) results(ctx context.Context, poll model.Poll) (live.Snapshot, error) {
	snap, err := s.counter.Snapshot(ctx, poll.ID)
	if err != nil {
		return snap, err
	}
	counted := map[string]live.OptionResult{}
	for _, o := range snap.Options {
		counted[o.ID] = o
	}
	snap.Options = make([]live.OptionResult, len(poll.Options))
	for i, o := range poll.Options {
		snap.Options[i] = counted[o.ID]
		snap.Options[i].ID = o.ID
	}
	return snap, nil
}

// renderResults builds one live message for a poll.
func (s *Server) renderResults(ctx context.Context, pollID string) ([]byte, error) {
	id, err := bson.ObjectIDFromHex(pollID)
	if err != nil {
		return nil, err
	}
	poll, err := s.store.PollByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return json.Marshal(gin.H{"type": "deleted"})
	}
	if err != nil {
		return nil, err
	}
	results, err := s.results(ctx, poll)
	if err != nil {
		return nil, err
	}
	return json.Marshal(gin.H{"type": "results", "closed": poll.IsClosed(time.Now()), "results": results})
}

func (s *Server) liveResults(c *gin.Context) {
	poll, ok := s.findPoll(c)
	if !ok {
		return
	}
	conn, err := websocket.Accept(c.Writer, c.Request, &websocket.AcceptOptions{
		OriginPatterns: originHosts(s.cfg.AllowedOrigins),
	})
	if err != nil {
		return // Accept has already answered.
	}
	defer conn.CloseNow()
	conn.SetReadLimit(64)

	// Join before the first read, so no vote falls between the two.
	updates, leave := s.hub.Join(poll.ID.Hex())
	defer leave()

	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()
	go func() {
		defer cancel()
		for {
			readCtx, done := context.WithTimeout(ctx, idleTimeout)
			_, _, err := conn.Read(readCtx)
			done()
			if err != nil {
				return
			}
		}
	}()

	send := func(msg []byte) error {
		writeCtx, done := context.WithTimeout(ctx, writeTimeout)
		defer done()
		return conn.Write(writeCtx, websocket.MessageText, msg)
	}

	first, err := s.renderResults(ctx, poll.ID.Hex())
	if err != nil || send(first) != nil {
		return
	}
	for {
		select {
		case <-s.ctx.Done():
			_ = conn.Close(websocket.StatusGoingAway, "server restarting")
			return
		case <-ctx.Done():
			return
		case msg := <-updates:
			if send(msg) != nil {
				return
			}
		}
	}
}

func originHosts(origins []string) []string {
	hosts := make([]string, 0, len(origins))
	for _, o := range origins {
		if u, err := url.Parse(o); err == nil && u.Host != "" {
			hosts = append(hosts, u.Host)
		}
	}
	return hosts
}
