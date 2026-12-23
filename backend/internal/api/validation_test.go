package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/AFTAN18/trustflo/backend/internal/config"
)

func TestCleanText(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"trims", "  hello  ", "hello"},
		{"collapses spaces", "a    b", "a b"},
		{"newlines and tabs become spaces", "a\n\tb\r\nc", "a b c"},
		{"drops control characters", "a\x00b\x07c\x1bd", "abcd"},
		{"drops broken UTF-8", "a\xffb", "ab"},
		{"keeps other languages", " வணக்கம்  हिन्दी ", "வணக்கம் हिन्दी"},
		{"only whitespace", " \t\n ", ""},
		{"only control characters", "\x00\x01\x02", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cleanText(tt.in); got != tt.want {
				t.Errorf("cleanText(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// choices returns n different option texts.
func choices(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "option " + string(rune('A'+i))
	}
	return out
}

func TestNewPoll(t *testing.T) {
	now := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { v := now.Add(d); return &v }
	month := 30 * 24 * time.Hour
	two := []string{"Yes", "No"}

	tests := []struct {
		name     string
		question string
		options  []string
		closesAt *time.Time
		ok       bool
	}{
		{"simple", "Lunch?", two, nil, true},
		{"empty question", "", two, nil, false},
		{"blank question", "  \n\t ", two, nil, false},
		{"control-only question", "\x00\x01", two, nil, false},
		{"200 characters", strings.Repeat("q", 200), two, nil, true},
		{"201 characters", strings.Repeat("q", 201), two, nil, false},
		{"200 multi-byte characters", strings.Repeat("é", 200), two, nil, true},
		{"201 multi-byte characters", strings.Repeat("é", 201), two, nil, false},
		{"padding is trimmed before counting", "  " + strings.Repeat("q", 200) + "  ", two, nil, true},
		{"no options", "Q?", nil, nil, false},
		{"one option", "Q?", choices(1), nil, false},
		{"two options", "Q?", choices(2), nil, true},
		{"six options", "Q?", choices(6), nil, true},
		{"seven options", "Q?", choices(7), nil, false},
		{"blank option", "Q?", []string{"Yes", "   "}, nil, false},
		{"80 emoji option", "Q?", []string{strings.Repeat("🙂", 80), "No"}, nil, true},
		{"81 emoji option", "Q?", []string{strings.Repeat("🙂", 81), "No"}, nil, false},
		{"same option twice", "Q?", []string{"Yes", "Yes"}, nil, false},
		{"duplicate ignoring case", "Q?", []string{"Yes", "YES"}, nil, false},
		{"duplicate ignoring case, non-English", "Q?", []string{"Café", "CAFÉ"}, nil, false},
		{"duplicate after trimming", "Q?", []string{"New  York", " new york "}, nil, false},
		{"duplicate after dropping control characters", "Q?", []string{"Yes", "Y\x00es"}, nil, false},
		{"closes too soon", "Q?", two, at(time.Minute - time.Second), false},
		{"closes in the past", "Q?", two, at(-time.Hour), false},
		{"closes in exactly 1 minute", "Q?", two, at(time.Minute), true},
		{"closes in exactly 30 days", "Q?", two, at(month), true},
		{"closes after 30 days", "Q?", two, at(month + time.Second), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			poll, problem := newPoll(pollInput{Question: tt.question, Options: tt.options, ClosesAt: tt.closesAt}, now)
			if tt.ok != (problem == "") {
				t.Fatalf("ok = %v, problem = %q", tt.ok, problem)
			}
			if !tt.ok {
				return
			}
			if len(poll.Slug) != 12 || len(poll.Options) != len(tt.options) {
				t.Errorf("slug %q, %d options", poll.Slug, len(poll.Options))
			}
			seen := map[string]bool{}
			for _, o := range poll.Options {
				if o.ID == "" || seen[o.ID] {
					t.Errorf("option id %q is empty or repeated", o.ID)
				}
				seen[o.ID] = true
			}
		})
	}
}

func TestClientIP(t *testing.T) {
	const proxy = "10.0.0.9:5000"
	tests := []struct {
		name   string
		hops   int
		remote string
		xff    []string // one entry per X-Forwarded-For header
		want   string
	}{
		{"no proxy ignores header", 0, proxy, []string{"1.2.3.4"}, "10.0.0.9"},
		{"one proxy", 1, proxy, []string{"1.2.3.4"}, "1.2.3.4"},
		{"spoofed entry before the real one", 1, proxy, []string{"6.6.6.6, 1.2.3.4"}, "1.2.3.4"},
		{"spoofed separate header", 1, proxy, []string{"6.6.6.6", "1.2.3.4"}, "1.2.3.4"},
		{"two proxies", 2, proxy, []string{"6.6.6.6, 1.2.3.4, 10.0.0.1"}, "1.2.3.4"},
		{"fewer entries than proxies", 2, proxy, []string{"6.6.6.6"}, "10.0.0.9"},
		{"header missing", 1, proxy, nil, "10.0.0.9"},
		{"header is not an address", 1, proxy, []string{"hello"}, "10.0.0.9"},
		{"IPv6", 1, proxy, []string{"2001:db8::1"}, "2001:db8::1"},
		{"IPv6 remote", 0, "[2001:db8::2]:443", nil, "2001:db8::2"},
		{"remote without port", 0, "10.0.0.7", nil, "10.0.0.7"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
			c.Request.RemoteAddr = tt.remote
			for _, v := range tt.xff {
				c.Request.Header.Add("X-Forwarded-For", v)
			}
			s := &Server{cfg: config.Config{ProxyHops: tt.hops}}
			if got := s.clientIP(c); got != tt.want {
				t.Errorf("clientIP = %q, want %q", got, tt.want)
			}
		})
	}
}

