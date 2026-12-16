package gui

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"testing"
)

// Real APKs are far bigger than the 64 KB limit that guard puts on ordinary
// POST bodies. Uploads must not be capped by it (this used to make every
// install fail in the browser with "Failed to fetch").
func TestInstallAcceptsLargeUpload(t *testing.T) {
	s, _ := newTestServer(t)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "game.apk")
	fw.Write(bytes.Repeat([]byte("x"), 512<<10)) // 512 KB, well over 64 KB
	mw.Close()
	rec := do(s, "POST", "/api/install", func(r *http.Request) {
		r.Body = nopBody(buf.String())
		r.Header.Set("Content-Type", mw.FormDataContentType())
	})
	if rec.Code != 202 {
		t.Fatalf("large upload rejected: %d %s", rec.Code, rec.Body.String())
	}
}
