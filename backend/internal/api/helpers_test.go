package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	mrand "math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/AFTAN18/trustflo/backend/internal/access"
	"github.com/AFTAN18/trustflo/backend/internal/config"
	"github.com/AFTAN18/trustflo/backend/internal/store"
)

const testOrigin = "http://app.test"

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	os.Exit(m.Run())
}

// testEnv reads a test database address. Locally the test is skipped without it;
// in CI a missing address is a failure, so tests can't silently stop running.
func testEnv(t *testing.T, name string) string {
	t.Helper()
	v := os.Getenv(name)
	if v == "" {
		if os.Getenv("CI") == "true" {
			t.Fatalf("%s must be set in CI", name)
		}
		t.Skipf("set %s to run this test against a real database", name)
	}
	return v
}

// testApp is one running server with its own MongoDB database.
type testApp struct {
	t      *testing.T
	server *Server
	http   *httptest.Server
	db     *mongo.Database
	rdb    *redis.Client

	mu     sync.Mutex
	ips    []string // rate limit keys to delete afterwards
	tokens []string // sessions to delete afterwards
}

func newApp(t *testing.T) *testApp {
	t.Helper()
	mongoURI := testEnv(t, "TEST_MONGODB_URI")
	redisURL := testEnv(t, "TEST_REDIS_URL")
	bg := context.Background()

	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(opts)
	if err := rdb.Ping(bg).Err(); err != nil {
		t.Fatalf("Redis: %v", err)
	}

	suffix := make([]byte, 8)
	_, _ = rand.Read(suffix)
	name := "trustflo_test_" + hex.EncodeToString(suffix)
	db, err := store.Open(bg, mongoURI, name)
	if err != nil {
		t.Fatalf("MongoDB: %v", err)
	}
	// A second client lets tests look at the stored data directly.
	client, err := mongo.Connect(options.Client().ApplyURI(mongoURI))
	if err != nil {
		t.Fatal(err)
	}

	ctx, stop := context.WithCancel(bg)
	cfg := config.Config{
		VoterSecret:    []byte("test-only-voter-secret-0123456789"),
		AllowedOrigins: []string{testOrigin},
		ProxyHops:      1, // lets each test client pretend to have its own address
	}
	app := &testApp{t: t, server: New(ctx, cfg, db, rdb), db: client.Database(name), rdb: rdb}
	stopped := make(chan struct{})
	go func() { app.server.Run(); close(stopped) }()
	app.http = httptest.NewServer(app.server.Handler())

	t.Cleanup(func() {
		stop()
		<-stopped
		app.http.Close()
		app.cleanRedis()
		if err := app.db.Drop(bg); err != nil {
			t.Errorf("drop test database: %v", err)
		}
		_ = client.Disconnect(bg)
		_ = db.Close(bg)
		_ = rdb.Close()
	})
	app.waitForHub()
	return app
}

// cleanRedis deletes only the keys this test made. Redis is shared, so no FLUSHALL.
func (a *testApp) cleanRedis() {
	bg := context.Background()
	cur, err := a.db.Collection("polls").Find(bg, bson.M{})
	if err == nil {
		var polls []struct {
			ID bson.ObjectID `bson:"_id"`
		}
		if cur.All(bg, &polls) == nil {
			for _, p := range polls {
				_ = a.server.counter.Forget(bg, p.ID)
			}
		}
	}
	sessions := access.NewSessions(a.rdb)
	for _, token := range a.tokens {
		_ = sessions.Delete(bg, token)
	}
	for _, ip := range a.ips {
		for _, name := range []string{"signup", "login", "create", "live", "vote", "demo"} {
			a.rdb.Del(bg, "trustflo:limit:"+name+":"+ip)
		}
	}
}

