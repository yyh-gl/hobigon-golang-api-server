package dao

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	modelT "github.com/yyh-gl/hobigon-golang-api-server/app/domain/model/task"
)

func setSlackServer(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	t.Setenv("APP_ENV", "production")
	t.Setenv("WEBHOOK_URL_TO_00", s.URL+"/secret-path")
	return s
}

func TestSendTasks_PostsPayload(t *testing.T) {
	var got map[string]string
	setSlackServer(t, func(w http.ResponseWriter, r *http.Request) {
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type = %q", ct)
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
	})

	if err := NewSlack().SendTasks(context.Background(), []modelT.Task{{Title: "買い物"}}, nil); err != nil {
		t.Fatalf("SendTasks() error = %v", err)
	}
	if got["username"] != "まりお" || got["channel"] != "00_today_tasks" || !strings.Contains(got["text"], "買い物") {
		t.Errorf("payload = %v", got)
	}
}

func TestSendTasks_ErrorStatus(t *testing.T) {
	setSlackServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "channel_not_found", http.StatusNotFound)
	})

	err := NewSlack().SendTasks(context.Background(), nil, nil)
	if err == nil || !strings.Contains(err.Error(), "channel_not_found") {
		t.Errorf("SendTasks() error = %v, want channel_not_found", err)
	}
}

func TestSendTasks_RedirectIsError(t *testing.T) {
	setSlackServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/other", http.StatusFound)
	})

	if err := NewSlack().SendTasks(context.Background(), nil, nil); err == nil {
		t.Error("SendTasks() error = nil, want error")
	}
}

func TestSendTasks_CanceledContextDoesNotLeakURL(t *testing.T) {
	setSlackServer(t, func(w http.ResponseWriter, r *http.Request) {})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := NewSlack().SendTasks(ctx, nil, nil)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("SendTasks() error = %v, want context.Canceled", err)
	}
	if err != nil && strings.Contains(err.Error(), "secret-path") {
		t.Errorf("error contains webhook URL: %v", err)
	}
}

func TestSendTasks_DoesNotLeakURLToTrace(t *testing.T) {
	setSlackServer(t, func(w http.ResponseWriter, r *http.Request) {})
	recorder := tracetest.NewSpanRecorder()
	tracer := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)).Tracer("test")
	ctx, parent := tracer.Start(context.Background(), "parent")

	if err := NewSlack().SendTasks(ctx, nil, nil); err != nil {
		t.Fatalf("SendTasks() error = %v", err)
	}
	parent.End()

	for _, span := range recorder.Ended() {
		if recorded := fmt.Sprint(span.Name(), span.Attributes(), span.Events()); strings.Contains(recorded, "secret-path") {
			t.Errorf("span contains webhook URL: %s", recorded)
		}
	}
}
