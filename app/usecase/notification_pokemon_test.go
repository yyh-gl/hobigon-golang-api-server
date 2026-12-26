package usecase

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

const (
	validItem   = "<li class=\"List_item\"><a><div class=\"List_body\">\nイベント\nシティリーグ\n2024.6.15\n</div></a></li>"
	invalidItem = "<li class=\"List_item\"><a><div class=\"List_body\">イベント</div></a></li>"
)

func newInfoServer(t *testing.T, items string) string {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html><body><ul>" + items + "</ul></body></html>"))
	}))
	t.Cleanup(s.Close)
	return s.URL
}

func TestCrawlNotifications(t *testing.T) {
	tests := []struct {
		name    string
		items   string
		wantNum int
		wantErr bool
	}{
		{"想定どおりの形式", validItem, 1, false},
		{"想定外の形式が混ざっていても残りを返す", invalidItem + validItem, 1, false},
		{"すべて想定外の形式ならエラー", invalidItem, 0, true},
		{"お知らせなし", "", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := crawlNotifications(context.Background(), newInfoServer(t, tt.items))
			if (err != nil) != tt.wantErr {
				t.Fatalf("crawlNotifications() error = %v, wantErr %v", err, tt.wantErr)
			}
			if len(got) != tt.wantNum {
				t.Fatalf("len = %d, want %d", len(got), tt.wantNum)
			}
			if tt.wantNum > 0 && (got[0].Title() != "シティリーグ" || !got[0].IsEventCategory()) {
				t.Errorf("notification = %+v", got[0])
			}
		})
	}
}

func TestCrawlNotifications_CanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := crawlNotifications(ctx, newInfoServer(t, validItem)); err == nil {
		t.Error("crawlNotifications() error = nil, want error")
	}
}

func TestCrawlNotifications_RecordsClientSpan(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tracer := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)).Tracer("test")
	ctx, _ := tracer.Start(context.Background(), "parent")

	if _, err := crawlNotifications(ctx, newInfoServer(t, validItem)); err != nil {
		t.Fatal(err)
	}

	spans := recorder.Ended()
	if len(spans) != 1 {
		t.Fatalf("recorded %d spans, want 1", len(spans))
	}
	if got := spans[0].SpanKind(); got != trace.SpanKindClient {
		t.Errorf("span kind = %v, want %v", got, trace.SpanKindClient)
	}
}