// waitForHub returns once the server is really subscribed to Redis, so no test
// publishes an update before anyone is listening.
func (a *testApp) waitForHub() {
	a.t.Helper()
	probe := bson.NewObjectID()
	updates, leave := a.server.hub.Join(probe.Hex())
	defer leave()
	for range 50 {
		if err := a.server.counter.Announce(context.Background(), probe); err != nil {
			a.t.Fatal(err)
		}
		select {
		case <-updates:
			return
		case <-time.After(200 * time.Millisecond):
		}
	}
	a.t.Fatal("the live hub never started")
}

// browser is one visitor, with its own cookies and network address.
type browser struct {
	app  *testApp
	ip   string
	http *http.Client
}

func (a *testApp) browser() *browser {
	ip := fmt.Sprintf("10.%d.%d.%d", mrand.IntN(256), mrand.IntN(256), mrand.IntN(256))
	a.mu.Lock()
	a.ips = append(a.ips, ip)
	a.mu.Unlock()
	jar, err := cookiejar.New(nil)
	if err != nil {
		a.t.Fatal(err)
	}
	return &browser{app: a, ip: ip, http: &http.Client{Jar: jar, Timeout: 30 * time.Second}}
}

type reply struct {
	status int
	body   []byte
}

// code returns the "error.code" field of an error reply.
func (r reply) code() string {
	var out struct {
		Error struct{ Code string }
	}
	_ = json.Unmarshal(r.body, &out)
	return out.Error.Code
}

// send makes one request. It returns errors so goroutines can use it.
func (b *browser) send(method, path, body string, headers map[string]string) (reply, error) {
	req, err := http.NewRequest(method, b.app.http.URL+path, strings.NewReader(body))
	if err != nil {
		return reply{}, err
	}
	req.Header.Set("Origin", testOrigin)
	req.Header.Set("X-Forwarded-For", b.ip)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		if v == "" {
			req.Header.Del(k)
		} else {
			req.Header.Set(k, v)
		}
	}
	res, err := b.http.Do(req)
	if err != nil {
		return reply{}, err
	}
	defer res.Body.Close()
	for _, c := range res.Cookies() {
		if c.Name == sessionCookie && c.Value != "" {
			b.app.mu.Lock()
			b.app.tokens = append(b.app.tokens, c.Value)
			b.app.mu.Unlock()
		}
	}
	data, err := io.ReadAll(res.Body)
	return reply{res.StatusCode, data}, err
}

// call sends a value as JSON (nil sends no body) and returns the reply.
func (b *browser) call(method, path string, body any) reply {
	b.app.t.Helper()
	text := ""
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			b.app.t.Fatal(err)
		}
		text = string(data)
	}
	r, err := b.send(method, path, text, nil)
	if err != nil {
		b.app.t.Fatal(err)
	}
	return r
}

// must is call that also checks the status.
func (b *browser) must(status int, method, path string, body any) reply {
	b.app.t.Helper()
	r := b.call(method, path, body)
	if r.status != status {
		b.app.t.Fatalf("%s %s: status %d, want %d, body %s", method, path, r.status, status, r.body)
	}
	return r
}

// setCookie puts a cookie in the browser before its first request.
func (b *browser) setCookie(name, value string) {
	u, err := url.Parse(b.app.http.URL)
	if err != nil {
		b.app.t.Fatal(err)
	}
	b.http.Jar.SetCookies(u, []*http.Cookie{{Name: name, Value: value, Path: "/"}})
}

func (b *browser) cookie(name string) string {
	u, err := url.Parse(b.app.http.URL)
	if err != nil {
		b.app.t.Fatal(err)
	}
	for _, c := range b.http.Jar.Cookies(u) {
		if c.Name == name {
			return c.Value
		}
	}
	return ""
}

func decode[T any](t *testing.T, r reply) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(r.body, &v); err != nil {
		t.Fatalf("bad JSON %q: %v", r.body, err)
	}
	return v
}

type m = map[string]any

const testPassword = "correct-horse-battery" // test value only

func newEmail() string { return strings.ToLower(access.NewToken()[:10]) + "@example.test" }

// user returns a browser that has signed up.
func (a *testApp) user() *browser {
	a.t.Helper()
	b := a.browser()
	b.must(201, "POST", "/api/auth/signup", m{"name": "Test User", "email": newEmail(), "password": testPassword})
	return b
}

