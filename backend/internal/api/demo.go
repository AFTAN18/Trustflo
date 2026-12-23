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

// demoAnswer is one option and how the simulated crowd treats it: how often it
// is chosen out of 100, and the range its voters guess.
type demoAnswer struct {
	text               string
	share              int
	minGuess, maxGuess int
}

type demoRoom struct {
	question string
	answers  []demoAnswer
}

// demoRooms each show a different kind of gap between votes and guesses.
var demoRooms = map[string]demoRoom{
	// Most people agree, and expect to be alone.
	"quiet": {"Have you ever stayed quiet because you thought everyone else understood?", []demoAnswer{
		{"Yes, I have", 79, 15, 44},
		{"No, never", 21, 50, 79},
	}},
	// A minority expects to be the majority.
	"phone": {"Could you go a whole day without your phone?", []demoAnswer{
		{"Yes, easily", 27, 55, 80},
		{"No chance", 73, 45, 70},
	}},
	// No majority at all.
	"learn": {"How do you learn something new best?", []demoAnswer{
		{"Building something", 38, 20, 45},
		{"Watching a video", 30, 45, 70},
		{"Reading about it", 12, 10, 35},
		{"Asking someone", 20, 10, 35},
	}},
}

// pick chooses an answer for one simulated voter, and that voter's guess.
func (r demoRoom) pick() (answer, guess int) {
	roll := rand.IntN(100)
	for i, a := range r.answers {
		if roll < a.share || i == len(r.answers)-1 {
			return i, a.minGuess + rand.IntN(a.maxGuess-a.minGuess+1)
		}
		roll -= a.share
	}
	return 0, 0
}

// createDemo opens a private room with a simulated crowd, so one visitor can
// see the whole idea. The simulated votes take the same path as real ones.
func (s *Server) createDemo(c *gin.Context) {
	room, ok := demoRooms[c.DefaultQuery("room", "quiet")]
	if !ok {
		fail(c, http.StatusBadRequest, "invalid_room", "That demo room doesn't exist.")
		return
	}
	options := make([]string, len(room.answers))
	for i, a := range room.answers {
		options[i] = a.text
	}
	select {
	case s.demos <- struct{}{}:
	default:
		fail(c, http.StatusServiceUnavailable, "demo_busy", "The demo is busy. Try again in a minute.")
		return
	}
	poll, problem := newPoll(pollInput{
		Question: room.question,
		Options:  options,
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
	go s.simulateCrowd(poll, room)
	c.JSON(http.StatusCreated, pollJSON(poll))
}

// simulateCrowd fills the room through the same code as real votes.
func (s *Server) simulateCrowd(poll model.Poll, room demoRoom) {
	defer func() { <-s.demos }()
	for i := range demoAtStart + demoLater {
		if i >= demoAtStart {
			select {
			case <-s.ctx.Done():
				return
			case <-time.After(time.Duration(400+rand.IntN(900)) * time.Millisecond):
			}
		}
		answer, guess := room.pick()
		vote, err := s.saveVote(s.ctx, poll, s.voterHash(poll.ID, access.NewToken()), poll.Options[answer].ID)
		if err == nil {
			err = s.saveGuess(s.ctx, &vote, &guess)
		}
		if err != nil {
			slog.Error("demo crowd stopped", "error", err)
			return
		}
	}
}
