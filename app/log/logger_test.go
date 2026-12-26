package log_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"go.opentelemetry.io/otel/log/global"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/trace"

	"github.com/yyh-gl/hobigon-golang-api-server/app/log"
)

const testTraceID = "4bf92f3577b34da6a3ce929d0e0e4736"

// captureEntry : fが標準出力へ書き出したログ1行を取得
func captureEntry(t *testing.T, f func()) map[string]any {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "log")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()

	original := os.Stdout
	os.Stdout = file
	defer func() { os.Stdout = original }()
	log.NewLogger()
	f()

	out, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	var entry map[string]any
	if err := json.Unmarshal(out, &entry); err != nil {
		t.Fatalf("json.Unmarshal(%q) error = %v", out, err)
	}
	return entry
}

func contextWithSpan(t *testing.T) context.Context {
	t.Helper()
	traceID, err := trace.TraceIDFromHex(testTraceID)
	if err != nil {
		t.Fatal(err)
	}
	return trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    traceID,
		SpanID:     trace.SpanID{1},
		TraceFlags: trace.FlagsSampled,
	}))
}

func TestLog_WritesTraceIDToStdout(t *testing.T) {
	logs := []struct {
		name string
		f    func(ctx context.Context)
	}{
		{"Info", func(ctx context.Context) { log.Info(ctx, "message") }},
		{"Error", func(ctx context.Context) { log.Error(ctx, errors.New("message")) }},
		{"InfoRequestAndResponse", func(ctx context.Context) {
			rec := log.NewResponseRecorder(httptest.NewRecorder())
			log.InfoRequestAndResponse(ctx, httptest.NewRequest(http.MethodGet, "/", nil), nil, &rec)
		}},
	}
	contexts := []struct {
		name string
		ctx  context.Context
		want string
	}{
		{"スパンあり", contextWithSpan(t), testTraceID},
		{"スパンなし", context.Background(), ""},
	}
	for _, l := range logs {
		for _, c := range contexts {
			t.Run(l.name+"/"+c.name, func(t *testing.T) {
				entry := captureEntry(t, func() { l.f(c.ctx) })
				if got, ok := entry["trace_id"]; !ok || got != c.want {
					t.Errorf("trace_id = %v (exists: %t), want %q", got, ok, c.want)
				}
			})
		}
	}
}

// memoryExporter : 送信されたログを保持するだけのExporter
type memoryExporter struct {
	records []sdklog.Record
}

func (e *memoryExporter) Export(_ context.Context, records []sdklog.Record) error {
	for _, r := range records {
		e.records = append(e.records, r.Clone())
	}
	return nil
}

func (e *memoryExporter) Shutdown(context.Context) error   { return nil }
func (e *memoryExporter) ForceFlush(context.Context) error { return nil }

// main()と同じく、NewLoggerの後にLoggerProviderを設定しても届くことを確認
func TestLog_SendsToOTelInAdditionToStdout(t *testing.T) {
	exporter := &memoryExporter{}
	original := global.GetLoggerProvider()
	t.Cleanup(func() { global.SetLoggerProvider(original) })

	entry := captureEntry(t, func() {
		global.SetLoggerProvider(sdklog.NewLoggerProvider(sdklog.WithProcessor(sdklog.NewSimpleProcessor(exporter))))
		log.Error(contextWithSpan(t), errors.New("something failed"))
	})

	if entry["msg"] != "something failed" {
		t.Errorf("stdout msg = %v, want %q", entry["msg"], "something failed")
	}
	if len(exporter.records) != 1 {
		t.Fatalf("exported %d records, want 1", len(exporter.records))
	}
	record := exporter.records[0]
	if got := record.Body().AsString(); got != "something failed" {
		t.Errorf("exported body = %q, want %q", got, "something failed")
	}
	if got := record.TraceID().String(); got != testTraceID {
		t.Errorf("exported trace ID = %q, want %q", got, testTraceID)
	}
}
