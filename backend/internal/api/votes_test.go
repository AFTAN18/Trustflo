package api

import (
	"fmt"
	"strconv"
	"sync/atomic"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/AFTAN18/trustflo/backend/internal/access"
)

func TestOneVoterHundredSimultaneousRequests(t *testing.T) {
	app := newApp(t)
	p := app.user().poll()
	b := app.browser()
	b.setCookie(voterCookie, access.NewToken())

	var accepted, refused, other atomic.Int32
	together(100, func(i int) {
		r, err := b.send("POST", pollPath(p, "/vote"), fmt.Sprintf(`{"optionId":"o%d"}`, i%2+1), nil)
		switch {
		case err == nil && r.status == 201:
			accepted.Add(1)
		case err == nil && r.status == 409 && r.code() == "already_voted":
			refused.Add(1)
		default:
			other.Add(1)
		}
	})
	if accepted.Load() != 1 || refused.Load() != 99 || other.Load() != 0 {
		t.Errorf("accepted %d, refused %d, other %d; want 1, 99, 0", accepted.Load(), refused.Load(), other.Load())
	}
	if n := app.storedVotes(p, nil); n != 1 {
		t.Errorf("MongoDB has %d votes, want 1", n)
	}
	page := b.page(p)
	if page.Results.Total != 1 || app.counts(p)["total"] != "1" {
		t.Errorf("Redis total = %q, API total = %d", app.counts(p)["total"], page.Results.Total)
	}
	if sum := page.Results.Options[0].Votes + page.Results.Options[1].Votes; sum != 1 {
		t.Errorf("option totals add to %d", sum)
	}
}

func TestHundredVotersMatchingTotals(t *testing.T) {
	app := newApp(t)
	p := app.user().poll("A", "B", "C")
	// A classroom: 100 people behind one address, well under 300 requests a minute.
	room := app.browser().ip
	voters := make([]*browser, 100)
	for i := range voters {
		voters[i] = app.browser()
		voters[i].ip = room
	}

	var failed atomic.Int32
	together(100, func(i int) {
		r, err := voters[i].send("POST", pollPath(p, "/vote"), fmt.Sprintf(`{"optionId":"o%d"}`, i%3+1), nil)
		if err != nil || r.status != 201 {
			failed.Add(1)
			return
		}
		r, err = voters[i].send("POST", pollPath(p, "/guess"), fmt.Sprintf(`{"percent":%d}`, i), nil)
		if err != nil || r.status != 200 {
			failed.Add(1)
		}
	})
	if failed.Load() != 0 {
		t.Fatalf("%d voters failed", failed.Load())
	}

	wantVotes, wantSum := [3]int{}, [3]int{}
	for i := range 100 {
		wantVotes[i%3]++
		wantSum[i%3] += i
	}
	counts := app.counts(p)
	page := voters[0].page(p)
	if app.storedVotes(p, nil) != 100 || counts["total"] != "100" || page.Results.Total != 100 {
		t.Errorf("totals: MongoDB %d, Redis %s, API %d", app.storedVotes(p, nil), counts["total"], page.Results.Total)
	}
	for i := range 3 {
		id := fmt.Sprintf("o%d", i+1)
		stored := app.storedVotes(p, bson.M{"optionId": id})
		got := page.Results.Options[i]
		if stored != wantVotes[i] || counts["votes:"+id] != strconv.Itoa(wantVotes[i]) || got.Votes != wantVotes[i] {
			t.Errorf("%s votes: MongoDB %d, Redis %s, API %d, want %d", id, stored, counts["votes:"+id], got.Votes, wantVotes[i])
		}
		average := float64(wantSum[i]) / float64(wantVotes[i])
		if got.Guesses != wantVotes[i] || got.Expected == nil || *got.Expected != average {
			t.Errorf("%s guesses %d, expected %v, want %d and %v", id, got.Guesses, got.Expected, wantVotes[i], average)
		}
	}
}

