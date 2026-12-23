package api

import (
	"log/slog"
	"math/rand/v2"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/AFTAN18/trustflo/backend/internal/access"
	"github.com/AFTAN18/trustflo/backend/internal/model"
)

const (
	demoLifetime = time.Hour
	demoAtStart  = 14
	demoLater    = 42
)

// createDemo opens a private room with a simulated crowd, so one visitor can
// see the whole idea. The simulated votes take the same path as real ones.
func (s *Server) createDemo(c *gin.Context) {
	select {
	case s.demos <- struct{}{}:
	default:
		fail(c, http.StatusServiceUnavailable, "demo_busy", "The demo is busy. Try again in a minute.")
		return
	}
	poll, problem := newPoll(pollInput{
		Question: "Have you ever stayed quiet because you thought everyone else understood?",
		Options:  []string{"Yes, I have", "No, never"},
	}, time.Now().UTC())
	if problem != "" {
		<-s.demos
		fail(c, http.StatusInternalServerError, "server_error", problem)
		return
	}
	expires := poll.CreatedAt.Add(demoLifetime)
	poll.Demo, poll.ExpiresAt = true, &expires
	if err := s.store.CreatePoll(c, poll); err != nil {
		<-s.demos
		serverError(c, err)
		return
	}
	go s.simulateCrowd(poll)
	c.JSON(http.StatusCreated, pollJSON(poll))
}

// simulateCrowd mostly answers yes while expecting few others to agree.
func (s *Server) simulateCrowd(poll model.Poll) {
	defer func() { <-s.demos }()
	for i := range demoAtStart + demoLater {
		if i >= demoAtStart {
			select {
			case <-s.ctx.Done():
				return
			case <-time.After(time.Duration(400+rand.IntN(900)) * time.Millisecond):
			}
		}
		option, guess := poll.Options[0].ID, 15+rand.IntN(30)
		if rand.IntN(100) < 21 {
			option, guess = poll.Options[1].ID, 50+rand.IntN(30)
		}
		vote, err := s.saveVote(s.ctx, poll, s.voterHash(poll.ID, access.NewToken()), option)
		if err == nil {
			err = s.saveGuess(s.ctx, &vote, &guess)
		}
		if err != nil {
			slog.Error("demo crowd stopped", "error", err)
			return
		}
	}
}
