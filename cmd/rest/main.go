package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gorilla/mux"
	"github.com/yyh-gl/hobigon-golang-api-server/app"
	"github.com/yyh-gl/hobigon-golang-api-server/app/log"
	"github.com/yyh-gl/hobigon-golang-api-server/app/presentation/rest/middleware"
	"github.com/yyh-gl/hobigon-golang-api-server/cmd/rest/di"
	"github.com/yyh-gl/hobigon-golang-api-server/cmd/rest/telemetry"
)

func main() {
	ctx := context.Background()

	log.NewLogger()

	shutdownTelemetry, err := telemetry.Setup(ctx)
	if err != nil {
		log.Error(ctx, fmt.Errorf("failed to setup OpenTelemetry: %w", err))
		os.Exit(1)
	}
	defer func() {
		if err := shutdownTelemetry(); err != nil {
			log.Error(context.Background(), fmt.Errorf("failed to shutdown OpenTelemetry: %w", err))
		}
	}()

	diContainer := initApp()
	// テスト環境以外ではDBへ接続していないためnilになる
	if diContainer.DB != nil {
		defer func() { _ = diContainer.DB.Close() }()
	}

	router := newRouter(diContainer)

	s := &http.Server{
		Addr:              ":3000",
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)

	go func() {
		log.Info(ctx, "server start >> http://localhost"+s.Addr)
		middleware.CountUpRunningVersion(app.GetVersion())
		errCh <- s.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		log.Error(ctx, fmt.Errorf("received error signal: %w", err))
	case sig := <-sigCh:
		log.Info(ctx, "received signal: "+sig.String())
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := s.Shutdown(ctx); err != nil {
		log.Error(ctx, fmt.Errorf("graceful shutdown is failed: %w", err))
	}
	middleware.CountDownRunningVersion(app.GetVersion())
	log.Info(ctx, "server shutdown is succeeded")
}

func newRouter(diContainer *di.ContainerAPI) *mux.Router {
	r := mux.NewRouter()

	// Preflight handler
	r.PathPrefix("/").Handler(middleware.CORS(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).Methods(http.MethodOptions)

	// Health Check
	r.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}).Methods(http.MethodGet)

	// Debug Handlers
	debugGetFunc := func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}
	r.HandleFunc(
		middleware.CreateHandlerFuncWithMiddleware(debugGetFunc, "/api/debug", "debug_get"),
	).Methods(http.MethodGet)

	debugPostFunc := func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}
	r.HandleFunc(
		middleware.CreateHandlerFuncWithMiddleware(debugPostFunc, "/api/debug", "debug_post"),
	).Methods(http.MethodPost)

	// Blog handlers
	r.HandleFunc(
		middleware.CreateHandlerFuncWithMiddleware(
			diContainer.HandlerBlog.Create,
			"/api/v1/blogs",
			"blog_create",
		),
	).Methods(http.MethodPost)

	r.HandleFunc(
		middleware.CreateHandlerFuncWithMiddleware(
			diContainer.HandlerBlog.Show,
			"/api/v1/blogs/{title}",
			"blog_show",
		),
	).Methods(http.MethodGet)

	r.HandleFunc(
		middleware.CreateHandlerFuncWithMiddleware(
			diContainer.HandlerBlog.Like,
			"/api/v1/blogs/{title}/like",
			"blog_like",
		),
	).Methods(http.MethodPost)

	// Notification handlers
	r.HandleFunc(
		middleware.CreateHandlerFuncWithMiddleware(
			diContainer.HandlerNotification.NotifyTodayTasksToSlack,
			"/api/v1/notifications/slack/tasks/today",
			"today_tasks_notification_send",
		),
	).Methods(http.MethodPost)

	r.HandleFunc(
		middleware.CreateHandlerFuncWithMiddleware(
			diContainer.HandlerNotification.NotifyPokemonEventToSlack,
			"/api/v1/notifications/slack/pokemon/events",
			"pokemon_events_notification_send",
		),
	).Methods(http.MethodPost)

	r.HandleFunc(
		middleware.CreateHandlerFuncWithMiddleware(
			diContainer.HandlerNotification.NotifyToLINE,
			"/api/v1/notifications/line/{bot_key}/messages/{message_key}",
			"line_notification_send",
		),
	).Methods(http.MethodPost)

	return r
}
