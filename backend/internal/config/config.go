// Package config reads and checks settings from the environment.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port           string
	MongoURI       string
	MongoDB        string
	RedisURL       string
	VoterSecret    []byte
	AllowedOrigins []string
	SecureCookies  bool
	// ProxyHops is how many trusted proxies sit in front of the server.
	// Zero means X-Forwarded-For is ignored.
	ProxyHops int
	// SiteProxySecret proves a request came through the site's own proxy, which
	// adds one more hop. Live connections skip that proxy.
	SiteProxySecret string
	// Commit identifies the running version, so a deploy can confirm it is live.
	Commit string
}

func Load() (Config, error) {
	c := Config{
		Port:          get("PORT", "8080"),
		MongoURI:      os.Getenv("MONGODB_URI"),
		MongoDB:       get("MONGODB_DB", "trustflo"),
		RedisURL:      os.Getenv("REDIS_URL"),
		VoterSecret:   []byte(os.Getenv("VOTER_SECRET")),
		SecureCookies: get("SECURE_COOKIES", "true") != "false",

		SiteProxySecret: os.Getenv("SITE_PROXY_SECRET"),
	}

	// Render sets RENDER_GIT_COMMIT by itself. Other hosts can set GIT_COMMIT.
	c.Commit = get("GIT_COMMIT", os.Getenv("RENDER_GIT_COMMIT"))

	var errs []error
	if c.MongoURI == "" {
		errs = append(errs, errors.New("MONGODB_URI is required"))
	}
	if c.RedisURL == "" {
		errs = append(errs, errors.New("REDIS_URL is required"))
	}
	if len(c.VoterSecret) < 32 {
		errs = append(errs, errors.New("VOTER_SECRET must be at least 32 characters"))
	}

	for _, o := range strings.Split(get("ALLOWED_ORIGINS", "http://localhost:5173"), ",") {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			c.AllowedOrigins = append(c.AllowedOrigins, o)
		}
	}

	hops, err := strconv.Atoi(get("PROXY_HOPS", "0"))
	if err != nil || hops < 0 {
		errs = append(errs, fmt.Errorf("PROXY_HOPS must be zero or more"))
	}
	c.ProxyHops = hops

	if c.SiteProxySecret != "" && len(c.SiteProxySecret) < 32 {
		errs = append(errs, errors.New("SITE_PROXY_SECRET must be at least 32 characters"))
	}

	return c, errors.Join(errs...)
}

func get(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
