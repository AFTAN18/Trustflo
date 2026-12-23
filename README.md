# Trustflo

**A live poll that shows what a room thinks, and what it wrongly assumed.**

People often stay quiet because they believe they're the only one. A normal poll counts opinions but misses that
belief. Trustflo asks one more question: *how many people do you think agree with you?*

> 71% chose "Yes, I have". They thought only 27% would.

**[Try it live at trustflo.aftanfaiz.in](https://trustflo.aftanfaiz.in)**

The server sleeps when nobody is using it, so the first visit may take up to a minute.

## How it works

1. **Create** a poll and share it by link or QR code.
2. **Vote** without an account.
3. **Guess** what share of the room agrees with you, or skip it.
4. **See the reveal**: your guess beside the real number, which keeps moving as others vote.
5. **Watch the room** on the live results page. No refresh needed.

Reviewing alone? **Try a live room** on the home page opens a private poll with a simulated crowd, and
there are two more questions further down the page. They're clearly labelled, and their votes go through the same code as real ones.

## Built with

| | Used for |
|---|---|
| **React**, TypeScript, Vite | The interface, including the hero animation drawn on a canvas |
| **Go**, Gin | API, validation, permissions and the WebSocket hub |
| **MongoDB** | The permanent record of accounts, polls and votes |
| **Redis** | Live totals, messages between servers, sessions and rate limits |

```
React ── vote ──> Go ── 1. save ───────────────> MongoDB
  ^                └─── 2. count and publish ──> Redis
  │                                                │
  └────── live results ─── Go <─── every change ───┘
```

## Run it locally

The quickest way uses [Docker](https://docs.docker.com/get-docker/), which starts the Go server, MongoDB and Redis
together. You also need [Node.js 22+](https://nodejs.org).

```sh
git clone https://github.com/AFTAN18/Trustflo.git
cd Trustflo
docker compose up --build -d
cd frontend
npm install
npm run dev
```

Open <http://localhost:5173>. The local setup needs no keys or accounts.

### Without Docker

If you already have Go 1.27, MongoDB and Redis running, start the server yourself. It reads the variables listed in
[backend/.env.example](backend/.env.example) from the environment.

```sh
cd backend
export MONGODB_URI=mongodb://localhost:27017
export REDIS_URL=redis://localhost:6379/0
export VOTER_SECRET=$(openssl rand -base64 48)
export SECURE_COOKIES=false
go run ./cmd/server
```

Then start the site with the last three commands above.

## Tests

```sh
# Backend, against real MongoDB and Redis
cd backend
export TEST_MONGODB_URI=mongodb://localhost:27017 TEST_REDIS_URL=redis://localhost:6379/0
go test ./...

# Frontend
cd frontend
npm run lint && npm run typecheck && npm test
```

They include 100 simultaneous votes from one person (one counts), Redis losing its data mid-poll (no votes lost), and
WebSocket updates. GitHub Actions runs everything on each push, and the backend deploys only if it all passes.

## Key decisions

**Votes are saved in MongoDB before Redis counts them.** If Redis fails, no vote is lost and the totals can be rebuilt.

**The database prevents double voting.** A unique index lets only one vote through, even when requests arrive together.

**Counting is safe to repeat.** One Redis script counts each vote ID once and announces it, so retries can't inflate a
result.

**Live messages carry full totals and a version.** A browser that drops out simply catches up when it reconnects.

**Guesses stay private.** An answer's average guess appears only after five people have guessed.

**Voters don't sign up.** A random cookie identifies them. Someone who clears it can vote again, which we accept for
quick, open polls. Limiting by IP address would block a classroom sharing one connection.

The reasoning and trade-offs are in [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Project layout

```
backend/
  cmd/server/        Starts the server
  internal/api/      Routes, validation and WebSocket connections
  internal/live/     Redis totals and broadcasting
  internal/store/    MongoDB
  internal/access/   Sessions and rate limits
frontend/
  src/room/          The hero animation
  src/pages/         One file per page
  src/components/    Shared pieces
  src/lib/           API client, live updates and calculations
docs/
```

## Documentation

- [Architecture](docs/ARCHITECTURE.md): how a vote travels, and why
- [API reference](docs/API.md)
- [Design](docs/DESIGN.md): the idea behind the look
- [Deployment](docs/DEPLOYMENT.md)
- [Plan](docs/PLAN.md) and the [original brief](docs/GUVI-developer-internship-v3.pdf)
