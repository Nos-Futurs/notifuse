package http

import (
	_ "embed"
	"net/http"
)

//go:embed signup.js
var signupScript []byte

func serveSignup(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Write(signupScript)
}
