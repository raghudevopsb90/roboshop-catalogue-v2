package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
)

func TestMetricsEndpointReturnsPrometheusText(t *testing.T) {
	// Break: GET /metrics missing or not serving Prometheus exposition.
	body := scrapeMetrics(t, newTestRouter(t))
	if !strings.Contains(body, "go_goroutines") {
		t.Fatalf("expected default Go metric go_goroutines in /metrics, got:\n%s", body)
	}
}

func TestHealthDoesNotIncrementHTTPMetrics(t *testing.T) {
	// Break: probe traffic on /health counted in http_requests_total.
	r := newTestRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /health status = %d, want 200", w.Code)
	}

	body := scrapeMetrics(t, r)
	if strings.Contains(body, `route="/health"`) {
		t.Fatalf("/health must not appear in HTTP metrics, got:\n%s", body)
	}
}

func TestSearchWithoutQueryIncrementsHTTPMetrics(t *testing.T) {
	// Break: business route /products/search not counted, or counted under the wrong labels.
	r := newTestRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/products/search", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("GET /products/search status = %d, want 400", w.Code)
	}

	body := scrapeMetrics(t, r)
	if !strings.Contains(body, `http_requests_total{`) {
		t.Fatalf("expected http_requests_total in /metrics, got:\n%s", body)
	}
	if !metricLineHas(body, "http_requests_total", `method="GET"`, `route="/products/search"`, `status="400"`) {
		t.Fatalf("expected search 400 to increment http_requests_total, got:\n%s", body)
	}
	if !metricLineHas(body, "http_request_duration_seconds", `method="GET"`, `route="/products/search"`, `status="400"`) {
		t.Fatalf("expected search 400 to record http_request_duration_seconds, got:\n%s", body)
	}
}

func TestProductByIDUsesRouteTemplate(t *testing.T) {
	// Break: /products/123 recorded as a raw URL instead of /products/:id.
	dbConn, err := sql.Open("mysql", "catalogue:unused@tcp(127.0.0.1:1)/catalogue")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() { dbConn.Close() })
	db = dbConn

	r := newTestRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/products/123", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body := scrapeMetrics(t, r)
	if strings.Contains(body, `route="/products/123"`) {
		t.Fatalf("raw product id must not be used as the route label, got:\n%s", body)
	}
	if !metricLineHas(body, "http_requests_total", `method="GET"`, `route="/products/:id"`) {
		t.Fatalf("expected route label /products/:id, got:\n%s", body)
	}
}

func TestMetricsScrapeDoesNotIncrementHTTPMetrics(t *testing.T) {
	// Break: scraping /metrics counted as an HTTP request.
	r := newTestRouter(t)
	_ = scrapeMetrics(t, r)
	body := scrapeMetrics(t, r)
	if strings.Contains(body, `route="/metrics"`) {
		t.Fatalf("/metrics must not appear in HTTP metrics, got:\n%s", body)
	}
}

func TestPanicIsCountedAsHTTP500(t *testing.T) {
	// Break: a recovered handler panic returns 500 to the client but is missing from HTTP metrics.
	db = nil
	r := newTestRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/products", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("GET /products with nil db status = %d, want 500", w.Code)
	}

	body := scrapeMetrics(t, r)
	if !metricLineHas(body, "http_requests_total", `method="GET"`, `route="/products"`, `status="500"`) {
		t.Fatalf("expected panic 500 to increment http_requests_total, got:\n%s", body)
	}
}

func TestUnmatchedRouteUsesUnmatchedLabel(t *testing.T) {
	// Break: unknown paths recorded as raw URLs, creating unbounded series.
	r := newTestRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/no-such-route", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("GET /no-such-route status = %d, want 404", w.Code)
	}

	body := scrapeMetrics(t, r)
	if strings.Contains(body, `route="/no-such-route"`) {
		t.Fatalf("raw unmatched path must not be used as the route label, got:\n%s", body)
	}
	if !metricLineHas(body, "http_requests_total", `method="GET"`, `route="unmatched"`, `status="404"`) {
		t.Fatalf("expected unmatched 404 to increment http_requests_total, got:\n%s", body)
	}
}

func newTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	return newRouter()
}

func scrapeMetrics(t *testing.T, r *gin.Engine) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /metrics status = %d, want 200; body:\n%s", w.Code, w.Body.String())
	}
	return w.Body.String()
}

func metricLineHas(body, name string, labels ...string) bool {
	for _, line := range strings.Split(body, "\n") {
		if !strings.HasPrefix(line, name) {
			continue
		}
		matched := true
		for _, label := range labels {
			if !strings.Contains(line, label) {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}
