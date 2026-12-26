package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yyh-gl/hobigon-golang-api-server/app/log"
)

// DBへ接続しない環境でも、Blog APIがpanicせずに500を返すことを確認
func TestBlogAPI_WithoutDB(t *testing.T) {
	log.NewLogger()
	t.Setenv("APP_ENV", "production")

	diContainer := initApp()
	if diContainer.DB != nil {
		t.Fatal("DB should be nil in production")
	}
	router := newRouter(diContainer)

	tests := []struct {
		name, method, path, body string
	}{
		{"create", http.MethodPost, "/api/v1/blogs", `{"title":"sample"}`},
		{"show", http.MethodGet, "/api/v1/blogs/sample", ""},
		{"like", http.MethodPost, "/api/v1/blogs/sample/like", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body)))
			if rr.Code != http.StatusInternalServerError {
				t.Errorf("status code = %d, want %d", rr.Code, http.StatusInternalServerError)
			}
		})
	}
}
