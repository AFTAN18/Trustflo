// Package live keeps running totals in Redis and pushes them to browsers.
package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/AFTAN18/trustflo/backend/internal/model"
)

const (
	eventsChannel = "trustflo:events"
	countsTTL     = 7 * 24 * time.Hour
	// MinGuesses protects individual guesses from being exposed.
	MinGuesses = 5
)

// usable is shared by every script. Totals can't be trusted if Redis was cleared,
// the keys expired, or the list of counted votes was lost on its own.
const usable = `
local function usable()
  if redis.call('HEXISTS', KEYS[1], 'ready') == 0 then return false end
  local total = tonumber(redis.call('HGET', KEYS[1], 'total') or '0')
  return total == 0 or redis.call('EXISTS', KEYS[2]) == 1
end
`

// The scripts return -1 when the caller must rebuild the totals from MongoDB.
// The "seen" set makes every call safe to repeat.
var (
	recordVote = redis.NewScript(usable + `
if not usable() then return -1 end
if redis.call('SADD', KEYS[2], 'v:' .. ARGV[1]) == 0 then return 0 end
redis.call('HINCRBY', KEYS[1], 'votes:' .. ARGV[2], 1)
redis.call('HINCRBY', KEYS[1], 'total', 1)
redis.call('HINCRBY', KEYS[1], 'version', 1)
redis.call('EXPIRE', KEYS[1], ARGV[3])
redis.call('EXPIRE', KEYS[2], ARGV[3])
redis.call('PUBLISH', ARGV[4], ARGV[5])
return 1`)

	recordGuess = redis.NewScript(usable + `
if not usable() then return -1 end
if redis.call('SADD', KEYS[2], 'g:' .. ARGV[1]) == 0 then return 0 end
redis.call('HINCRBY', KEYS[1], 'guessSum:' .. ARGV[2], ARGV[6])
redis.call('HINCRBY', KEYS[1], 'guesses:' .. ARGV[2], 1)
redis.call('HINCRBY', KEYS[1], 'version', 1)
redis.call('EXPIRE', KEYS[1], ARGV[3])
redis.call('EXPIRE', KEYS[2], ARGV[3])
redis.call('PUBLISH', ARGV[4], ARGV[5])
return 1`)

	// Versions start from the clock so they keep rising after a rebuild.
	rebuild = redis.NewScript(usable + `
if usable() then return 0 end
redis.call('DEL', KEYS[1], KEYS[2])
local votes = cjson.decode(ARGV[1])
for _, v in ipairs(votes) do
  redis.call('SADD', KEYS[2], 'v:' .. v.id)
  redis.call('HINCRBY', KEYS[1], 'votes:' .. v.option, 1)
  redis.call('HINCRBY', KEYS[1], 'total', 1)
  if v.guess >= 0 then
    redis.call('SADD', KEYS[2], 'g:' .. v.id)
    redis.call('HINCRBY', KEYS[1], 'guessSum:' .. v.option, v.guess)
    redis.call('HINCRBY', KEYS[1], 'guesses:' .. v.option, 1)
  end
end
redis.call('HSET', KEYS[1], 'version', ARGV[2], 'ready', 1)
redis.call('EXPIRE', KEYS[1], ARGV[3])
redis.call('EXPIRE', KEYS[2], ARGV[3])
return 1`)
)

// VoteSource supplies the permanent votes used to rebuild totals.
type VoteSource interface {
	VotesByPoll(ctx context.Context, poll bson.ObjectID) ([]model.Vote, error)
}

type OptionResult struct {
	ID      string `json:"id"`
	Votes   int    `json:"votes"`
	Guesses int    `json:"guesses"`
	// Expected is the average guess from people who chose this option.
	// It stays empty until MinGuesses people have guessed.
	Expected *float64 `json:"expected"`
}

type Snapshot struct {
	Version int64          `json:"version"`
	Total   int            `json:"total"`
	Options []OptionResult `json:"options"`
}

type Counter struct {
	rdb    *redis.Client
	source VoteSource
}

func NewCounter(rdb *redis.Client, source VoteSource) *Counter {
	return &Counter{rdb: rdb, source: source}
}

func keys(poll bson.ObjectID) []string {
	id := poll.Hex()
	return []string{"trustflo:{" + id + "}:counts", "trustflo:{" + id + "}:seen"}
}

