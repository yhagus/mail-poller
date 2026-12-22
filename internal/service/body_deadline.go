package service

import (
	"io"
	"net/http"
	"time"
)

const bodyReadTimeout = 30 * time.Second

// limitBodyTime gives a caller limited time to send a request body. The limit
// ends with the body, so it doesn't cut off a request that is then held open.
// http.Server.ReadTimeout would: it cancels the request's context when it passes.
func limitBodyTime(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != http.NoBody {
			conn := http.NewResponseController(w)
			// This fails only for connections without deadlines, which the
			// server never has.
			_ = conn.SetReadDeadline(time.Now().Add(bodyReadTimeout))
			r.Body = &limitedBody{ReadCloser: r.Body, conn: conn}
		}
		next.ServeHTTP(w, r)
	})
}

// limitedBody lifts the connection's read deadline once the body has been read.
type limitedBody struct {
	io.ReadCloser
	conn *http.ResponseController
}

func (b *limitedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err == io.EOF {
		_ = b.conn.SetReadDeadline(time.Time{})
	}
	return n, err
}