func TestGuessRules(t *testing.T) {
	app := newApp(t)
	p := app.user().poll()

	early := app.browser()
	if r := early.must(409, "POST", pollPath(p, "/guess"), m{"percent": 10}); r.code() != "vote_first" {
		t.Errorf("no cookie: code = %q", r.code())
	}
	early.setCookie(voterCookie, access.NewToken())
	if r := early.must(409, "POST", pollPath(p, "/guess"), m{"percent": 10}); r.code() != "vote_first" {
		t.Errorf("cookie but no vote: code = %q", r.code())
	}

	b := app.browser()
	b.vote(p, "o1")
	for name, body := range map[string]string{
		"below 0": `{"percent":-1}`, "above 100": `{"percent":101}`,
		"decimal": `{"percent":50.5}`, "text": `{"percent":"50"}`,
	} {
		t.Run(name, func(t *testing.T) {
			r, err := b.send("POST", pollPath(p, "/guess"), body, nil)
			if err != nil {
				t.Fatal(err)
			}
			if r.status != 400 {
				t.Errorf("status %d, want 400", r.status)
			}
		})
	}
	if v := b.page(p).Vote; v == nil || v.Done || v.Guess != nil {
		t.Fatalf("rejected guesses changed the vote: %+v", v)
	}

	for _, percent := range []int{0, 100} {
		t.Run(fmt.Sprintf("%d is allowed and only once", percent), func(t *testing.T) {
			b := app.browser()
			b.vote(p, "o2")
			b.guess(p, percent)
			if r := b.must(409, "POST", pollPath(p, "/guess"), m{"percent": 50}); r.code() != "already_guessed" {
				t.Errorf("code = %q", r.code())
			}
			b.must(409, "POST", pollPath(p, "/guess"), m{"percent": nil})
			if v := b.page(p).Vote; v == nil || !v.Done || v.Guess == nil || *v.Guess != percent {
				t.Errorf("stored vote = %+v", v)
			}
		})
	}

	t.Run("skip", func(t *testing.T) {
		b.guess(p, nil)
		if v := b.page(p).Vote; v == nil || !v.Done || v.Guess != nil || v.OptionID != "o1" {
			t.Errorf("after skip = %+v", v)
		}
		b.must(409, "POST", pollPath(p, "/guess"), m{"percent": 50})
		if got := b.page(p).Results.Options[0]; got.Votes != 1 || got.Guesses != 0 {
			t.Errorf("a skip must keep the vote and add no guess: %+v", got)
		}
	})
}

func TestRepeatVoteReturnsOriginal(t *testing.T) {
	app := newApp(t)
	p := app.user().poll()
	b := app.browser()
	b.vote(p, "o1")
	r := b.must(409, "POST", pollPath(p, "/vote"), m{"optionId": "o2"})
	got := decode[struct{ Vote struct{ OptionID string } }](t, r)
	if r.code() != "already_voted" || got.Vote.OptionID != "o1" {
		t.Errorf("code %q, original option %q", r.code(), got.Vote.OptionID)
	}
}

func TestExpectedHiddenUntilFiveGuesses(t *testing.T) {
	app := newApp(t)
	p := app.user().poll()
	voter := func(guess any) {
		b := app.browser()
		b.vote(p, "o1")
		b.guess(p, guess)
	}
	voter(nil) // a skip must not count towards the five
	for i, g := range []int{10, 20, 30, 40} {
		voter(g)
		got := app.browser().page(p).Results.Options[0]
		if got.Guesses != i+1 || got.Expected != nil {
			t.Fatalf("after %d guesses: guesses=%d expected=%v", i+1, got.Guesses, got.Expected)
		}
	}
	voter(50)
	got := app.browser().page(p).Results.Options
	if got[0].Expected == nil || *got[0].Expected != 30 {
		t.Errorf("after 5 guesses expected = %v, want 30", got[0].Expected)
	}
	if got[1].Expected != nil || got[1].Votes != 0 {
		t.Errorf("untouched option = %+v", got[1])
	}
}
