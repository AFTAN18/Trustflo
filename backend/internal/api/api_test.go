package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestSignupLoginLogoutMe(t *testing.T) {
	app := newApp(t)
	b := app.browser()
	email := newEmail()

	b.mustBeLoggedOut()
	r := b.must(201, "POST", "/api/auth/signup", m{"name": "  Asha  K ", "email": " " + strings.ToUpper(email), "password": testPassword})
	got := decode[map[string]string](t, r)
	if got["name"] != "Asha K" || got["email"] != email || len(got) != 2 {
		t.Errorf("signup returned %v", got)
	}
	b.mustBeLoggedIn()

	old := b.cookie(sessionCookie)
	b.must(204, "POST", "/api/auth/logout", nil)
	b.mustBeLoggedOut()

	// The old token must be dead on the server, not just removed from the browser.
	thief := app.browser()
	thief.setCookie(sessionCookie, old)
	thief.mustBeLoggedOut()

	b.must(200, "POST", "/api/auth/login", m{"email": strings.ToUpper(email), "password": testPassword})
	b.mustBeLoggedIn()
}

func TestWrongLoginAndDuplicateEmail(t *testing.T) {
	app := newApp(t)
	b := app.browser()
	email := newEmail()
	b.must(201, "POST", "/api/auth/signup", m{"name": "A", "email": email, "password": testPassword})

	tests := []struct{ name, email, password string }{
		{"wrong password", email, "not-the-password"},
		{"empty password", email, ""},
		{"unknown email", newEmail(), testPassword},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := app.browser().must(401, "POST", "/api/auth/login", m{"email": tt.email, "password": tt.password})
			if r.code() != "wrong_login" {
				t.Errorf("code = %q", r.code())
			}
		})
	}

	r := app.browser().must(409, "POST", "/api/auth/signup", m{"name": "B", "email": strings.ToUpper(email), "password": testPassword})
	if r.code() != "email_taken" {
		t.Errorf("code = %q", r.code())
	}
}

func TestBadSignupRequests(t *testing.T) {
	app := newApp(t)
	good := `"name":"A","email":"a@example.test","password":"long-enough-1"`
	tests := []struct {
		name, body, contentType string
		status                  int
		code                    string
	}{
		{"not JSON", `hello`, "", 400, "invalid_json"},
		{"empty body", ``, "application/json", 400, "invalid_json"},
		{"cut off", `{"name":"A"`, "", 400, "invalid_json"},
		{"array", `[1,2]`, "", 400, "invalid_json"},
		{"wrong type", `{"name":5}`, "", 400, "invalid_json"},
		{"unknown field", `{` + good + `,"admin":true}`, "", 400, "invalid_json"},
		{"two objects", `{` + good + `}{}`, "", 400, "invalid_json"},
		{"trailing text", `{` + good + `} x`, "", 400, "invalid_json"},
		{"too large", `{"name":"` + strings.Repeat("a", maxBody) + `"}`, "", 400, "invalid_json"},
		{"form content type", `{` + good + `}`, "text/plain", 415, "json_required"},
		{"blank name", `{"name":"  ","email":"a@example.test","password":"long-enough-1"}`, "", 400, "invalid_name"},
		{"long name", `{"name":"` + strings.Repeat("a", 61) + `","email":"a@example.test","password":"long-enough-1"}`, "", 400, "invalid_name"},
		{"bad email", `{"name":"A","email":"nope","password":"long-enough-1"}`, "", 400, "invalid_email"},
		{"email with display name", `{"name":"A","email":"A <a@example.test>","password":"long-enough-1"}`, "", 400, "invalid_email"},
		{"short password", `{"name":"A","email":"a@example.test","password":"1234567"}`, "", 400, "invalid_password"},
		{"password over 72 bytes", `{"name":"A","email":"a@example.test","password":"` + strings.Repeat("é", 37) + `"}`, "", 400, "invalid_password"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			headers := map[string]string{"Content-Type": "application/json"}
			if tt.contentType != "" {
				headers["Content-Type"] = tt.contentType
			}
			// A new browser each time, so the signup rate limit isn't reached.
			r, err := app.browser().send("POST", "/api/auth/signup", tt.body, headers)
			if err != nil {
				t.Fatal(err)
			}
			if r.status != tt.status || r.code() != tt.code {
				t.Errorf("got %d %q, want %d %q", r.status, r.code(), tt.status, tt.code)
			}
		})
	}
}

