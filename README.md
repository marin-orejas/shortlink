# Shortlink

![Status: active](https://img.shields.io/badge/status-active-1a7f37?style=flat-square)
[![License](https://img.shields.io/github/license/marin-orejas/shortlink?style=flat-square)](LICENSE)

URL shortener in Go and PostgreSQL, with Prometheus metrics for an availability SLO in a k3s homelab.
It is built for the k3s cluster in my [homelab](https://github.com/marin-orejas/homelab) repository.

```mermaid
flowchart LR
    PR[Pull request] --> CI[test and image]
    CI --> Main[main]
    Main --> GHCR[GHCR image]
    GHCR --> Argo[Argo CD in k3s]
    Argo --> App[shortlink :8080]
    App --> DB[(PostgreSQL)]
    Prom[Prometheus] --> App
```

## Highlights

- A 17 MB distroless image runs as UID 65532 on a read-only root filesystem.
- Every push to main publishes 2 image tags to GHCR, and only after the tests pass.
- A database error always returns a 5xx and never a 404, so outages show up in the error metrics.
- Codes have 7 characters from 62, which gives 3,521,614,606,208 possible codes.
- On SIGTERM the server finishes open requests within 10 s and exits with code 0.

## API

All endpoints listen on port 8080. A URL must use http or https, have a host and be at most 2,048 characters.

| Request | Answer | Errors |
|---|---|---|
| `POST /api/links` with `{"url": "https://example.com/a"}` | 201 with `{"code": "Ab3xY9q"}` | 400 for a bad URL, 413 over 4 KiB, 500 for a database error |
| `GET /{code}` | 302 to the stored URL | 404 for an unknown code, 500 for a database error |
| `GET /healthz` | 200 with `ok` | None |
| `GET /metrics` | Prometheus text format | None |

## Metrics

Only the create and redirect handlers are counted. `/healthz` never checks the database, so a database outage shows up as 5xx answers.

| Metric | Labels | Use |
|---|---|---|
| `http_requests_total` | `handler`, `code` | Share of answers that are not 5xx |
| `http_request_duration_seconds` | `handler` | Latency histogram with the default buckets |

## Storage

The app creates its table at start and exits if that fails within 10 s.

| Property | Value |
|---|---|
| Connection | `DATABASE_URL`, read only from the environment |
| Table | `links` with `code`, `url` and `created_at` |
| Code | 7 characters from `0-9A-Za-z`, drawn with `crypto/rand` |
| Collision | A new code, at most 3 tries |

## Delivery

Main only takes squash merges of pull requests where test and image passed.

| Stage | What happens |
|---|---|
| test | gofmt, go vet and the race detector against PostgreSQL 18 |
| image | Docker build on every run, push to GHCR only from main |
| Tags | `main` and `sha-<commit SHA>` on `ghcr.io/marin-orejas/shortlink` |
| Runtime | Distroless `static-debian13:nonroot`, logs as JSON on stdout |

## Tech stack

| Layer | Tools |
|---|---|
| Database | PostgreSQL 18, pgx |
| Backend | Go, net/http |
| Metrics | Prometheus client_golang |
| Image | Docker, distroless |
| CI | GitHub Actions, GHCR |
| Deployment | k3s, Argo CD |

## Run locally

Requires Go 1.27 and Podman.

1. Start PostgreSQL:
   ```bash
   podman run --rm -d --name shortlink-pg -p 5432:5432 -e POSTGRES_HOST_AUTH_METHOD=trust docker.io/library/postgres:18
   ```
2. Run the tests against it:
   ```bash
   TEST_DATABASE_URL='postgres://postgres@localhost:5432/postgres?sslmode=disable' go test -race ./...
   ```
3. Start the app on `http://localhost:8080`:
   ```bash
   DATABASE_URL='postgres://postgres@localhost:5432/postgres?sslmode=disable' go run .
   ```
4. Create a link, then open `http://localhost:8080/` with the returned code:
   ```bash
   curl -s -X POST localhost:8080/api/links -d '{"url":"https://example.com/a"}'
   ```

## Roadmap

| Topic | Status |
|---|---|
| Service, metrics and image | done |
| Deployment in the homelab with Renovate and NetworkPolicies | planned |
| Availability SLO with burn-rate alerts | planned |

## License

MIT, see [LICENSE](LICENSE).
