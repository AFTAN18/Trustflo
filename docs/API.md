# Trustflo API
This page describes the HTTP and WebSocket API in `backend/internal/api`.
Bodies are JSON. Times are RFC 3339 strings. URLs have no version prefix.

## Login and voter identity

The session cookie `trustflo_session` is set by signup and login. It holds a random token, and the server stores only its SHA-256 hash in Redis, with the user ID as the value, for 7 days.

The voter cookie `trustflo_voter` holds a random token set on the first vote and kept for 365 days. Votes store an HMAC of the poll ID and this token, keyed with `VOTER_SECRET`, so one browser votes once per poll and votes cannot be linked across polls.

Both cookies are `HttpOnly`, `SameSite=Lax` and `Path=/`. `Secure` is set unless `SECURE_COOKIES=false`. The session cookie has `Max-Age=604800` and the voter cookie has `Max-Age=31536000`.

## Errors

Every error uses this body. Clients should read `code`, since `message` can change.
```json
{"error": {"code": "poll_not_found", "message": "This poll doesn't exist or was deleted."}}
```
Checks run in this order: origin, login, rate limit, body format, then the poll lookup and poll rules.

| Status | Code | When |
|---|---|---|
| 400 | `invalid_json` | Body is not valid JSON, has an unknown field, has data after the object, or is over 16 KiB. |
| 401 | `login_required` | Route needs a session cookie that is missing or expired. |
| 403 | `bad_origin` | Non-GET request whose `Origin` is not in `ALLOWED_ORIGINS`. |
| 404 | `not_found` | No route matches the path. |
| 415 | `json_required` | Route reads a body and Content-Type is not `application/json`. |
| 429 | `too_many_requests` | Rate limit for this route and IP is used up. |
| 500 | `server_error` | MongoDB or Redis failed. |

## Rate limits

Limits are per IP in a fixed window that starts with the first request. The IP is the connecting address, or the `X-Forwarded-For` entry added by a proxy when `PROXY_HOPS` is set. If Redis is down, the limit is skipped.

## Endpoints

| Method | Path | Login | Rate limit | Purpose |
|---|---|---|---|---|
| GET | `/healthz` | No | None | Confirms the process runs. |
| GET | `/readyz` | No | None | Checks MongoDB and Redis. |
| POST | `/api/auth/signup` | No | 10 per hour | Create an account and log in. |
| POST | `/api/auth/login` | No | 20 per 15 minutes | Log in. |
| POST | `/api/auth/logout` | No | None | Log out. |
| GET | `/api/auth/me` | No | None | Current user, or null. |
| GET | `/api/polls` | Yes | None | List polls the user owns. |
| POST | `/api/polls` | Yes | 60 per hour | Create a poll. |
| GET | `/api/polls/:slug` | No | None | Poll, results and this browser's vote. |
| POST | `/api/polls/:slug/close` | Yes, owner | None | Close a poll to new votes. |
| DELETE | `/api/polls/:slug` | Yes, owner | None | Delete a poll. |
| GET | `/api/polls/:slug/live` | No | 300 connections per minute | WebSocket with live results. |
| POST | `/api/polls/:slug/vote` | No | 300 per minute, shared with guess | Cast one vote. |
| POST | `/api/polls/:slug/guess` | No, needs a vote | 300 per minute, shared with vote | Guess the percent who agree. |
| POST | `/api/demo` | No | 30 per hour | Create a demo poll with simulated votes. |

## Shared objects

Poll object. `closed` is true when the owner closed the poll or `closesAt` has passed.
```json
{"slug": "Xk3ab9QeLm2Z", "question": "Pizza or tacos?", "options": [{"id": "o1", "text": "Pizza"}, {"id": "o2", "text": "Tacos"}], "demo": false, "closed": false, "closesAt": null, "createdAt": "2026-12-23T10:00:00Z"}
```
Results object. It lists every option in poll order, including options with no votes.
```json
{"version": 1734948000123, "total": 8, "options": [{"id": "o1", "votes": 6, "guesses": 5, "expected": 62.3}, {"id": "o2", "votes": 2, "guesses": 0, "expected": null}]}
```
- `total` is the number of votes. `votes` counts votes for one option.
- `guesses` counts numeric guesses only. A skip is not counted.
- `expected` is the average numeric guess for that option. It is null until 5 numeric guesses exist.
- `version` goes up by one for each counted vote or guess. A rebuilt count starts from a millisecond timestamp. Compare versions only to see which is newer.

