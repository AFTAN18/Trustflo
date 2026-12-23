package api

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/AFTAN18/trustflo/backend/internal/access"
	"github.com/AFTAN18/trustflo/backend/internal/model"
	"github.com/AFTAN18/trustflo/backend/internal/store"
)

const (
	maxQuestion = 200
	maxOption   = 80
	minOptions  = 2
	maxOptions  = 6
	maxOpenTime = 30 * 24 * time.Hour
)

type pollInput struct {
	Question string     `json:"question"`
	Options  []string   `json:"options"`
	ClosesAt *time.Time `json:"closesAt"`
}

// Emoji and several Indian scripts need these two invisible characters.
const joiners = "\u200c\u200d"

// cleanText trims, collapses spaces and drops control and invisible characters.
func cleanText(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.IsControl(r) || r == utf8.RuneError ||
			(unicode.Is(unicode.Cf, r) && !strings.ContainsRune(joiners, r)) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if strings.Trim(s, joiners+" ") == "" {
		return ""
	}
	return s
}

// newPoll checks the input and builds a poll, or returns a message for the user.
func newPoll(in pollInput, now time.Time) (model.Poll, string) {
	question := cleanText(in.Question)
	if question == "" || utf8.RuneCountInString(question) > maxQuestion {
		return model.Poll{}, fmt.Sprintf("Enter a question of up to %d characters.", maxQuestion)
	}
	if len(in.Options) < minOptions || len(in.Options) > maxOptions {
		return model.Poll{}, fmt.Sprintf("Add between %d and %d options.", minOptions, maxOptions)
	}
	seen := map[string]bool{}
	opts := make([]model.Option, 0, len(in.Options))
	for i, raw := range in.Options {
		text := cleanText(raw)
		if text == "" || utf8.RuneCountInString(text) > maxOption {
			return model.Poll{}, fmt.Sprintf("Each option needs 1 to %d characters.", maxOption)
		}
		if key := strings.ToLower(text); seen[key] {
			return model.Poll{}, "Each option must be different."
		} else {
			seen[key] = true
		}
		opts = append(opts, model.Option{ID: fmt.Sprintf("o%d", i+1), Text: text})
	}
	if in.ClosesAt != nil && (in.ClosesAt.Before(now.Add(time.Minute)) || in.ClosesAt.After(now.Add(maxOpenTime))) {
		return model.Poll{}, "Choose a closing time between 1 minute and 30 days from now."
	}
	return model.Poll{
		ID:        bson.NewObjectID(),
		Slug:      access.NewToken()[:12],
		Question:  question,
		Options:   opts,
		ClosesAt:  in.ClosesAt,
		CreatedAt: now,
	}, ""
}

func pollJSON(p model.Poll) gin.H {
	return gin.H{
		"slug": p.Slug, "question": p.Question, "options": p.Options, "demo": p.Demo,
		"closed": p.IsClosed(time.Now()), "closesAt": p.ClosesAt, "createdAt": p.CreatedAt,
	}
}

func (s *Server) createPoll(c *gin.Context) {
	var in pollInput
	if !readJSON(c, &in) {
		return
	}
	poll, problem := newPoll(in, time.Now().UTC())
	if problem != "" {
		fail(c, http.StatusBadRequest, "invalid_poll", problem)
		return
	}
	poll.OwnerID = userID(c)
	if err := s.store.CreatePoll(c, poll); err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusCreated, pollJSON(poll))
}

func (s *Server) listPolls(c *gin.Context) {
	polls, err := s.store.PollsByOwner(c, userID(c))
	if err != nil {
		serverError(c, err)
		return
	}
	out := make([]gin.H, 0, len(polls))
	for _, p := range polls {
		snap, err := s.counter.Snapshot(c, p.ID)
		if err != nil {
			serverError(c, err)
			return
		}
		item := pollJSON(p)
		item["total"] = snap.Total
		out = append(out, item)
	}
	c.JSON(http.StatusOK, gin.H{"polls": out})
}

// findPoll loads the poll named in the URL, or answers with an error.
func (s *Server) findPoll(c *gin.Context) (model.Poll, bool) {
	poll, err := s.store.PollBySlug(c, c.Param("slug"))
	if errors.Is(err, store.ErrNotFound) {
		fail(c, http.StatusNotFound, "poll_not_found", "This poll doesn't exist or was deleted.")
		return poll, false
	}
	if err != nil {
		serverError(c, err)
		return poll, false
	}
	return poll, true
}

func (s *Server) getPoll(c *gin.Context) {
	poll, ok := s.findPoll(c)
	if !ok {
		return
	}
	results, err := s.results(c, poll)
	if err != nil {
		serverError(c, err)
		return
	}
	user, loggedIn, err := s.currentUser(c)
	if err != nil {
		slog.Warn("could not read session", "error", err)
	}
	var ballot gin.H
	if token, err := c.Cookie(voterCookie); err == nil && token != "" {
		vote, err := s.store.VoteByVoter(c, poll.ID, s.voterHash(poll.ID, token))
		if err == nil {
			ballot = voteJSON(vote)
		} else if !errors.Is(err, store.ErrNotFound) {
			serverError(c, err)
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"poll": pollJSON(poll), "results": results, "vote": ballot,
		"mine": loggedIn && user == poll.OwnerID,
	})
}

func (s *Server) closePoll(c *gin.Context) {
	poll, ok := s.findPoll(c)
	if !ok {
		return
	}
	if !s.ownerAction(c, s.store.ClosePoll(c, poll.ID, userID(c))) {
		return
	}
	if err := s.counter.Announce(c, poll.ID); err != nil {
		slog.Error("announce closed poll", "error", err)
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) deletePoll(c *gin.Context) {
	poll, ok := s.findPoll(c)
	if !ok {
		return
	}
	if !s.ownerAction(c, s.store.DeletePoll(c, poll.ID, userID(c))) {
		return
	}
	if err := errors.Join(s.counter.Forget(c, poll.ID), s.counter.Announce(c, poll.ID)); err != nil {
		slog.Error("clear deleted poll", "error", err)
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) ownerAction(c *gin.Context, err error) bool {
	if errors.Is(err, store.ErrNotFound) {
		fail(c, http.StatusForbidden, "not_owner", "Only the person who made this poll can do that.")
		return false
	}
	if err != nil {
		serverError(c, err)
		return false
	}
	return true
}
