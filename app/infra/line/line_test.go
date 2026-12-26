package line

import (
	"context"
	"errors"
	"testing"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	modelLine "github.com/yyh-gl/hobigon-golang-api-server/app/domain/model/line"
)

func TestSendMessage_UsesContext(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("SON_LINE_BOT_CHANNEL_ACCESS_TOKEN", "dummy")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := NewLINE().SendMessage(ctx, "son", modelLine.LINE{Text: "test"})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("SendMessage() error = %v, want context.Canceled", err)
	}
}

func TestSendMessage_RecordsClientSpan(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("SON_LINE_BOT_CHANNEL_ACCESS_TOKEN", "dummy")
	recorder := tracetest.NewSpanRecorder()
	tracer := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)).Tracer("test")
	ctx, _ := tracer.Start(context.Background(), "parent")
	// 実際に送信しないよう、キャンセル済みのcontextを使う
	ctx, cancel := context.WithCancel(ctx)
	cancel()

	_ = NewLINE().SendMessage(ctx, "son", modelLine.LINE{Text: "test"})

	spans := recorder.Ended()
	if len(spans) != 1 {
		t.Fatalf("recorded %d spans, want 1", len(spans))
	}
	if got := spans[0].SpanKind(); got != trace.SpanKindClient {
		t.Errorf("span kind = %v, want %v", got, trace.SpanKindClient)
	}
}