type pollInfo struct {
	Slug   string
	Closed bool
	id     bson.ObjectID
}

// poll creates a poll. Its options get the ids o1, o2 and so on.
func (b *browser) poll(opts ...string) pollInfo {
	b.app.t.Helper()
	if len(opts) == 0 {
		opts = []string{"Yes", "No"}
	}
	r := b.must(201, "POST", "/api/polls", m{"question": "Test question?", "options": opts})
	p := decode[pollInfo](b.app.t, r)
	stored, err := b.app.server.store.PollBySlug(context.Background(), p.Slug)
	if err != nil {
		b.app.t.Fatal(err)
	}
	p.id = stored.ID
	return p
}

func pollPath(p pollInfo, suffix string) string { return "/api/polls/" + p.Slug + suffix }

func (b *browser) vote(p pollInfo, option string) {
	b.app.t.Helper()
	b.must(201, "POST", pollPath(p, "/vote"), m{"optionId": option})
}

func (b *browser) guess(p pollInfo, percent any) {
	b.app.t.Helper()
	b.must(200, "POST", pollPath(p, "/guess"), m{"percent": percent})
}

type optionResult struct {
	ID       string
	Votes    int
	Guesses  int
	Expected *float64
}

type results struct {
	Version int64
	Total   int
	Options []optionResult
}

type pollPage struct {
	Poll    pollInfo
	Results results
	Vote    *struct {
		OptionID string
		Guess    *int
		Done     bool
	}
	Mine bool
}

// page reads the poll the way the website does.
func (b *browser) page(p pollInfo) pollPage {
	b.app.t.Helper()
	return decode[pollPage](b.app.t, b.must(200, "GET", pollPath(p, ""), nil))
}

// counts reads the raw totals hash from Redis.
func (a *testApp) counts(p pollInfo) map[string]string {
	a.t.Helper()
	v, err := a.rdb.HGetAll(context.Background(), "trustflo:{"+p.id.Hex()+"}:counts").Result()
	if err != nil {
		a.t.Fatal(err)
	}
	return v
}

// storedVotes counts votes in MongoDB; extra narrows the search.
func (a *testApp) storedVotes(p pollInfo, extra bson.M) int {
	a.t.Helper()
	filter := bson.M{"pollId": p.id}
	for k, v := range extra {
		filter[k] = v
	}
	n, err := a.db.Collection("votes").CountDocuments(context.Background(), filter)
	if err != nil {
		a.t.Fatal(err)
	}
	return int(n)
}

// dropCounts deletes a poll's totals, as if Redis had been cleared.
func (a *testApp) dropCounts(p pollInfo) {
	a.t.Helper()
	id := p.id.Hex()
	n, err := a.rdb.Del(context.Background(), "trustflo:{"+id+"}:counts", "trustflo:{"+id+"}:seen").Result()
	if err != nil || n == 0 {
		a.t.Fatalf("delete totals: removed %d keys, err %v", n, err)
	}
}

// together runs fn n times, all released at the same moment.
func together(n int, fn func(i int)) {
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			fn(i)
		}()
	}
	close(start)
	wg.Wait()
}

// encodeJSON is used where a body is built inside a goroutine.
func encodeJSON(v any) string {
	var buf bytes.Buffer
	_ = json.NewEncoder(&buf).Encode(v)
	return buf.String()
}

func (b *browser) loggedIn() bool {
	b.app.t.Helper()
	r := b.must(200, "GET", "/api/auth/me", nil)
	return decode[struct{ User *struct{ Email string } }](b.app.t, r).User != nil
}

func (b *browser) mustBeLoggedIn() {
	b.app.t.Helper()
	if !b.loggedIn() {
		b.app.t.Error("expected to be logged in")
	}
}

func (b *browser) mustBeLoggedOut() {
	b.app.t.Helper()
	if b.loggedIn() {
		b.app.t.Error("expected to be logged out")
	}
}
