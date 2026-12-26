package middleware

import (
	"context"
	"net/http"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/semconv/v1.45.0/httpconv"
)

var (
	activeRequests httpconv.ServerActiveRequests
	runningVersion metric.Int64UpDownCounter
)

func init() {
	meter := otel.Meter("github.com/yyh-gl/hobigon-golang-api-server/app/presentation/rest/middleware")

	var err error
	if activeRequests, err = httpconv.NewServerActiveRequests(meter); err != nil {
		otel.Handle(err)
	}

	if runningVersion, err = meter.Int64UpDownCounter("app.running_version",
		metric.WithDescription("Number of running instances per application version."),
		metric.WithUnit("{instance}"),
	); err != nil {
		otel.Handle(err)
	}
}

// CountActiveRequests : 処理中のリクエスト数を計測
// 件数・所要時間・ステータスはotelhttpが計測するため、ここでは扱わない
func CountActiveRequests(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		method := httpconv.RequestMethodAttr(r.Method)

		activeRequests.Add(r.Context(), 1, method, scheme)
		defer activeRequests.Add(r.Context(), -1, method, scheme)

		h.ServeHTTP(w, r)
	}
}

func CountUpRunningVersion(version string) {
	addRunningVersion(1, version)
}

func CountDownRunningVersion(version string) {
	addRunningVersion(-1, version)
}

func addRunningVersion(incr int64, version string) {
	runningVersion.Add(context.Background(), incr, metric.WithAttributes(attribute.String("version", version)))
}
