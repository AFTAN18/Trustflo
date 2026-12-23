# Deployment

| Part | Host |
|---|---|
| React site | Vercel |
| Go server | Render, from [render.yaml](../render.yaml) |
| MongoDB | MongoDB Atlas |
| Redis | Upstash |

## 1. Databases

- **Atlas:** create a cluster and a database user limited to the `trustflo` database. Copy the connection string.
  Allow access from Render's outbound addresses.
- **Upstash:** create a Redis database in the same region as the server. Copy the `rediss://` address.

## 2. Go server on Render

Create a Blueprint from this repository and fill in:

| Variable | Value |
|---|---|
| `MONGODB_URI` | The Atlas connection string |
| `REDIS_URL` | The Upstash `rediss://` address |
| `ALLOWED_ORIGINS` | The site's address, such as `https://trustflo-live.vercel.app` |
| `SITE_PROXY_SECRET` | A random value of at least 32 characters. Vercel needs the same one. |

`PROXY_HOPS` is 3 because Render's own proxies add three entries to `X-Forwarded-For`. Requests through the site carry one
more, and `SITE_PROXY_SECRET` is how the server recognises them. A visitor can't pick the address that rate limits see.

Render generates `VOTER_SECRET`. Changing it later lets people vote again in existing polls.

Check that `/readyz` reports `ok` for both databases.

## 3. Site on Vercel

Import the repository with `frontend` as the root directory.

- `frontend/vercel.json` forwards `/api` to the Go server.
- Set `SITE_PROXY_SECRET` to the same value as on Render.
- Set `VITE_LIVE_URL` to the Go server's address, such as `https://trustflo-api.onrender.com`.

## 4. Automatic deploys

In the GitHub repository settings, add:

- Secret `BACKEND_DEPLOY_HOOK_URL`: Render's deploy hook
- Variable `BACKEND_URL`: the Go server's address

A push to `main` then deploys the backend only after every check passes. The workflow waits until `/readyz` reports the
new commit, so an old version that is still running can't pass as the new one.

## Known limit

Render's free plan sleeps after 15 minutes without traffic, and the next visit waits about a minute. Use a paid
instance while the project is being reviewed.
