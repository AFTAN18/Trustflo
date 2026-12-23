# Architecture

## One vote, step by step

```mermaid
sequenceDiagram
    participant V as Voter's browser
    participant G as Go API
    participant M as MongoDB
    participant R as Redis
    participant S as Everyone watching

    V->>G: POST /vote
    G->>M: Insert vote
    Note over M: Unique index on poll + voter<br/>rejects a second vote
    G->>R: Run Lua script
    Note over R: Count it once and<br/>publish the poll ID, in one step
    G-->>V: 201 Created
    R-->>G: Message to every Go server
    Note over G: Wait 100 ms to group a burst
    G->>R: Read totals
    G-->>S: New results over WebSocket
```

## What each part does

| Part | Job | If it fails |
|---|---|---|
| **MongoDB** | The permanent record: accounts, polls, votes, guesses | Voting stops with a clear error. Nothing is half-saved. |
| **Redis** | Live totals, messages between servers, login sessions, rate limits | Votes are still saved in MongoDB and counting is retried. Logins and live updates pause. |
| **Go (Gin)** | Validation, permissions, voting rules, WebSocket hub | Browsers reconnect by themselves and get a full snapshot. |
| **React** | Creating, voting, the reveal and live results | |

## Decisions

### Save first, count second

A vote is written to MongoDB before Redis counts it. The opposite order could show a vote that was never saved.
The cost is a small gap: the server could stop after saving and before counting. Three things close it:

- A failed count is retried in the background.
- On start, the server compares open polls with MongoDB and counts anything missing.
- If the totals disappear from Redis, the next read or vote rebuilds them from MongoDB.

### Counting is safe to repeat

Retries are only safe if counting twice does nothing. A Lua script adds the vote's ID to a Redis set, and only
increases the totals if the ID is new. Redis runs the script as one step, so no other request can get in between.

### One vote each

A unique MongoDB index on poll and voter decides, not a check in code. Two simultaneous requests would both pass a
"has this person voted?" check, but only one insert can succeed.

A voter is a random value in an HttpOnly cookie. MongoDB stores only a keyed hash of it, different for every poll, so
stored votes can't be matched across polls.

**Limit:** someone who clears cookies or switches browser can vote again. Stopping that needs voter accounts, which
would defeat a quick poll. We don't limit by IP address, because a whole classroom can share one.

### WebSocket messages

Each message holds complete totals and a version number, not a "+1". Losing one does no harm, and a browser ignores any
that arrive out of order. The server joins the room before reading the first snapshot, so no vote falls in between.

Results go out at most 10 times a second per poll. A slow browser gets only the newest one and can't hold others up.

### Protecting the guess

The reveal only means something if you guess before seeing the answer, so:

- Your own voting screen hides results until you guess or skip.
- A guess can be made once.
- The average guess for an answer appears only after 5 people have guessed. With one, it would expose that person.

The results page is public, so a determined voter can look there first. The API also returns totals to someone who
hasn't voted yet. We chose live public results over enforcing this.

### One address for the browser

Vercel serves the site and forwards `/api` to the Go server. The browser sees one address, so login cookies can stay
`SameSite=Lax` with no cross-site exceptions. Only the public results WebSocket connects to Go directly, and it needs
no cookie.

The Go server runs on Render rather than Vercel because it holds connections open and listens to Redis all the time.

## Security

- Passwords are hashed with bcrypt. Login takes about as long for an unknown email as for a wrong password.
- Session tokens are random and stored in Redis only as hashes. Logging out deletes them.
- Changes from another website are refused by checking the request's origin, as well as by the cookie setting.
- Only a poll's owner can close or delete it. The database query itself includes the owner.
- Request bodies are limited to 16 KB, unknown fields are rejected and all text is validated on the server.
- Login, sign-up, voting and demo rooms are rate limited.
- Secrets come from the environment and are never committed.

## What would change at larger scale

- **More servers:** nothing. Every server hears about every vote through Redis.
- **Very large polls:** rebuilding reads all votes at once. We would total them inside MongoDB instead.
- **Many open polls:** the check on start covers the newest 200 open polls. It would move to a scheduled job.
