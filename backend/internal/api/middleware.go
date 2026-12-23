package api

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/AFTAN18/trustflo/backend/internal/access"
)

const (
	sessionCookie = "trustflo_session"
	voterCookie   = "trustflo_voter"
	userKey       = "user"
	siteHeader    = "X-Trustflo-Site"
	maxBody       = 16 << 10
)

func fail(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}

func serverError(c *gin.Context, err error) {
	slog.Error("request failed", "method", c.Request.Method, "route", c.FullPath(), "error", err)
	fail(c, http.StatusInternalServerError, "server_error", "Something went wrong. Please try again.")
}

func logRequests(c *gin.Context) {
	start := time.Now()
	c.Next()
	slog.Info("request", "method", c.Request.Method, "route", c.FullPath(),
		"status", c.Writer.Status(), "ms", time.Since(start).Milliseconds())
}

func securityHeaders(c *gin.Context) {
	h := c.Writer.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Cache-Control", "no-store")
	c.Next()
}

func limitBody(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBody)
	c.Next()
}

// checkOrigin stops other websites from making changes with a visitor's cookies.
func (s *Server) checkOrigin(c *gin.Context) {
	safe := c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead
	origin := c.GetHeader("Origin")
	if !safe && origin != "" && !slices.Contains(s.cfg.AllowedOrigins, origin) {
		fail(c, http.StatusForbidden, "bad_origin", "This site can't make that request.")
		return
	}
	c.Next()
}

// throughSite reports whether the site's proxy sent this request.
func (s *Server) throughSite(c *gin.Context) bool {
	secret := s.cfg.SiteProxySecret
	return secret != "" && subtle.ConstantTimeCompare([]byte(c.GetHeader(siteHeader)), []byte(secret)) == 1
}

// clientIP trusts only the part of X-Forwarded-For added by our own proxies.
func (s *Server) clientIP(c *gin.Context) string {
	if hops := s.cfg.ProxyHops; hops > 0 {
		if s.throughSite(c) {
			hops++
		}
		parts := strings.Split(strings.Join(c.Request.Header.Values("X-Forwarded-For"), ","), ",")
		if i := len(parts) - hops; i >= 0 {
			if ip := net.ParseIP(strings.TrimSpace(parts[i])); ip != nil {
				return ip.String()
			}
		}
	}
	host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err != nil {
		return c.Request.RemoteAddr
	}
	return host
}

func (s *Server) limit(name string, max int, window time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		ok, err := s.limiter.Allow(c, name+":"+s.clientIP(c), max, window)
		if err != nil {
			// Losing Redis shouldn't also block voting, which MongoDB can still save.
			slog.Error("rate limit unavailable", "error", err)
		} else if !ok {
			fail(c, http.StatusTooManyRequests, "too_many_requests", "Too many requests. Please wait a moment.")
			return
		}
		c.Next()
	}
}

func (s *Server) requireUser(c *gin.Context) {
	id, ok, err := s.currentUser(c)
	if err != nil {
		serverError(c, err)
		return
	}
	if !ok {
		fail(c, http.StatusUnauthorized, "login_required", "Please log in first.")
		return
	}
	c.Set(userKey, id)
	c.Next()
}

func (s *Server) currentUser(c *gin.Context) (bson.ObjectID, bool, error) {
	token, err := c.Cookie(sessionCookie)
	if err != nil || token == "" {
		return bson.ObjectID{}, false, nil
	}
	id, err := s.sessions.User(c, token)
	if errors.Is(err, access.ErrNoSession) {
		return bson.ObjectID{}, false, nil
	}
	return id, err == nil, err
}

func userID(c *gin.Context) bson.ObjectID { return c.MustGet(userKey).(bson.ObjectID) }

func (s *Server) setCookie(c *gin.Context, name, value string, maxAge time.Duration) {
	seconds := int(maxAge.Seconds())
	if value == "" {
		seconds = -1
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: seconds,
		HttpOnly: true, Secure: s.cfg.SecureCookies, SameSite: http.SameSiteLaxMode,
	})
}

// readJSON accepts exactly one JSON object with only the expected fields.
func readJSON(c *gin.Context, into any) bool {
	if c.ContentType() != "application/json" {
		fail(c, http.StatusUnsupportedMediaType, "json_required", "Send JSON.")
		return false
	}
	d := json.NewDecoder(c.Request.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(into); err != nil {
		fail(c, http.StatusBadRequest, "invalid_json", "The request isn't valid.")
		return false
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		fail(c, http.StatusBadRequest, "invalid_json", "The request isn't valid.")
		return false
	}
	return true
}
