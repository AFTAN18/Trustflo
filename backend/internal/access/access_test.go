package access

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// testRedis connects to the test Redis. Locally the test is skipped without it;
// in CI a missing address is a failure.
func testRedis(t *testing.T) *redis.Client {
	t.Helper()
	url := os.Getenv("TEST_REDIS_URL")
	if url == "" {
		if os.Getenv("CI") == "true" {
			t.Fatal("TEST_REDIS_URL must be set in CI")
		}
		t.Skip("set TEST_REDIS_URL to run this test against a real Redis")
	}
	opts, err := redis.ParseURL(url)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(opts)
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb
}

func TestLimiter(t *testing.T) {
	rdb := testRedis(t)
	ctx := context.Background()
	limiter := NewLimiter(rdb)
	name, other := "test:"+NewToken(), "test:"+NewToken()
	t.Cleanup(func() { rdb.Del(ctx, "trustflo:limit:"+name, "trustflo:limit:"+other) })

	allow := func(name string) bool {
		t.Helper()
		ok, err := limiter.Allow(ctx, name, 3, 500*time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	for i := 1; i <= 3; i++ {
		if !allow(name) {
			t.Fatalf("request %d should be allowed", i)
		}
	}
	for i := 4; i <= 5; i++ {
		if allow(name) {
			t.Fatalf("request %d should be blocked", i)
		}
	}
	if !allow(other) {
		t.Error("a different name has its own limit")
	}
	time.Sleep(600 * time.Millisecond)
	if !allow(name) {
		t.Error("should be allowed again after the window")
	}
}

func TestSessions(t *testing.T) {
	rdb := testRedis(t)
	ctx := context.Background()
	sessions := NewSessions(rdb)
	user := bson.NewObjectID()

	token, err := sessions.Create(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sessions.Delete(ctx, token) })

	if got, err := sessions.User(ctx, token); err != nil || got != user {
		t.Fatalf("User = %v, %v", got, err)
	}
	ttl, err := rdb.TTL(ctx, sessionKey(token)).Result()
	if err != nil || ttl <= 0 || ttl > SessionTTL {
		t.Errorf("session expiry = %v, %v", ttl, err)
	}
	// The raw token must not be usable as a key name.
	if n := rdb.Exists(ctx, "trustflo:session:"+token).Val(); n != 0 {
		t.Error("the token is stored unhashed")
	}
	if _, err := sessions.User(ctx, NewToken()); !errors.Is(err, ErrNoSession) {
		t.Errorf("unknown token: %v", err)
	}
	if err := sessions.Delete(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := sessions.User(ctx, token); !errors.Is(err, ErrNoSession) {
		t.Errorf("after delete: %v", err)
	}
}
