# Catalogue Prometheus metrics

## Intent

Catalogue must expose Prometheus metrics on `/metrics` so Prometheus can scrape the service. This is the first service; the other apps wait until catalogue is validated.

## Goals

- Serve Prometheus text exposition at `GET /metrics` on the existing catalogue HTTP port `8002`.
- Export default Go runtime and process metrics.
- Export HTTP request count and latency labeled by method, route, and status.
- Keep `/health` probes working, and keep probe traffic out of the HTTP request metrics.
- Make catalogue scrapable by the cluster Prometheus after the new image is running.

## Non-goals

- Other Roboshop services, frontend, or datastores.
- Grafana dashboards or alert rules.
- A separate metrics port.
- Changing catalogue business APIs.

## Constraints

- Catalogue is Go 1.22 with Gin, listening on `PORT` (default `8002`).
- Helm already exposes one container port named `http` (`8002`) and probes `/health`.
- The shared Helm chart can set Service annotations. It has no ServiceMonitor template and no pod-annotation support.
- Cluster Prometheus is kube-prometheus-stack release `kube-prometheus-stack` in namespace `monitoring`. Terraform does not set `serviceMonitorSelectorNilUsesHelmValues` or `serviceMonitorNamespaceSelector`, so a ServiceMonitor is discovered only when it lives in `monitoring` and carries the labels that release expects, unless Prometheus is later opened to other namespaces.
- Frontend nginx proxies `/api/catalogue/` to catalogue, so `/metrics` on the app port is also reachable as `/api/catalogue/metrics` unless that path is blocked later.

## Approaches

1. **Official Prometheus Go client, `/metrics` on port 8002, HTTP middleware, plus scrape config (chosen).** Uses the same port Helm already publishes. Gives Prometheus both process stats and request rate/latency. Matches how the other services can be done later.
2. **Default Go metrics only, no HTTP instrumentation.** Smaller change, but scrapes would not show catalogue request traffic.
3. **Separate metrics port.** Isolates scrape traffic, but needs new Helm ports, Service ports, and probe review on every service.

The chosen approach is (1). (2) is too thin for “scrape the metrics” of a running API. (3) adds chart work catalogue does not need yet.

## Design

- Add `github.com/prometheus/client_golang`.
- Register a Gin middleware that records `http_requests_total` and `http_request_duration_seconds` using the route template (`/products/:id`), not raw URLs.
- Skip `/health` and `/metrics` in that middleware.
- Handle `GET /metrics` with the standard Prometheus handler, which includes the default Go and process collectors.
- Keep `/health`, CORS, and the product routes as they are.
- For cluster scrape: add a ServiceMonitor that targets the catalogue Service on port `http`, path `/metrics`. Place it where the current Prometheus install will discover it (`monitoring`, with the kube-prometheus-stack selector labels), and select the catalogue Service in namespace `roboshop`.
- Validate by confirming `/metrics` returns Prometheus text, a product request increments the HTTP metrics, and Prometheus lists catalogue as a healthy target.

## Left to the builder

- Exact Go file split, as long as `/metrics` and the middleware behave as above.
- Whether the ServiceMonitor is a Helm template or a manifest applied with catalogue, as long as Prometheus can scrape catalogue in `roboshop`.
- Local validation can use a running catalogue process; cluster validation needs the deployed image and Prometheus scrape config.
