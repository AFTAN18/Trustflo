// Package access handles login sessions and rate limits, both kept in Redis.
package access

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
)

const SessionTTL = 7 * 24 * time.Hour

var ErrNoSession = errors.New("no valid session")

// NewToken returns an unguessable random token.
func NewToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // crypto/rand never returns an error on supported systems
	return base64.RawURLEncoding.EncodeToString(b)
}

type Sessions struct{ rdb *redis.Client }

func NewSessions(rdb *redis.Client) *Sessions { return &Sessions{rdb: rdb} }

// Only a hash is stored, so a leaked Redis copy can't be used to log in.
func sessionKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return "trustflo:session:" + hex.EncodeToString(sum[:])
}

func (s *Sessions) Create(ctx context.Context, user bson.ObjectID) (string, error) {
	token := NewToken()
	return token, s.rdb.Set(ctx, sessionKey(token), user.Hex(), SessionTTL).Err()
}

func (s *Sessions) User(ctx context.Context, token string) (bson.ObjectID, error) {
	id, err := s.rdb.Get(ctx, sessionKey(token)).Result()
	if errors.Is(err, redis.Nil) {
		return bson.ObjectID{}, ErrNoSession
	}
	if err != nil {
		return bson.ObjectID{}, err
	}
	return bson.ObjectIDFromHex(id)
}

func (s *Sessions) Delete(ctx context.Context, token string) error {
	return s.rdb.Del(ctx, sessionKey(token)).Err()
}

type Limiter struct{ rdb *redis.Client }

func NewLimiter(rdb *redis.Client) *Limiter { return &Limiter{rdb: rdb} }

var hit = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
return n`)

// Allow reports whether name has been used at most limit times in the window.
func (l *Limiter) Allow(ctx context.Context, name string, limit int, window time.Duration) (bool, error) {
	n, err := hit.Run(ctx, l.rdb, []string{"trustflo:limit:" + name}, window.Milliseconds()).Int()
	return n <= limit, err
}