Vote object. `guess` is null before a guess or after a skip. `done` is true after a guess or a skip.
```json
{"optionId": "o1", "guess": null, "done": false}
```

## GET /healthz

Returns 200 while the process runs. It does not check MongoDB or Redis.
```json
{"status": "ok"}
```

## GET /readyz

Checks MongoDB and Redis, each with a 3 second timeout. Returns 200 when both answer, or 503 when either does not.

200: `{"mongodb": "ok", "redis": "ok", "commit": "9f2c1ab"}`

503: `{"mongodb": "down", "redis": "ok", "commit": "9f2c1ab"}`

`commit` comes from `GIT_COMMIT`, or from `RENDER_GIT_COMMIT` if that is empty. It is an empty string when neither is set.

## POST /api/auth/signup

Request:
```json
{"name": "Ada Lovelace", "email": "ada@example.com", "password": "a long passphrase"}
```
- `name`: 1 to 60 characters, after spaces are collapsed and control characters are removed.
- `email`: a plain address, stored in lower case, at most 254 characters.
- `password`: at least 8 characters and at most 72 bytes.

Response 201, with the session cookie set:
```json
{"name": "Ada Lovelace", "email": "ada@example.com"}
```
Errors:
- 400 `invalid_name`: name is empty or longer than 60 characters.
- 400 `invalid_email`: email is not a plain address or is longer than 254 characters.
- 400 `invalid_password`: password is shorter than 8 characters or longer than 72 bytes.
- 409 `email_taken`: an account with this email exists.

## POST /api/auth/login

Request:
```json
{"email": "ada@example.com", "password": "a long passphrase"}
```
Response 200, with the session cookie set. The body is the same as signup.

Errors:
- 401 `wrong_login`: unknown email, wrong password, or malformed email. All three give the same response.

## POST /api/auth/logout

No request body. Response 204 with no body. The server deletes the session in Redis and expires the cookie. It works without a session.

Errors: shared only.

## GET /api/auth/me

No login is needed. The response is 200 for visitors too.

Logged in: `{"user": {"name": "Ada Lovelace", "email": "ada@example.com"}}`

Not logged in: `{"user": null}`

If MongoDB or Redis fails, it returns 500 `server_error`.

## GET /api/polls

Response 200. Lists the polls the user owns. Each poll object also has `total`, the vote count.
```json
{"polls": [{"slug": "Xk3ab9QeLm2Z", "question": "Pizza or tacos?", "options": [{"id": "o1", "text": "Pizza"}, {"id": "o2", "text": "Tacos"}], "demo": false, "closed": false, "closesAt": null, "createdAt": "2026-12-23T10:00:00Z", "total": 8}]}
```
Errors: shared only (`login_required`, `server_error`).

## POST /api/polls

Request:
```json
{"question": "Pizza or tacos?", "options": ["Pizza", "Tacos"], "closesAt": "2026-12-30T18:00:00Z"}
```
- `question`: 1 to 200 characters.
- `options`: 2 to 6 items, each 1 to 80 characters. Items must differ, ignoring case. IDs are `o1`, `o2`, and so on.
- `closesAt`: optional. Null or missing means no closing time. Otherwise it must be 1 minute to 30 days from now.

Response 201, with the poll object.

Errors:
- 400 `invalid_poll`: any rule above is broken.

## GET /api/polls/:slug

No login. Response 200:
```json
{"poll": {"slug": "Xk3ab9QeLm2Z", "question": "Pizza or tacos?", "options": [{"id": "o1", "text": "Pizza"}], "demo": false, "closed": false, "closesAt": null, "createdAt": "2026-12-23T10:00:00Z"}, "results": {"version": 1734948000123, "total": 0, "options": [{"id": "o1", "votes": 0, "guesses": 0, "expected": null}]}, "vote": null, "mine": false}
```
- `vote` is this browser's vote object, or null.
- `mine` is true when the logged-in user owns the poll.

