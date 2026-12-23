# Trustflo plan

> **See what the room really thinks.**

Trustflo is a live poll that shows a group the gap between what it thinks and what it assumes.

Status: in progress.

## 1. The idea

People often stay quiet because they assume they are the only one who disagrees. A normal poll counts opinions
but misses that assumption. Trustflo measures both.

1. **Answer privately.** The voter's own screen hides results until they finish.
2. **Guess the room.** "What % agree with you?" This can be skipped.
3. **Get the reveal.** "You guessed 25%. It's actually 78%." It keeps updating as more people vote.
4. **Watch the room.** The results page updates live for everyone, from the first vote.

### Rules

- The vote is saved at step 1, so skipping the guess never loses a vote.
- Gaps are shown per option, which works for any number of options:
  "People who chose B expected 20% to agree. It was 45%."
- A gap appears only after 5 guesses for that option, so one person's guess isn't exposed.
- Vote counts are always live.
- The results page is public, so a voter could look there first. We say this openly.

### Demo room

A reviewer will probably open the link alone, and a reveal with one voter is dull. The demo room lets them vote
alongside a simulated crowd. It is clearly labelled as simulated and never mixed with real polls.

## 2. Scope

**Must have**

- Sign up, log in, log out
- Create, view, close and delete your own polls
- Share by link and QR code
- Vote without an account
- Live results without a refresh
- Guess, reveal and demo room
- Public deployment, README and video

**Then**

- Presenter view for a big screen
- Auto-close timer
- Hero scroll animation

**Backup, only after everything above is finished**

1. EVM-style voting screen
2. Vote receipts and a tamper-evident ledger
3. Tamil and Hindi polls, with AI-assisted translation the creator approves
4. Two-round opinion shift

## 3. Architecture

```
React  --vote / guess-->  Go (Gin)  --1. save---------------------->  MongoDB
  ^                          |
  |                          +--2. Lua: count + publish-->  Redis
  |                                                            |
  +------WebSocket------  Go hub  <--------pub/sub-------------+
```

| Part | Its job |
|---|---|
| **MongoDB** | Permanent record of users, polls, votes and guesses. A unique index on poll + voter blocks duplicate votes. |
| **Redis** | Live vote counts, guess totals, broadcasts and rate limits. |
| **Go** | Validation, login, permissions, counting rules and WebSocket hub. |
| **React** | Creating, voting, reveal and live results. |

### Key decisions

| Decision | Why |
|---|---|
| Save to MongoDB before counting in Redis | A Redis failure can't lose a vote. Counts can be rebuilt. |
| One Lua script counts and publishes | It happens as one step and ignores repeats, so retries are safe. |
| Group broadcasts, about 10 a second at most | A burst of votes doesn't flood browsers. |
| Full snapshot on connect, then numbered updates | A reconnecting browser can tell if it missed something. |
| React on Vercel, Go on an always-running host | Vercel suits the static site. The Go hub holds open WebSocket connections and a Redis subscription, so it needs a long-lived process. |
| Vercel forwards `/api` to Go | The browser sees one address, which avoids cross-site cookie problems. Only the public results WebSocket connects to Go directly. |
| Random HttpOnly cookie identifies a voter | No sign-up for voters. Clearing cookies allows another vote, and we say so. |
| Rate limit by IP, never one vote per IP | A classroom on one Wi-Fi network must still work. |

## 4. CI/CD

GitHub Actions runs on every pull request and every push to `main`.

| Check | What it does |
|---|---|
| Backend | Formatting, `go vet`, and tests with the race detector against real MongoDB and Redis containers |
| Frontend | Lint, type check, tests and production build |
| Security | Known-vulnerability scan for Go and npm packages |
| Image | Builds the production Docker image |

Deployment runs only from `main`, only after every check passes. It then calls the live health check and fails
visibly if the site is down. Secrets stay in GitHub and the host, never in the repository.

## 5. Git rules

- `main` always works. Work happens on short branches such as `feat/live-results`.
- One logical change per commit.
- Short, professional messages: `type: summary`, ideally under 50 characters.

```
chore: scaffold backend
feat: add poll creation
fix: prevent duplicate votes
test: cover concurrent voting
ci: add backend checks
```

## 6. Build order

Each stage ends with something that works and is deployed.

1. **Foundation:** folders, health check, Docker, CI, first deployment
2. **Core poll:** login, create, share, vote, live results
3. **Guess and reveal**, including the demo room
4. **Reliability:** race tests, reconnecting, rebuilding counts, rate limits, load test
5. **Polish:** design system, hero scroll, presenter view, mobile, accessibility
6. **Submission:** README, public repository, live link, 3-5 minute video

## 7. How we'll know it works

- 100 simultaneous requests from one voter record exactly one vote.
- After a load test, MongoDB and Redis totals match.
- Clearing Redis during a poll loses no votes.
- Two browsers on different networks update without a refresh.
- The site is usable on a phone, by keyboard, and with animations turned off.

## 8. Hosting limits

- **Render free** (backend) sleeps after 15 idle minutes and takes about a minute to wake. Use an always-on server for review.
- **Upstash Redis free** allows 500,000 commands a month, so nothing should check Redis on a constant timer.
- **MongoDB Atlas free** allows 100 operations a second, which limits vote bursts.

## 9. Interview questions to prepare

1. Why use both MongoDB and Redis?
2. What happens if the server crashes between saving a vote and counting it?
3. How are two simultaneous votes from one person handled?
4. Why WebSocket, and what happens when a connection drops?
5. What does the guess tell you that a normal poll can't?
6. How would this run on several servers?

## Sources

- [Pluralistic ignorance (Simply Psychology)](https://www.simplypsychology.org/pluralistic-ignorance.html)
- [Misperceived social norms (American Economic Review, 2020)](https://www.aeaweb.org/doi/10.1257/aer.20180975)
- [Social conformity and the brain (Neuron, 2009)](https://pubmed.ncbi.nlm.nih.gov/19146819/), and a [later study questioning the mechanism](https://pmc.ncbi.nlm.nih.gov/articles/PMC7927302)
- [Better wisdom from crowds (MIT, 2017)](https://news.mit.edu/2017/algorithm-better-wisdom-crowds-0125)
- [Render: free services and WebSocket activity](https://render.com/changelog/free-web-services-now-remain-active-while-receiving-websocket-messages.md)
- [Upstash Redis billing](https://upstash.com/docs/redis/overall/billing)
- [MongoDB Atlas free cluster limits](https://mongodb.com/docs/atlas/reference/free-shared-limitations/)
