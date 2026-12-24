package middleware

import (
	"bytes"
	"io"
	"net/http"

	"github.com/yyh-gl/hobigon-golang-api-server/app/log"
)

// maxLoggedRequestBodySize : ログに残すリクエストボディの最大サイズ（64KB）
const maxLoggedRequestBodySize = 64 << 10

// Recorder : リクエストおよびレスポンスを記録
func Recorder(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rec := log.NewResponseRecorder(w)

		// ハンドラがボディを読み切るとログに残せないため、先頭部分だけ先に読み出して元に戻す
		// 読み出しエラーは、続きを読むハンドラ側で検知される
		reqBody, _ := io.ReadAll(io.LimitReader(r.Body, maxLoggedRequestBodySize))
		r.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(reqBody), r.Body), r.Body}

		CountUpRequestCountPerPath(r.URL.Path)

		h.ServeHTTP(&rec, r)

		log.InfoRequestAndResponse(r.Context(), r, reqBody, &rec)
	}
}
