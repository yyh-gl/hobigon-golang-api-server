package telemetry_test

import (
	"context"
	"net"
	"sync"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	otellog "go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/log/global"
	collectorlogs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	collectormetrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	collectortrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	resourcepb "go.opentelemetry.io/proto/otlp/resource/v1"
	"google.golang.org/grpc"

	"github.com/yyh-gl/hobigon-golang-api-server/app"
	"github.com/yyh-gl/hobigon-golang-api-server/cmd/rest/telemetry"
)

// collector : 受け取ったテレメトリの名前とリソースを記録するCollector
type collector struct {
	mu        sync.Mutex
	spans     []string
	metrics   []string
	logs      []string
	resources []*resourcepb.Resource
}

type traceService struct {
	collectortrace.UnimplementedTraceServiceServer
	*collector
}

func (s traceService) Export(_ context.Context, req *collectortrace.ExportTraceServiceRequest) (*collectortrace.ExportTraceServiceResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, rs := range req.GetResourceSpans() {
		s.resources = append(s.resources, rs.GetResource())
		for _, ss := range rs.GetScopeSpans() {
			for _, span := range ss.GetSpans() {
				s.spans = append(s.spans, span.GetName())
			}
		}
	}
	return &collectortrace.ExportTraceServiceResponse{}, nil
}

type metricsService struct {
	collectormetrics.UnimplementedMetricsServiceServer
	*collector
}

func (s metricsService) Export(_ context.Context, req *collectormetrics.ExportMetricsServiceRequest) (*collectormetrics.ExportMetricsServiceResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, rm := range req.GetResourceMetrics() {
		s.resources = append(s.resources, rm.GetResource())
		for _, sm := range rm.GetScopeMetrics() {
			for _, m := range sm.GetMetrics() {
				s.metrics = append(s.metrics, m.GetName())
			}
		}
	}
	return &collectormetrics.ExportMetricsServiceResponse{}, nil
}

type logsService struct {
	collectorlogs.UnimplementedLogsServiceServer
	*collector
}

func (s logsService) Export(_ context.Context, req *collectorlogs.ExportLogsServiceRequest) (*collectorlogs.ExportLogsServiceResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, rl := range req.GetResourceLogs() {
		s.resources = append(s.resources, rl.GetResource())
		for _, sl := range rl.GetScopeLogs() {
			for _, r := range sl.GetLogRecords() {
				s.logs = append(s.logs, r.GetBody().GetStringValue())
			}
		}
	}
	return &collectorlogs.ExportLogsServiceResponse{}, nil
}

// startCollector : Collectorを起動し、環境変数で送信先に指定
func startCollector(t *testing.T) *collector {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	c := &collector{}
	server := grpc.NewServer()
	collectortrace.RegisterTraceServiceServer(server, traceService{collector: c})
	collectormetrics.RegisterMetricsServiceServer(server, metricsService{collector: c})
	collectorlogs.RegisterLogsServiceServer(server, logsService{collector: c})
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://"+listener.Addr().String())
	return c
}

// emitTelemetry : トレース・メトリクス・ログを1件ずつ記録
func emitTelemetry(t *testing.T) {
	t.Helper()
	ctx, span := otel.Tracer("test").Start(context.Background(), "test-span")
	counter, err := otel.Meter("test").Int64Counter("test.counter")
	if err != nil {
		t.Fatal(err)
	}
	counter.Add(ctx, 1)
	var record otellog.Record
	record.SetBody(attribute.StringValue("test-log"))
	global.Logger("test").Emit(ctx, record)
	span.End()
}

func TestSetup_ShutdownSendsPendingTelemetry(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	c := startCollector(t)

	ctx, cancel := context.WithCancel(context.Background())
	shutdown, err := telemetry.Setup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	emitTelemetry(t)
	cancel()
	if err := shutdown(); err != nil {
		t.Errorf("shutdown() error = %v", err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.spans) != 1 || c.spans[0] != "test-span" {
		t.Errorf("received spans = %q, want [test-span]", c.spans)
	}
	if len(c.metrics) != 1 || c.metrics[0] != "test.counter" {
		t.Errorf("received metrics = %q, want [test.counter]", c.metrics)
	}
	if len(c.logs) != 1 || c.logs[0] != "test-log" {
		t.Errorf("received logs = %q, want [test-log]", c.logs)
	}
}

func TestSetup_AttachesResource(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "deployment.environment.name=production")
	c := startCollector(t)

	shutdown, err := telemetry.Setup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	emitTelemetry(t)
	if err := shutdown(); err != nil {
		t.Fatal(err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.resources) != 3 {
		t.Fatalf("received %d resources, want 3 (trace, metric, log)", len(c.resources))
	}
	want := map[string]string{
		"service.name":                "hobigon-rest",
		"service.version":             app.GetVersion(),
		"deployment.environment.name": "production",
	}
	for _, r := range c.resources {
		got := make(map[string]string)
		for _, attr := range r.GetAttributes() {
			got[attr.GetKey()] = attr.GetValue().GetStringValue()
		}
		for k, v := range want {
			if gotValue, ok := got[k]; !ok || gotValue != v {
				t.Errorf("resource attribute %s = %q (exists: %t), want %q", k, gotValue, ok, v)
			}
		}
		// 複数のPodから届く同じ系列を区別するために必要
		if got["service.instance.id"] == "" {
			t.Error("resource attribute service.instance.id is empty")
		}
	}
}

func TestSetup_SendsNothingInTestEnv(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	c := startCollector(t)

	shutdown, err := telemetry.Setup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	emitTelemetry(t)
	if err := shutdown(); err != nil {
		t.Errorf("shutdown() error = %v", err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.resources) != 0 {
		t.Errorf("received telemetry in test environment: spans=%q metrics=%q logs=%q", c.spans, c.metrics, c.logs)
	}
}

func TestSetup_RejectsMalformedResourceAttributes(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "missing-value")

	if _, err := telemetry.Setup(context.Background()); err == nil {
		t.Error("Setup() error = nil, want an error")
	}
}
