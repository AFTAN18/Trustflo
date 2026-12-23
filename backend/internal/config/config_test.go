package config

import (
	"slices"
	"strings"
	"testing"
)

const goodSecret = "0123456789abcdef0123456789abcdef" // 32 characters, test only

// setEnv sets every variable Load reads, so the machine's own settings can't leak in.
func setEnv(t *testing.T, changes map[string]string) {
	t.Helper()
	env := map[string]string{
		"PORT": "", "MONGODB_URI": "mongodb://localhost:27017", "MONGODB_DB": "",
		"REDIS_URL": "redis://localhost:6379/0", "VOTER_SECRET": goodSecret,
		"ALLOWED_ORIGINS": "", "SECURE_COOKIES": "", "PROXY_HOPS": "", "SITE_PROXY_SECRET": "",
		"GIT_COMMIT": "", "RENDER_GIT_COMMIT": "",
	}
	for k, v := range changes {
		env[k] = v
	}
	for k, v := range env {
		t.Setenv(k, v)
	}
}

func TestLoadDefaults(t *testing.T) {
	setEnv(t, nil)
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != "8080" || c.MongoDB != "trustflo" || !c.SecureCookies || c.ProxyHops != 0 {
		t.Errorf("unexpected defaults: port=%q db=%q secure=%v hops=%d", c.Port, c.MongoDB, c.SecureCookies, c.ProxyHops)
	}
	if !slices.Equal(c.AllowedOrigins, []string{"http://localhost:5173"}) {
		t.Errorf("origins = %q", c.AllowedOrigins)
	}
}

func TestLoadCustomValues(t *testing.T) {
	setEnv(t, map[string]string{
		"ALLOWED_ORIGINS":   " https://a.example/ , ,https://b.example",
		"SECURE_COOKIES":    "false",
		"PROXY_HOPS":        "2",
		"RENDER_GIT_COMMIT": "abc123",
	})
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(c.AllowedOrigins, []string{"https://a.example", "https://b.example"}) {
		t.Errorf("origins = %q", c.AllowedOrigins)
	}
	if c.SecureCookies || c.ProxyHops != 2 || c.Commit != "abc123" {
		t.Errorf("secure=%v hops=%d commit=%q", c.SecureCookies, c.ProxyHops, c.Commit)
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want []string // every one must appear in the error
	}{
		{"no mongo", map[string]string{"MONGODB_URI": ""}, []string{"MONGODB_URI"}},
		{"no redis", map[string]string{"REDIS_URL": ""}, []string{"REDIS_URL"}},
		{"no secret", map[string]string{"VOTER_SECRET": ""}, []string{"VOTER_SECRET"}},
		{"short secret", map[string]string{"VOTER_SECRET": goodSecret[:31]}, []string{"VOTER_SECRET"}},
		{"hops not a number", map[string]string{"PROXY_HOPS": "one"}, []string{"PROXY_HOPS"}},
		{"negative hops", map[string]string{"PROXY_HOPS": "-1"}, []string{"PROXY_HOPS"}},
		{"short site secret", map[string]string{"SITE_PROXY_SECRET": "x"}, []string{"SITE_PROXY_SECRET"}},
		{
			"all problems reported together",
			map[string]string{"MONGODB_URI": "", "REDIS_URL": "", "VOTER_SECRET": "x", "PROXY_HOPS": "x"},
			[]string{"MONGODB_URI", "REDIS_URL", "VOTER_SECRET", "PROXY_HOPS"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setEnv(t, tt.env)
			_, err := Load()
			if err == nil {
				t.Fatal("expected an error")
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %s", err, want)
				}
			}
		})
	}
}