// Vote counts a saved vote. Repeating it has no effect.
func (c *Counter) Vote(ctx context.Context, v model.Vote) error {
	return c.record(ctx, recordVote, v)
}

// Guess counts a saved guess. Repeating it has no effect.
func (c *Counter) Guess(ctx context.Context, v model.Vote) error {
	if v.Guess == nil {
		return nil
	}
	return c.record(ctx, recordGuess, v, *v.Guess)
}

func (c *Counter) record(ctx context.Context, script *redis.Script, v model.Vote, extra ...any) error {
	args := append([]any{v.ID.Hex(), v.OptionID, int(countsTTL.Seconds()), eventsChannel, v.PollID.Hex()}, extra...)
	rebuilt := false
	for range 3 {
		n, err := script.Run(ctx, c.rdb, keys(v.PollID), args...).Int()
		if err != nil {
			return fmt.Errorf("update live totals: %w", err)
		}
		if n == 0 && rebuilt {
			// The rebuild already included this vote, so nobody was told about it.
			return c.Announce(ctx, v.PollID)
		}
		if n >= 0 {
			return nil
		}
		if err := c.rebuild(ctx, v.PollID); err != nil {
			return err
		}
		rebuilt = true
	}
	return errors.New("live totals kept disappearing")
}

func (c *Counter) rebuild(ctx context.Context, poll bson.ObjectID) error {
	votes, err := c.source.VotesByPoll(ctx, poll)
	if err != nil {
		return fmt.Errorf("load votes to rebuild totals: %w", err)
	}
	type row struct {
		ID     string `json:"id"`
		Option string `json:"option"`
		Guess  int    `json:"guess"`
	}
	rows := make([]row, len(votes))
	for i, v := range votes {
		rows[i] = row{ID: v.ID.Hex(), Option: v.OptionID, Guess: -1}
		if v.Guess != nil {
			rows[i].Guess = *v.Guess
		}
	}
	data, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	return rebuild.Run(ctx, c.rdb, keys(poll),
		string(data), time.Now().UnixMilli(), int(countsTTL.Seconds())).Err()
}

// Reconcile counts any saved vote that Redis missed, for example after a crash
// between saving and counting.
func (c *Counter) Reconcile(ctx context.Context, poll bson.ObjectID) error {
	votes, err := c.source.VotesByPoll(ctx, poll)
	if err != nil {
		return err
	}
	for _, v := range votes {
		v.PollID = poll
		if err := c.Vote(ctx, v); err != nil {
			return err
		}
		if err := c.Guess(ctx, v); err != nil {
			return err
		}
	}
	return nil
}

func (c *Counter) Snapshot(ctx context.Context, poll bson.ObjectID) (Snapshot, error) {
	for range 3 {
		fields, err := c.rdb.HGetAll(ctx, keys(poll)[0]).Result()
		if err != nil {
			return Snapshot{}, fmt.Errorf("read live totals: %w", err)
		}
		if fields["ready"] != "" {
			return parse(fields), nil
		}
		if err := c.rebuild(ctx, poll); err != nil {
			return Snapshot{}, err
		}
	}
	return Snapshot{}, errors.New("live totals kept disappearing")
}

func parse(fields map[string]string) Snapshot {
	number := func(key string) int {
		n, _ := strconv.Atoi(fields[key])
		return n
	}
	version, _ := strconv.ParseInt(fields["version"], 10, 64)
	s := Snapshot{Version: version, Total: number("total"), Options: []OptionResult{}}
	for key := range fields {
		id, ok := strings.CutPrefix(key, "votes:")
		if !ok {
			continue
		}
		o := OptionResult{ID: id, Votes: number(key), Guesses: number("guesses:" + id)}
		if o.Guesses >= MinGuesses {
			avg := float64(number("guessSum:"+id)) / float64(o.Guesses)
			o.Expected = &avg
		}
		s.Options = append(s.Options, o)
	}
	return s
}

// Announce tells every server that a poll changed, such as when it closes.
func (c *Counter) Announce(ctx context.Context, poll bson.ObjectID) error {
	return c.rdb.Publish(ctx, eventsChannel, poll.Hex()).Err()
}

// Forget removes a deleted poll's totals.
func (c *Counter) Forget(ctx context.Context, poll bson.ObjectID) error {
	return c.rdb.Del(ctx, keys(poll)...).Err()
}

func (c *Counter) Ping(ctx context.Context) error { return c.rdb.Ping(ctx).Err() }