Errors:
- 404 `poll_not_found`: the poll does not exist or was deleted.

## POST /api/polls/:slug/close

Login needed, and the user must own the poll. No request body. Response 204. Live clients get a new results message with `closed` set to true.

Errors:
- 403 `not_owner`: the user does not own the poll.
- 404 `poll_not_found`: the poll does not exist or was deleted.

## DELETE /api/polls/:slug

Login needed, and the user must own the poll. Response 204. The poll and its live totals are removed. Live clients get `{"type": "deleted"}`.

Errors:
- 403 `not_owner`: the user does not own the poll.
- 404 `poll_not_found`: the poll does not exist or was deleted.

## POST /api/polls/:slug/vote

No login. Request:
```json
{"optionId": "o1"}
```
Response 201, with the vote object. If the browser has no valid voter cookie, the server sets a new one.
```json
{"optionId": "o1", "guess": null, "done": false}
```
Errors:
- 400 `invalid_option`: `optionId` is not an option of this poll.
- 404 `poll_not_found`: the poll does not exist or was deleted.
- 409 `poll_closed`: the poll is closed.
- 409 `already_voted`: this browser already voted. The body also holds the first vote:

```json
{"error": {"code": "already_voted", "message": "You've already voted in this poll."}, "vote": {"optionId": "o1", "guess": null, "done": false}}
```

## POST /api/polls/:slug/guess

No login, but the browser must have voted in this poll. Request:
```json
{"percent": 40}
```
`percent` is a whole number from 0 to 100. Send `null` to skip. A missing `percent` also skips. A fraction such as `40.5` gets 400 `invalid_json`.

Response 200, with the vote object. `done` is true. `guess` is null after a skip.
```json
{"optionId": "o1", "guess": 40, "done": true}
```
Errors:
- 400 `invalid_guess`: `percent` is below 0 or above 100. This check runs before the poll lookup.
- 404 `poll_not_found`: the poll does not exist or was deleted.
- 409 `poll_closed`: the poll is closed.
- 409 `vote_first`: the browser has no voter cookie, or no vote in this poll.
- 409 `already_guessed`: a guess or skip is already saved for this vote.

## POST /api/demo

No login and no request body. Choose a room with `?room=`:

| Room | Shows |
|---|---|
| `quiet` (default) | A majority whose members expect to be alone |
| `phone` | A minority whose members expect to be the majority |
| `learn` | Four answers and no majority |

Response 201, with a poll object where `demo` is true and `closesAt` is null. The poll expires one hour after creation. The server then adds 56 simulated votes in the background. The first 14 are added at once and the rest 0.4 to 1.3 seconds apart.

Errors:
- 400 `invalid_room`: no demo room has this name.
- 429 `too_many_requests`: the demo limit is used up.
- 503 `demo_busy`: 10 demos are already running in this server process.

## GET /api/polls/:slug/live

WebSocket. No login. Browsers must connect from an origin in `ALLOWED_ORIGINS`. Other origins are refused during the handshake. Before the upgrade, the route can return 404 `poll_not_found` or 429 `too_many_requests` as normal JSON.

Results message. Sent on connect and after each change. Changes within 100 ms are sent together. A slow client gets only the newest message.
```json
{"type": "results", "closed": false, "results": {"version": 1734948000123, "total": 8, "options": [{"id": "o1", "votes": 6, "guesses": 5, "expected": 62.3}]}}
```
Deleted message. Sent when the poll no longer exists. The server does not close the connection, so the client should.
```json
{"type": "deleted"}
```
Heartbeat. The server reads client messages of up to 64 bytes and ignores them. A larger message closes the connection. The server closes the connection after 70 seconds with no client message. Browsers send a short message every 25 seconds.

Shutdown. The server sends close code 1001 with the reason `server restarting`.