func TestOriginCheck(t *testing.T) {
	app := newApp(t)
	b := app.user()
	p := b.poll()

	tests := []struct {
		name, method, path, body, origin string
		status                           int
	}{
		{"other site cannot vote", "POST", pollPath(p, "/vote"), `{"optionId":"o1"}`, "http://evil.test", 403},
		{"other site cannot create", "POST", "/api/polls", `{"question":"Q","options":["a","b"]}`, "http://evil.test", 403},
		{"other site cannot close", "POST", pollPath(p, "/close"), "", "http://evil.test", 403},
		{"other site cannot delete", "DELETE", pollPath(p, ""), "", "http://evil.test", 403},
		{"other site cannot log out", "POST", "/api/auth/logout", "", "http://evil.test", 403},
		{"null origin", "POST", pollPath(p, "/vote"), `{"optionId":"o1"}`, "null", 403},
		{"look-alike origin", "POST", pollPath(p, "/vote"), `{"optionId":"o1"}`, testOrigin + ".evil.test", 403},
		{"reading is allowed", "GET", pollPath(p, ""), "", "http://evil.test", 200},
		{"no Origin header", "POST", pollPath(p, "/vote"), `{"optionId":"o1"}`, "", 201},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := b.send(tt.method, tt.path, tt.body, map[string]string{"Origin": tt.origin})
			if err != nil {
				t.Fatal(err)
			}
			if r.status != tt.status {
				t.Fatalf("status %d, want %d: %s", r.status, tt.status, r.body)
			}
			if tt.status == http.StatusForbidden && r.code() != "bad_origin" {
				t.Errorf("code = %q", r.code())
			}
		})
	}
	// None of the refused requests may have changed anything.
	b.mustBeLoggedIn()
	if page := b.page(p); page.Poll.Closed || page.Results.Total != 1 {
		t.Errorf("poll changed: closed=%v total=%d", page.Poll.Closed, page.Results.Total)
	}
}

func TestLoginRequired(t *testing.T) {
	app := newApp(t)
	p := app.user().poll()
	stranger := app.browser()
	forged := app.browser()
	forged.setCookie(sessionCookie, "made-up-session-token")

	tests := []struct{ method, path string }{
		{"GET", "/api/polls"},
		{"POST", "/api/polls"},
		{"POST", pollPath(p, "/close")},
		{"DELETE", pollPath(p, "")},
	}
	for _, tt := range tests {
		for name, b := range map[string]*browser{"no cookie": stranger, "forged cookie": forged} {
			t.Run(tt.method+" "+tt.path+" "+name, func(t *testing.T) {
				r := b.call(tt.method, tt.path, nil)
				if r.status != 401 || r.code() != "login_required" {
					t.Errorf("got %d %q", r.status, r.code())
				}
			})
		}
	}
}

