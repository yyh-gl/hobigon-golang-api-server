package middleware_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/yyh-gl/hobigon-golang-api-server/app/log"
	"github.com/yyh-gl/hobigon-golang-api-server/app/presentation/rest/middleware"
)

// captureLog : fの実行中に標準出力へ書き出されたログを取得
func captureLog(t *testing.T, f func()) string {
	t.Helper()
	original := os.Stdout
	file, err := os.CreateTemp(t.TempDir(), "log")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()

	os.Stdout = file
	log.NewLogger()
	defer func() {
		os.Stdout = original
		log.NewLogger()
	}()
	f()

	out, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestRecorder_LogsRequestBody(t *testing.T) {
	const limit = 64 << 10
	tests := []struct {
		name       string
		body       string
		readBody   bool
		wantLogged string
	}{
		{"ハンドラがボディを読む", `{"title":"a"}`, true, `{"title":"a"}`},
		{"ハンドラがボディを読まない", `{"title":"a"}`, false, `{"title":"a"}`},
		{"上限を超えるボディは切り詰めて記録し、ハンドラには全体を渡す", strings.Repeat("a", limit+10), true, strings.Repeat("a", limit)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var received string
			_, h := middleware.CreateHandlerFuncWithMiddleware(func(w http.ResponseWriter, r *http.Request) {
				if tt.readBody {
					b, err := io.ReadAll(r.Body)
					if err != nil {
						t.Errorf("failed to read body: %v", err)
					}
					received = string(b)
					_ = r.Body.Close()
				}
				w.WriteHeader(http.StatusCreated)
			}, "/test", "test")

			out := captureLog(t, func() {
				h(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(tt.body)))
			})

			if tt.readBody && received != tt.body {
				t.Errorf("handler received %d bytes, want %d bytes", len(received), len(tt.body))
			}
			var entry struct {
				Request struct {
					Body string `json:"body"`
				} `json:"request"`
			}
			if err := json.Unmarshal([]byte(out), &entry); err != nil {
				t.Fatalf("json.Unmarshal(%q) error = %v", out, err)
			}
			if entry.Request.Body != tt.wantLogged {
				t.Errorf("logged %d bytes, want %d bytes", len(entry.Request.Body), len(tt.wantLogged))
			}
		})
	}
}
