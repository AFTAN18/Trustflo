// Package api is the HTTP and WebSocket interface.
package api

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/AFTAN18/trustflo/backend/internal/access"
	"github.com/AFTAN18/trustflo/backend/internal/config"
	"github.com/AFTAN18/trustflo/backend/internal/live"
	"github.com/AFTAN18/trustflo/backend/internal/model"
)

// Store is the permanent storage the API needs.
type Store interface {
	live.VoteSource
	Ping(ctx context.Context) error
	CreateUser(ctx context.Context, u model.User) error
	UserByEmail(ctx context.Context, email string) (model.User, error)
	UserByID(ctx context.Context, id bson.ObjectID) (model.User, error)
	CreatePoll(ctx context.Context, p model.Poll) error
	PollByID(ctx context.Context, id bson.ObjectID) (model.Poll, error)
	PollBySlug(ctx context.Context, slug string) (model.Poll, error)
	PollsByOwner(ctx context.Context, owner bson.ObjectID) ([]model.Poll, error)
	ClosePoll(ctx context.Context, id, owner bson.ObjectID) error
	DeletePoll(ctx context.Context, id, owner bson.ObjectID) error
	CreateVote(ctx context.Context, v model.Vote) error
	VoteByVoter(ctx context.Context, poll bson.ObjectID, voterHash string) (model.Vote, error)
	FinishVote(ctx context.Context, id bson.ObjectID, guess *int) error
}

type Server struct {
	ctx      context.Context // ends when the server shuts down
	cfg      config.Config
	store    Store
	counter  *live.Counter
	hub      *live.Hub
	sessions *access.Sessions
	limiter  *access.Limiter
	demos    chan struct{} // limits how many demo crowds run at once
}

func New(ctx context.Context, cfg config.Config, store Store, rdb *redis.Client) *Server {
	s := &Server{
		ctx:      ctx,
		cfg:      cfg,
		store:    store,
		counter:  live.NewCounter(rdb, store),
		sessions: access.NewSessions(rdb),
		limiter:  access.NewLimiter(rdb),
		demos:    make(chan struct{}, 10),
	}
	s.hub = live.NewHub(rdb, s.renderResults)
	return s
}

// Run delivers live updates until the server shuts down.
func (s *Server) Run() { s.hub.Run(s.ctx) }

func (s *Server) Counter() *live.Counter { return s.counter }

func (s *Server) Handler() http.Handler {
	r := gin.New()
	r.Use(gin.Recovery(), logRequests, securityHeaders)

	r.GET("/healthz", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
	r.GET("/readyz", s.ready)

	g := r.Group("/api", s.checkOrigin, limitBody)
	g.POST("/auth/signup", s.limit("signup", 10, time.Hour), s.signup)
	g.POST("/auth/login", s.limit("login", 20, 15*time.Minute), s.login)
	g.POST("/auth/logout", s.logout)
	g.GET("/auth/me", s.requireUser, s.me)

	g.GET("/polls", s.requireUser, s.listPolls)
	g.POST("/polls", s.requireUser, s.limit("create", 60, time.Hour), s.createPoll)
	g.POST("/polls/:slug/close", s.requireUser, s.closePoll)
	g.DELETE("/polls/:slug", s.requireUser, s.deletePoll)

	g.GET("/polls/:slug", s.getPoll)
	g.GET("/polls/:slug/live", s.limit("live", 300, time.Minute), s.liveResults)
	// Generous, because a whole classroom can share one address.
	g.POST("/polls/:slug/vote", s.limit("vote", 300, time.Minute), s.vote)
	g.POST("/polls/:slug/guess", s.limit("vote", 300, time.Minute), s.guess)

	g.POST("/demo", s.limit("demo", 10, time.Hour), s.createDemo)

	r.NoRoute(func(c *gin.Context) { fail(c, http.StatusNotFound, "not_found", "Nothing here.") })
	return r
}

func (s *Server) ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c, 3*time.Second)
	defer cancel()
	checks := gin.H{"mongodb": "ok", "redis": "ok", "commit": s.cfg.Commit}
	status := http.StatusOK
	if s.store.Ping(ctx) != nil {
		checks["mongodb"], status = "down", http.StatusServiceUnavailable
	}
	if s.counter.Ping(ctx) != nil {
		checks["redis"], status = "down", http.StatusServiceUnavailable
	}
	c.JSON(status, checks)
}
