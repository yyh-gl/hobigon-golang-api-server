package log

import (
	"context"
	"log/slog"
	"net/http"
	"os"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel/trace"

	"github.com/yyh-gl/hobigon-golang-api-server/app"
)

var logger *slog.Logger

// NewLogger : 標準出力とOpenTelemetryの両方へ書き出すloggerを生成
// OpenTelemetryだけに絞ると、初期化しないCLIやCollectorの停止中にログが失われる
func NewLogger() {
	logger = slog.New(slog.NewMultiHandler(
		slog.NewJSONHandler(os.Stdout, nil),
		otelslog.NewHandler("github.com/yyh-gl/hobigon-golang-api-server/app/log"),
	))
}

// traceID : ログとトレースを紐づけるためのIDを取得（CLIや起動時のログなど、スパンがなければ空文字）
func traceID(ctx context.Context) string {
	sc := trace.SpanContextFromContext(ctx)
	if !sc.HasTraceID() {
		return ""
	}
	return sc.TraceID().String()
}

func Info(ctx context.Context, msg string) {
	logger.InfoContext(
		ctx,
		msg,
		slog.String("version", app.GetVersion()),
		slog.String("trace_id", traceID(ctx)),
	)
}

func InfoRequestAndResponse(ctx context.Context, req *http.Request, reqBody []byte, resp *ResponseRecorder) {
	logger.InfoContext(
		ctx,
		"request and response log",
		slog.String("version", app.GetVersion()),
		slog.String("trace_id", traceID(ctx)),
		slog.Group("request",
			slog.String("method", req.Method),
			slog.String("host", req.Host),
			slog.String("uri", req.RequestURI),
			slog.String("user_agent", req.Header.Get("user-agent")),
			slog.String("body", string(reqBody)),
			slog.Int64("content_length", req.ContentLength),
			slog.String("remote_addr", req.RemoteAddr),
		),
		slog.Group("response",
			slog.Int("status_code", resp.StatusCode),
			slog.String("body", resp.Body.String()),
		),
	)
}

func Error(ctx context.Context, err error) {
	logger.ErrorContext(
		ctx,
		err.Error(),
		slog.String("version", app.GetVersion()),
		slog.String("trace_id", traceID(ctx)),
	)
}