// A zero-width space (U+200B) shows nothing on screen. It must not make a blank
// question, or two options that look exactly the same.
func TestNewPollInvisibleCharacters(t *testing.T) {
	tests := []struct {
		name, question string
		options        []string
	}{
		{"question nobody can see", "\u200b\u200b", []string{"Yes", "No"}},
		{"option nobody can see", "Q?", []string{"Yes", "\u200b"}},
		{"options that look the same", "Q?", []string{"Yes", "Yes\u200b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, problem := newPoll(pollInput{Question: tt.question, Options: tt.options}, time.Now()); problem == "" {
				t.Error("poll was accepted")
			}
		})
	}
}

// The same server is reached through the site's proxy and directly, and neither
// route may let a visitor choose the address that rate limits see.
func TestClientIPThroughSite(t *testing.T) {
	const secret = "0123456789abcdef0123456789abcdef"
	tests := []struct{ name, forwarded, header, secret, want string }{
		{"through the site", "1.1.1.1, 2.2.2.2, 3.3.3.3, 4.4.4.4", secret, secret, "1.1.1.1"},
		{"direct", "1.1.1.1, 3.3.3.3, 4.4.4.4", "", secret, "1.1.1.1"},
		{"direct with a forged address", "9.9.9.9, 1.1.1.1, 3.3.3.3, 4.4.4.4", "", secret, "1.1.1.1"},
		{"direct with a wrong secret", "9.9.9.9, 1.1.1.1, 3.3.3.3, 4.4.4.4", "guess", secret, "1.1.1.1"},
		{"no secret set", "9.9.9.9, 1.1.1.1, 3.3.3.3, 4.4.4.4", "", "", "1.1.1.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Server{cfg: config.Config{ProxyHops: 3, SiteProxySecret: tt.secret}}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("GET", "/", nil)
			c.Request.Header.Set("X-Forwarded-For", tt.forwarded)
			c.Request.Header.Set(siteHeader, tt.header)
			if got := s.clientIP(c); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}
