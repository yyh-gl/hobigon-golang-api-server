package middleware_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/yyh-gl/hobigon-golang-api-server/app/log"
	"github.com/yyh-gl/hobigon-golang-api-server/app/presentation/rest/middleware"
)

const durationMetricName = "http.server.request.duration"

var (
	metricReader = sdkmetric.NewManualReader()
	spanRecorder = tracetest.NewSpanRecorder()
)

func TestMain(m *testing.M) {
	log.NewLogger()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(metricReader)))
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spanRecorder)))
	otel.SetTextMapPropagator(propagation.TraceContext{})
	os.Exit(m.Run())
}

func collectMetrics(t *testing.T) []metricdata.Metrics {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := metricReader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	var metrics []metricdata.Metrics
	for _, sm := range rm.ScopeMetrics {
		metrics = append(metrics, sm.Metrics...)
	}
	return metrics
}

// findMetric : 指定した名前のメトリクスを取得（同名のメトリクスが複数あると送信先で衝突するため失敗とする）
func findMetric(t *testing.T, name string) metricdata.Aggregation {
	t.Helper()
	var found []metricdata.Aggregation
	for _, m := range collectMetrics(t) {
		if m.Name == name {
			found = append(found, m.Data)
		}
	}
	if len(found) != 1 {
		t.Fatalf("found %d metrics named %q, want 1", len(found), name)
	}
	return found[0]
}

func attributeString(set attribute.Set, key attribute.Key) string {
	v, _ := set.Value(key)
	return v.String()
}

// durationPoints : 指定したルートの所要時間を取得
func durationPoints(t *testing.T, route string) []metricdata.HistogramDataPoint[float64] {
	t.Helper()
	histogram, ok := findMetric(t, durationMetricName).(metricdata.Histogram[float64])
	if !ok {
		t.Fatalf("%s is not a float64 histogram", durationMetricName)
	}
	return slices.DeleteFunc(histogram.DataPoints, func(p metricdata.HistogramDataPoint[float64]) bool {
		return attributeString(p.Attributes, "http.route") != route
	})
}

func TestMiddleware_RecordsRequestDuration(t *testing.T) {
	tests := []struct {
		name       string
		route      string
		target     string
		handler    http.HandlerFunc
		wantStatus string
	}{
		{"ステータスを明示", "/duration/created", "/duration/created", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusCreated) }, "201"},
		{"何も書かないハンドラは200", "/duration/implicit", "/duration/implicit", func(http.ResponseWriter, *http.Request) {}, "200"},
		{"4xx", "/duration/not-found", "/duration/not-found", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }, "404"},
		{"5xx", "/duration/error", "/duration/error", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) }, "500"},
		{"パスパラメータはテンプレートで記録", "/duration/{title}/like", "/duration/raw-title/like", func(http.ResponseWriter, *http.Request) {}, "200"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, h := middleware.CreateHandlerFuncWithMiddleware(tt.handler, tt.route, "test")
			if path != tt.route {
				t.Errorf("path = %q, want %q", path, tt.route)
			}
			h(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, tt.target, nil))

			points := durationPoints(t, tt.route)
			if len(points) != 1 {
				t.Fatalf("got %d data points for %q, want 1", len(points), tt.route)
			}
			if points[0].Count != 1 {
				t.Errorf("count = %d, want 1", points[0].Count)
			}
			if got := attributeString(points[0].Attributes, "http.response.status_code"); got != tt.wantStatus {
				t.Errorf("status = %q, want %q", got, tt.wantStatus)
			}
			if got := attributeString(points[0].Attributes, "http.request.method"); got != http.MethodGet {
				t.Errorf("method = %q, want %q", got, http.MethodGet)
			}
		})
	}

	t.Run("パスパラメータの値はどのメトリクスにも残らない", func(t *testing.T) {
		for _, m := range collectMetrics(t) {
			data, err := json.Marshal(m.Data)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), "raw-title") {
				t.Errorf("metric %q contains a raw path parameter", m.Name)
			}
		}
	})
}

