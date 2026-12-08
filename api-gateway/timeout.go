package main

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// The deadline is passed on with every gRPC call, so the called services give up too.
func responseTimeout(normal, slow time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// With this header the client would choose the timeout itself.
		r.Header.Del("Grpc-Timeout")

		if isUpload(r) { // uploads have their own, longer uploadTimeout
			next.ServeHTTP(w, r)
			return
		}

		timeout := normal
		if strings.HasSuffix(r.URL.Path, "/integrity") {
			timeout = slow
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func isUpload(r *http.Request) bool {
	return r.Method == http.MethodPost &&
		(r.URL.Path == "/api/files/upload" || strings.HasSuffix(r.URL.Path, "/version"))
}
