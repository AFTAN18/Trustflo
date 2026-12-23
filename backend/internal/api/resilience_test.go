package api

import (
	"context"
	"maps"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/AFTAN18/trustflo/backend/internal/model"
)

// votersWithGuesses adds n votes for o1, each guessing 40.
func votersWithGuesses(app *testApp, p pollInfo, n int) []*browser {
	app.t.Helper()
	out := make([]*browser, n)
	for i := range out {
		out[i] = app.browser()
		out[i].vote(p, "o1")
		out[i].guess(p, 40)
	}
	return out
}

func checkFirstOption(t *testing.T, got results, total, votes, guesses int) {
	t.Helper()
	o := got.Options[0]
	if got.Total != total || o.Votes != votes || o.Guesses != guesses {
		t.Errorf("total=%d votes=%d guesses=%d, want %d, %d, %d", got.Total, o.Votes, o.Guesses, total, votes, guesses)
	}
}

func TestRedisClearedMidPoll(t *testing.T) {
	app := newApp(t)
	p := app.user().poll()
	voters := votersWithGuesses(app, p, 6)
	before := voters[0].page(p).Results

	app.dropCounts(p)
	after := voters[0].page(p).Results // reading rebuilds from MongoDB
	checkFirstOption(t, after, 6, 6, 6)
	if after.Version <= before.Version {
		t.Errorf("version went backwards: %d then %d", before.Version, after.Version)
	}

	app.dropCounts(p)
	late := app.browser()
	late.vote(p, "o1") // this vote itself triggers the rebuild
	checkFirstOption(t, late.page(p).Results, 7, 7, 6)

	app.dropCounts(p)
	late.guess(p, 40) // and so does a guess
	checkFirstOption(t, late.page(p).Results, 7, 7, 7)

	app.dropCounts(p)
	voters[0].must(409, "POST", pollPath(p, "/vote"), m{"optionId": "o2"}) // a repeat adds nothing
	got := voters[0].page(p).Results
	checkFirstOption(t, got, 7, 7, 7)
	if got.Options[1].Votes != 0 || got.Options[0].Expected == nil || *got.Options[0].Expected != 40 {
		t.Errorf("options = %+v", got.Options)
	}
}

func TestSimultaneousVotesAfterRedisCleared(t *testing.T) {
	app := newApp(t)
	p := app.user().poll()
	votersWithGuesses(app, p, 3)
	app.dropCounts(p)

	voters := make([]*browser, 20)
	for i := range voters {
		voters[i] = app.browser()
	}
	together(len(voters), func(i int) {
		r, err := voters[i].send("POST", pollPath(p, "/vote"), `{"optionId":"o1"}`, nil)
		if err != nil || r.status != 201 {
			t.Errorf("vote %d: %d %v", i, r.status, err)
		}
	})
	checkFirstOption(t, voters[0].page(p).Results, 23, 23, 3)
}

func TestReconcileRepairsMissedVote(t *testing.T) {
	app := newApp(t)
	p := app.user().poll()
	votersWithGuesses(app, p, 2)
	ctx := context.Background()

	// Saved in MongoDB but never counted, like a crash between the two steps.
	guess := 80
	for _, v := range []model.Vote{
		{VoterHash: "missed-with-guess", Guess: &guess, Done: true},
		{VoterHash: "missed-without-guess"},
	} {
		v.ID, v.PollID, v.OptionID, v.CreatedAt = bson.NewObjectID(), p.id, "o1", time.Now().UTC()
		if err := app.server.store.CreateVote(ctx, v); err != nil {
			t.Fatal(err)
		}
	}
	checkFirstOption(t, app.browser().page(p).Results, 2, 2, 2)

	if err := app.server.Counter().Reconcile(ctx, p.id); err != nil {
		t.Fatal(err)
	}
	checkFirstOption(t, app.browser().page(p).Results, 4, 4, 3)
	repaired := app.counts(p)
	if repaired["guessSum:o1"] != "160" {
		t.Errorf("guess sum = %s, want 160", repaired["guessSum:o1"])
	}

	for range 3 {
		if err := app.server.Counter().Reconcile(ctx, p.id); err != nil {
			t.Fatal(err)
		}
	}
	if again := app.counts(p); !maps.Equal(repaired, again) {
		t.Errorf("repeating Reconcile changed totals:\n%v\n%v", repaired, again)
	}
}

// Redis can drop one of a poll's two keys and keep the other, for example when
// it is short of memory. Losing the list of counted votes must not count them twice.
func TestLosingOnlyTheCountedListDoesNotDoubleCount(t *testing.T) {
	app := newApp(t)
	p := app.user().poll()
	votersWithGuesses(app, p, 3)
	ctx := context.Background()

	if err := app.rdb.Del(ctx, "trustflo:{"+p.id.Hex()+"}:seen").Err(); err != nil {
		t.Fatal(err)
	}
	if err := app.server.Counter().Reconcile(ctx, p.id); err != nil {
		t.Fatal(err)
	}
	checkFirstOption(t, app.browser().page(p).Results, 3, 3, 3)
}