func TestMiddleware_DurationBucketsFitSeconds(t *testing.T) {
	const route = "/buckets"
	_, h := middleware.CreateHandlerFuncWithMiddleware(func(http.ResponseWriter, *http.Request) {}, route, "test")
	h(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, route, nil))

	points := durationPoints(t, route)
	if len(points) != 1 {
		t.Fatalf("got %d data points, want 1", len(points))
	}
	subSecond := 0
	for _, b := range points[0].Bounds {
		if 0 < b && b < 1 {
			subSecond++
		}
	}
	if subSecond == 0 {
		t.Errorf("no bucket boundary below 1 second: %v", points[0].Bounds)
	}
}

// sumByAttribute : 増減するメトリクスの現在値を、指定した属性の値ごとに取得
func sumByAttribute(t *testing.T, name string, key attribute.Key) map[string]int64 {
	t.Helper()
	sum, ok := findMetric(t, name).(metricdata.Sum[int64])
	if !ok {
		t.Fatalf("%s is not an int64 sum", name)
	}
	if sum.IsMonotonic {
		t.Errorf("%s must be able to decrease", name)
	}
	values := make(map[string]int64)
	for _, p := range sum.DataPoints {
		values[attributeString(p.Attributes, key)] += p.Value
	}
	return values
}

func TestMiddleware_CountsActiveRequests(t *testing.T) {
	const name = "http.server.active_requests"
	tests := []struct {
		name   string
		method string
		panics bool
	}{
		{"正常終了", http.MethodPost, false},
		{"ハンドラがpanic", http.MethodPut, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var during int64
			_, h := middleware.CreateHandlerFuncWithMiddleware(func(http.ResponseWriter, *http.Request) {
				during = sumByAttribute(t, name, "http.request.method")[tt.method]
				if tt.panics {
					panic("handler panicked")
				}
			}, "/active", "test")

			func() {
				defer func() { _ = recover() }()
				h(httptest.NewRecorder(), httptest.NewRequest(tt.method, "/active", nil))
			}()

			if during != 1 {
				t.Errorf("active requests while handling = %d, want 1", during)
			}
			if after := sumByAttribute(t, name, "http.request.method")[tt.method]; after != 0 {
				t.Errorf("active requests after handling = %d, want 0", after)
			}
		})
	}
}

func TestRunningVersion(t *testing.T) {
	const (
		name    = "app.running_version"
		version = "v1.2.3"
	)

	middleware.CountUpRunningVersion(version)
	if got := sumByAttribute(t, name, "version")[version]; got != 1 {
		t.Errorf("running version after start = %d, want 1", got)
	}

	middleware.CountDownRunningVersion(version)
	if got := sumByAttribute(t, name, "version")[version]; got != 0 {
		t.Errorf("running version after shutdown = %d, want 0", got)
	}
}

func TestMiddleware_ContinuesCallerTrace(t *testing.T) {
	const traceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	_, h := middleware.CreateHandlerFuncWithMiddleware(func(http.ResponseWriter, *http.Request) {}, "/trace/{id}", "test")
	req := httptest.NewRequest(http.MethodGet, "/trace/1", nil)
	req.Header.Set("traceparent", "00-"+traceID+"-00f067aa0ba902b7-01")

	out := captureLog(t, func() { h(httptest.NewRecorder(), req) })

	var entry struct {
		TraceID string `json:"trace_id"`
	}
	if err := json.Unmarshal([]byte(out), &entry); err != nil {
		t.Fatalf("json.Unmarshal(%q) error = %v", out, err)
	}
	if entry.TraceID != traceID {
		t.Errorf("logged trace_id = %q, want %q", entry.TraceID, traceID)
	}

	spans := slices.DeleteFunc(spanRecorder.Ended(), func(s sdktrace.ReadOnlySpan) bool {
		return s.SpanContext().TraceID().String() != traceID
	})
	if len(spans) != 1 {
		t.Fatalf("got %d spans in the caller's trace, want 1", len(spans))
	}
	if got, want := spans[0].Name(), "GET /trace/{id}"; got != want {
		t.Errorf("span name = %q, want %q", got, want)
	}
}
