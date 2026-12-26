package dao

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	model "github.com/yyh-gl/hobigon-golang-api-server/app/domain/model/task"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type notionResponse struct {
	status int
	body   string
}

// stubNotion : Notion APIのレスポンスを順番に返すスタブを設定し、受信したリクエストボディの記録先を返却
func stubNotion(t *testing.T, responses ...notionResponse) *[]map[string]any {
	t.Helper()
	var requests []map[string]any
	original := notionHTTPClient.Transport
	t.Cleanup(func() { notionHTTPClient.Transport = original })
	notionHTTPClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("failed to decode request body: %v", err)
		}
		if len(requests) >= len(responses) {
			t.Fatalf("unexpected request: %v", body)
		}
		res := responses[len(requests)]
		requests = append(requests, body)
		return &http.Response{
			StatusCode: res.status,
			Header:     http.Header{},
			Body:       io.NopCloser(strings.NewReader(res.body)),
		}, nil
	})
	return &requests
}

func TestFetchActiveTasks_FetchesAllPages(t *testing.T) {
	requests := stubNotion(t,
		notionResponse{http.StatusOK, `{"results":[{"id":"1","properties":{"Name":{"title":[{"plain_text":"A"}]}}}],"has_more":true,"next_cursor":"cursor-2"}`},
		notionResponse{http.StatusOK, `{"results":[{"id":"2","properties":{"Name":{"title":[{"plain_text":"B"}]}}}],"has_more":false,"next_cursor":null}`},
	)

	got, err := NewTask().FetchActiveTasks(context.Background())
	if err != nil {
		t.Fatalf("FetchActiveTasks() error = %v", err)
	}
	if len(got) != 2 || got[0].ID != "1" || got[1].ID != "2" {
		t.Errorf("FetchActiveTasks() = %v, want tasks 1 and 2", got)
	}
	if len(*requests) != 2 {
		t.Fatalf("request count = %d, want 2", len(*requests))
	}
	if _, ok := (*requests)[0]["start_cursor"]; ok {
		t.Error("first request should not have start_cursor")
	}
	if c := (*requests)[1]["start_cursor"]; c != "cursor-2" {
		t.Errorf("start_cursor = %v, want cursor-2", c)
	}
}

func TestFetchActiveTasks_ErrorStatus(t *testing.T) {
	stubNotion(t, notionResponse{http.StatusUnauthorized, `{"object":"error","message":"API token is invalid."}`})

	_, err := NewTask().FetchActiveTasks(context.Background())
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("FetchActiveTasks() error = %v, want error with status 401", err)
	}
}

func TestUpdateTaskStatus_ErrorStatus(t *testing.T) {
	stubNotion(t, notionResponse{http.StatusBadRequest, `{"message":"invalid status"}`})

	err := NewTask().UpdateTaskStatus(context.Background(), model.Task{ID: "1"}, model.StatusDoing)
	if err == nil || !strings.Contains(err.Error(), "invalid status") {
		t.Errorf("UpdateTaskStatus() error = %v, want error with response body", err)
	}
}

func TestFetchActiveTasks_RecordsClientSpan(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tracer := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)).Tracer("test")
	ctx, _ := tracer.Start(context.Background(), "parent")
	// 実際に送信しないよう、キャンセル済みのcontextを使う
	ctx, cancel := context.WithCancel(ctx)
	cancel()

	_, _ = NewTask().FetchActiveTasks(ctx)

	if got := len(recorder.Ended()); got != 1 {
		t.Errorf("recorded %d spans, want 1", got)
	}
}
