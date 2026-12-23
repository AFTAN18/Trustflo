package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/AFTAN18/trustflo/backend/internal/access"
	"github.com/AFTAN18/trustflo/backend/internal/model"
	"github.com/AFTAN18/trustflo/backend/internal/store"
)

func voteJSON(v model.Vote) gin.H {
	return gin.H{"optionId": v.OptionID, "guess": v.Guess, "done": v.Done}
}

// voterHash differs for every poll, so stored votes can't be linked across polls.
func (s *Server) voterHash(poll bson.ObjectID, token string) string {
	m := hmac.New(sha256.New, s.cfg.VoterSecret)
	m.Write(poll[:])
	m.Write([]byte(token))
	return hex.EncodeToString(m.Sum(nil))
}

func (s *Server) vote(c *gin.Context) {
	var in struct {
		OptionID string `json:"optionId"`
	}
	if !readJSON(c, &in) {
		return
	}
	poll, ok := s.findPoll(c)
	if !ok {
		return
	}
	if poll.IsClosed(time.Now()) {
		fail(c, http.StatusConflict, "poll_closed", "This poll is closed.")
		return
	}
	if !poll.HasOption(in.OptionID) {
		fail(c, http.StatusBadRequest, "invalid_option", "Choose one of the options.")
		return
	}

	token, err := c.Cookie(voterCookie)
	if err != nil || len(token) < 40 || len(token) > 60 {
		token = access.NewToken()
		s.setCookie(c, voterCookie, token, 365*24*time.Hour)
	}

	vote, err := s.saveVote(c, poll, s.voterHash(poll.ID, token), in.OptionID)
	if errors.Is(err, store.ErrDuplicate) {
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{
			"error": gin.H{"code": "already_voted", "message": "You've already voted in this poll."},
			"vote":  voteJSON(vote),
		})
		return
	}
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusCreated, voteJSON(vote))
}

// saveVote stores the vote permanently, then counts it. For a repeat vote it
// returns the original one with ErrDuplicate.
func (s *Server) saveVote(ctx context.Context, poll model.Poll, voter, option string) (model.Vote, error) {
	vote := model.Vote{
		ID: bson.NewObjectID(), PollID: poll.ID, VoterHash: voter, OptionID: option,
		CreatedAt: time.Now().UTC(), ExpiresAt: poll.ExpiresAt,
	}
	err := s.store.CreateVote(ctx, vote)
	if errors.Is(err, store.ErrDuplicate) {
		original, findErr := s.store.VoteByVoter(ctx, poll.ID, voter)
		if findErr != nil {
			return vote, findErr
		}
		s.count(original, s.counter.Vote) // harmless repeat; repairs a missed count
		return original, store.ErrDuplicate
	}
	if err != nil {
		return vote, err
	}
	s.count(vote, s.counter.Vote)
	return vote, nil
}

func (s *Server) guess(c *gin.Context) {
	var in struct {
		// Percent is null when the voter skips.
		Percent *int `json:"percent"`
	}
	if !readJSON(c, &in) {
		return
	}
	if in.Percent != nil && (*in.Percent < 0 || *in.Percent > 100) {
		fail(c, http.StatusBadRequest, "invalid_guess", "Guess a number from 0 to 100.")
		return
	}
	poll, ok := s.findPoll(c)
	if !ok {
		return
	}
	if poll.IsClosed(time.Now()) {
		fail(c, http.StatusConflict, "poll_closed", "This poll is closed.")
		return
	}
	token, err := c.Cookie(voterCookie)
	if err != nil {
		fail(c, http.StatusConflict, "vote_first", "Vote before you guess.")
		return
	}
	vote, err := s.store.VoteByVoter(c, poll.ID, s.voterHash(poll.ID, token))
	if errors.Is(err, store.ErrNotFound) {
		fail(c, http.StatusConflict, "vote_first", "Vote before you guess.")
		return
	}
	if err != nil {
		serverError(c, err)
		return
	}
	err = s.saveGuess(c, &vote, in.Percent)
	if errors.Is(err, store.ErrDuplicate) {
		fail(c, http.StatusConflict, "already_guessed", "You've already made your guess.")
		return
	}
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, voteJSON(vote))
}

func (s *Server) saveGuess(ctx context.Context, vote *model.Vote, percent *int) error {
	if err := s.store.FinishVote(ctx, vote.ID, percent); err != nil {
		return err
	}
	vote.Done, vote.Guess = true, percent
	s.count(*vote, s.counter.Guess)
	return nil
}

// count updates Redis. The vote is already safe in MongoDB, so a Redis problem
// is retried in the background instead of failing the voter's request.
func (s *Server) count(vote model.Vote, record func(context.Context, model.Vote) error) {
	try := func() error {
		ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
		defer cancel()
		return record(ctx, vote)
	}
	err := try()
	if err == nil {
		return
	}
	slog.Error("count vote, will retry", "error", err)
	go func() {
		for wait := time.Second; wait <= 32*time.Second; wait *= 2 {
			select {
			case <-s.ctx.Done():
				return
			case <-time.After(wait):
			}
			if try() == nil {
				return
			}
		}
		slog.Error("gave up counting vote; it will be repaired on restart", "poll", vote.PollID.Hex())
	}()
}