func TestOnlyOwnerCanCloseOrDelete(t *testing.T) {
	app := newApp(t)
	owner, other := app.user(), app.user()
	p := owner.poll()

	for _, tt := range []struct{ method, path string }{
		{"POST", pollPath(p, "/close")},
		{"DELETE", pollPath(p, "")},
	} {
		if r := other.must(403, tt.method, tt.path, nil); r.code() != "not_owner" {
			t.Errorf("code = %q", r.code())
		}
	}
	if page := other.page(p); page.Poll.Closed || page.Mine {
		t.Errorf("after stranger's attempts: closed=%v mine=%v", page.Poll.Closed, page.Mine)
	}
	if !owner.page(p).Mine {
		t.Error("owner should see mine=true")
	}

	type list struct{ Polls []pollInfo }
	if got := decode[list](t, other.must(200, "GET", "/api/polls", nil)); len(got.Polls) != 0 {
		t.Errorf("other user sees %d polls", len(got.Polls))
	}
	if got := decode[list](t, owner.must(200, "GET", "/api/polls", nil)); len(got.Polls) != 1 || got.Polls[0].Slug != p.Slug {
		t.Errorf("owner's list = %+v", got.Polls)
	}

	owner.must(204, "POST", pollPath(p, "/close"), nil)
	if !owner.page(p).Poll.Closed {
		t.Error("poll should be closed")
	}
	app.browser().vote(owner.poll(), "o1") // other polls still work
	owner.must(204, "DELETE", pollPath(p, ""), nil)
	owner.must(404, "GET", pollPath(p, ""), nil)
}

func TestDeleteRemovesVotesAndTotals(t *testing.T) {
	app := newApp(t)
	owner := app.user()
	p := owner.poll()
	app.browser().vote(p, "o1")
	owner.must(204, "DELETE", pollPath(p, ""), nil)
	if n := app.storedVotes(p, nil); n != 0 {
		t.Errorf("%d votes left in MongoDB", n)
	}
	if c := app.counts(p); len(c) != 0 {
		t.Errorf("totals left in Redis: %v", c)
	}
}

func TestClosedPollRejectsVotesAndGuesses(t *testing.T) {
	app := newApp(t)
	owner := app.user()

	tests := map[string]func(pollInfo){
		"closed by owner": func(p pollInfo) { owner.must(204, "POST", pollPath(p, "/close"), nil) },
		"closing time passed": func(p pollInfo) {
			_, err := app.db.Collection("polls").UpdateByID(context.Background(), p.id,
				bson.M{"$set": bson.M{"closesAt": time.Now().Add(-time.Second)}})
			if err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, closeIt := range tests {
		t.Run(name, func(t *testing.T) {
			p := owner.poll()
			early := app.browser()
			early.vote(p, "o1")
			closeIt(p)

			if r := app.browser().must(409, "POST", pollPath(p, "/vote"), m{"optionId": "o1"}); r.code() != "poll_closed" {
				t.Errorf("vote code = %q", r.code())
			}
			if r := early.must(409, "POST", pollPath(p, "/guess"), m{"percent": 50}); r.code() != "poll_closed" {
				t.Errorf("guess code = %q", r.code())
			}
			if n := app.storedVotes(p, nil); n != 1 {
				t.Errorf("stored votes = %d, want 1", n)
			}
			if page := early.page(p); !page.Poll.Closed || page.Results.Total != 1 {
				t.Errorf("closed=%v total=%d", page.Poll.Closed, page.Results.Total)
			}
		})
	}
}

func TestRejectedVotesAndPolls(t *testing.T) {
	app := newApp(t)
	owner := app.user()
	p := owner.poll()

	tests := []struct {
		name, path, body, code string
		status                 int
	}{
		{"unknown option", pollPath(p, "/vote"), `{"optionId":"o9"}`, "invalid_option", 400},
		{"no option", pollPath(p, "/vote"), `{}`, "invalid_option", 400},
		{"option text instead of id", pollPath(p, "/vote"), `{"optionId":"Yes"}`, "invalid_option", 400},
		{"unknown field", pollPath(p, "/vote"), `{"optionId":"o1","count":50}`, "invalid_json", 400},
		{"unknown poll", "/api/polls/nothing-here/vote", `{"optionId":"o1"}`, "poll_not_found", 404},
		{"poll with one option", "/api/polls", `{"question":"Q","options":["a"]}`, "invalid_poll", 400},
		{"poll with extra field", "/api/polls", `{"question":"Q","options":["a","b"],"demo":true}`, "invalid_json", 400},
		{"poll with a bad date", "/api/polls", `{"question":"Q","options":["a","b"],"closesAt":"tomorrow"}`, "invalid_json", 400},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := owner.send("POST", tt.path, tt.body, nil)
			if err != nil {
				t.Fatal(err)
			}
			if r.status != tt.status || r.code() != tt.code {
				t.Errorf("got %d %q, want %d %q", r.status, r.code(), tt.status, tt.code)
			}
		})
	}
	if n := app.storedVotes(p, nil); n != 0 {
		t.Errorf("rejected votes were stored: %d", n)
	}
}

