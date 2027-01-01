# Catalogue Prometheus Metrics Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Expose Prometheus metrics on catalogue `GET /metrics` so the service can be scraped.

**Architecture:** Add the official Prometheus Go client to the existing Gin app. Serve `/metrics` on port 8002 with default Go/process collectors, and record HTTP request count and latency for business routes. Provide a ServiceMonitor that lets the current kube-prometheus-stack install scrape catalogue in `roboshop`.

**Tech Stack:** Go 1.22, Gin, `github.com/prometheus/client_golang`, Kubernetes ServiceMonitor

**Spec:** `docs/superpowers/specs/2027-01-01-catalogue-prometheus-metrics-design.md`

## Global Constraints

- Serve Prometheus text exposition at `GET /metrics` on the existing catalogue HTTP port `8002`.
- Export default Go runtime and process metrics.
- Export HTTP request count and latency labeled by method, route, and status.
- Keep `/health` probes working, and keep probe traffic out of the HTTP request metrics.
- Catalogue is Go 1.22 with Gin, listening on `PORT` (default `8002`).
- Use route templates such as `/products/:id`, not raw URLs.
- Skip `/health` and `/metrics` in the HTTP middleware.
- Metric names: `http_requests_total` and `http_request_duration_seconds`.
- ServiceMonitor lives in `monitoring`, carries label `release: kube-prometheus-stack`, selects Service `app: catalogue` in namespace `roboshop`, scrapes port `http` path `/metrics`.

## Review Focus

- `GET /products/search` with no `q` returns 400 and must still be counted under route `/products/search`.
- `GET /products/123` must use route label `/products/:id`, not `/products/123`.
- Repeated `/health` probes must leave `http_requests_total` unchanged.
- Scraping `/metrics` itself must not increment `http_requests_total`.
- An unknown path must not create a high-cardinality raw-URL series; unmatched routes use route label `unmatched`.

---

### Task 1: `/metrics` exposition and HTTP middleware

**Files:**
- Create: `metrics.go`
- Create: `metrics_test.go`
- Modify: `main.go`
- Modify: `go.mod`
- Create: `go.sum`

**Interfaces:**
- Consumes: existing Gin routes in `main.go`
- Produces: `func newRouter() *gin.Engine` used by `main` and tests; `GET /metrics`; middleware recording `http_requests_total` and `http_request_duration_seconds`

- [ ] **Step 1: Write the failing tests**

Create `metrics_test.go` with Gin test mode and `httptest`. Tests must not require MySQL: `/health`, `/metrics`, and `/products/search` with no `q` do not query the database.

```go
func TestMetricsEndpointReturnsPrometheusText(t *testing.T)
func TestHealthDoesNotIncrementHTTPMetrics(t *testing.T)
func TestSearchWithoutQueryIncrementsHTTPMetrics(t *testing.T)
func TestMetricsScrapeDoesNotIncrementHTTPMetrics(t *testing.T)
func TestUnmatchedRouteUsesUnmatchedLabel(t *testing.T)
```

Assertions:
- `TestMetricsEndpointReturnsPrometheusText`: `GET /metrics` status 200, body contains `go_goroutines` and `http_requests_total` is allowed to be absent until a counted request, body contains `process_` or `go_gc`.
- `TestHealthDoesNotIncrementHTTPMetrics`: after `GET /health`, `/metrics` body does not contain `route="/health"`.
- `TestSearchWithoutQueryIncrementsHTTPMetrics`: `GET /products/search` returns 400; `/metrics` contains `http_requests_total{` with `method="GET"`, `route="/products/search"`, `status="400"`.
- `TestMetricsScrapeDoesNotIncrementHTTPMetrics`: after `GET /metrics`, body does not contain `route="/metrics"`.
- `TestUnmatchedRouteUsesUnmatchedLabel`: `GET /no-such-route` then `/metrics` contains `route="unmatched"`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./...`
Expected: FAIL because `/metrics` is missing or `newRouter` is undefined.

- [ ] **Step 3: Implement metrics and router**

Add `github.com/prometheus/client_golang`. In `metrics.go`, register the two HTTP metrics once, add Gin middleware, and mount `promhttp.Handler()` at `GET /metrics`. Extract `newRouter() *gin.Engine` from `main` so tests can build the engine without connecting to MySQL. Keep CORS, `/health`, and product routes unchanged. `main` still calls `connectDB`, then `newRouter().Run`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./...`
Expected: PASS

- [ ] **Step 5: Commit**

Skip unless the user asks for a commit.

---

### Task 2: ServiceMonitor for cluster scrape

**Files:**
- Create: `k8s/servicemonitor.yaml`

**Interfaces:**
- Consumes: catalogue Service labels `app: catalogue`, port name `http`, path `/metrics`
- Produces: ServiceMonitor Prometheus can discover

- [ ] **Step 1: Write the ServiceMonitor manifest**

`k8s/servicemonitor.yaml` as specified in Global Constraints.

- [ ] **Step 2: Validate locally**

If catalogue can run, `curl -s localhost:8002/metrics` shows Prometheus text. If the cluster is reachable, apply the ServiceMonitor and check the catalogue target. If the cluster is not reachable, record that cluster scrape was not verified.

- [ ] **Step 3: Commit**

Skip unless the user asks for a commit.
