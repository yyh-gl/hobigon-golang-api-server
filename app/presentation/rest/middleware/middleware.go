package middleware

import (
	"net/http"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

type Path = string

func CreateHandlerFuncWithMiddleware(h http.HandlerFunc, path Path, handlerName string) (Path, http.HandlerFunc) {
	h = CORS(h)
	h = Recorder(h)
	h = CountActiveRequests(h)
	instrumented := otelhttp.NewHandler(h, handlerName)

	return path, func(w http.ResponseWriter, r *http.Request) {
		// otelhttpはhttp.routeをr.Patternから取得するが、gorilla/muxはr.Patternを設定しない
		r.Pattern = path
		instrumented.ServeHTTP(w, r)
	}
}