func TestHealthAndUnknownRoute(t *testing.T) {
	b := newApp(t).browser()
	b.must(200, "GET", "/healthz", nil)
	ready := decode[map[string]string](t, b.must(200, "GET", "/readyz", nil))
	if ready["mongodb"] != "ok" || ready["redis"] != "ok" {
		t.Errorf("readyz = %v", ready)
	}
	b.must(404, "GET", "/api/nothing", nil)
}

func TestSignupRateLimit(t *testing.T) {
	app := newApp(t)
	b := app.browser()
	bad := m{"name": "", "email": "", "password": ""}
	for range 10 {
		b.must(400, "POST", "/api/auth/signup", bad)
	}
	b.must(429, "POST", "/api/auth/signup", bad)

	// Adding a made-up address in front must not get round the limit.
	r, err := b.send("POST", "/api/auth/signup", encodeJSON(bad), map[string]string{"X-Forwarded-For": "6.6.6.6, " + b.ip})
	if err != nil {
		t.Fatal(err)
	}
	if r.status != 429 || r.code() != "too_many_requests" {
		t.Errorf("spoofed header: %d %q", r.status, r.code())
	}
	app.browser().must(400, "POST", "/api/auth/signup", bad) // others aren't affected
}

func TestVoteRateLimit(t *testing.T) {
	b := newApp(t).browser()
	// The limit is checked before the poll is looked up, so no poll is needed.
	for range 300 {
		b.must(404, "POST", "/api/polls/missing/vote", m{"optionId": "o1"})
	}
	b.must(429, "POST", "/api/polls/missing/vote", m{"optionId": "o1"})
}

func TestDemoRoom(t *testing.T) {
	app := newApp(t)
	b := app.browser()
	p := decode[pollInfo](t, b.must(201, "POST", "/api/demo", nil))
	deadline := time.Now().Add(10 * time.Second)
	for b.page(p).Results.Total < demoAtStart {
		if time.Now().After(deadline) {
			t.Fatal("the simulated crowd never arrived")
		}
		time.Sleep(50 * time.Millisecond)
	}
	b.vote(p, "o1")

	// The demo crowd's poll has no owner, so remember its keys for cleanup.
	stored, err := app.server.store.PollBySlug(context.Background(), p.Slug)
	if err != nil {
		t.Fatal(err)
	}
	if !stored.Demo || stored.ExpiresAt == nil {
		t.Error("demo poll must be labelled and expire")
	}
}

func TestDemoRoomChoices(t *testing.T) {
	for name, room := range demoRooms {
		total := 0
		for _, a := range room.answers {
			total += a.share
			if a.minGuess < 0 || a.maxGuess > 100 || a.minGuess > a.maxGuess {
				t.Errorf("%s: bad guess range for %q", name, a.text)
			}
		}
		if total != 100 {
			t.Errorf("%s: shares add up to %d", name, total)
		}
		for range 1000 {
			i, guess := room.pick()
			if a := room.answers[i]; guess < a.minGuess || guess > a.maxGuess {
				t.Fatalf("%s: guess %d is outside the range for %q", name, guess, a.text)
			}
		}
	}

	b := newApp(t).browser()
	for name, room := range demoRooms {
		r := b.must(201, "POST", "/api/demo?room="+name, nil)
		if got := decode[struct{ Question string }](t, r).Question; got != room.question {
			t.Errorf("%s: got question %q", name, got)
		}
	}
	if r := b.call("POST", "/api/demo?room=nope", nil); r.status != 400 || r.code() != "invalid_room" {
		t.Errorf("unknown room: got %d %q", r.status, r.code())
	}
}
