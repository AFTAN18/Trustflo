package api

import (
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/bcrypt"

	"github.com/AFTAN18/trustflo/backend/internal/access"
	"github.com/AFTAN18/trustflo/backend/internal/model"
	"github.com/AFTAN18/trustflo/backend/internal/store"
)

// unknownUserHash is compared when an email isn't registered, so both cases
// take about the same time and don't reveal who has an account.
var unknownUserHash, _ = bcrypt.GenerateFromPassword([]byte("no such user"), bcrypt.DefaultCost)

func userJSON(u model.User) gin.H { return gin.H{"name": u.Name, "email": u.Email} }

func cleanEmail(raw string) (string, bool) {
	email := strings.ToLower(strings.TrimSpace(raw))
	a, err := mail.ParseAddress(email)
	return email, err == nil && a.Address == email && len(email) <= 254
}

func (s *Server) signup(c *gin.Context) {
	var in struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !readJSON(c, &in) {
		return
	}
	name := cleanText(in.Name)
	email, validEmail := cleanEmail(in.Email)
	switch {
	case name == "" || utf8.RuneCountInString(name) > 60:
		fail(c, http.StatusBadRequest, "invalid_name", "Enter a name of up to 60 characters.")
		return
	case !validEmail:
		fail(c, http.StatusBadRequest, "invalid_email", "Enter a valid email address.")
		return
	// bcrypt reads at most 72 bytes.
	case utf8.RuneCountInString(in.Password) < 8 || len(in.Password) > 72:
		fail(c, http.StatusBadRequest, "invalid_password", "Use a password of 8 to 72 characters.")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		serverError(c, err)
		return
	}
	user := model.User{
		ID: bson.NewObjectID(), Name: name, Email: email, PasswordHash: hash, CreatedAt: time.Now().UTC(),
	}
	if err := s.store.CreateUser(c, user); errors.Is(err, store.ErrDuplicate) {
		fail(c, http.StatusConflict, "email_taken", "That email already has an account. Try logging in.")
		return
	} else if err != nil {
		serverError(c, err)
		return
	}
	s.startSession(c, user, http.StatusCreated)
}

func (s *Server) login(c *gin.Context) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !readJSON(c, &in) {
		return
	}
	email, _ := cleanEmail(in.Email)
	user, err := s.store.UserByEmail(c, email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		serverError(c, err)
		return
	}
	hash := user.PasswordHash
	if err != nil {
		hash = unknownUserHash
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(in.Password)) != nil || err != nil {
		fail(c, http.StatusUnauthorized, "wrong_login", "The email or password is wrong.")
		return
	}
	s.startSession(c, user, http.StatusOK)
}

func (s *Server) startSession(c *gin.Context, user model.User, status int) {
	token, err := s.sessions.Create(c, user.ID)
	if err != nil {
		serverError(c, err)
		return
	}
	s.setCookie(c, sessionCookie, token, access.SessionTTL)
	c.JSON(status, userJSON(user))
}

func (s *Server) logout(c *gin.Context) {
	if token, err := c.Cookie(sessionCookie); err == nil && token != "" {
		if err := s.sessions.Delete(c, token); err != nil {
			serverError(c, err)
			return
		}
	}
	s.setCookie(c, sessionCookie, "", 0)
	c.Status(http.StatusNoContent)
}

// me answers with null for a visitor, since not being logged in isn't an error.
func (s *Server) me(c *gin.Context) {
	id, ok, err := s.currentUser(c)
	if err != nil {
		serverError(c, err)
		return
	}
	if !ok {
		c.JSON(http.StatusOK, gin.H{"user": nil})
		return
	}
	user, err := s.store.UserByID(c, id)
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusOK, gin.H{"user": nil})
		return
	}
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": userJSON(user)})
}
