package gui

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"leandroid/internal/app"
	"leandroid/internal/env"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	s := New(&app.App{Paths: env.Paths{Root: t.TempDir()}}, "test")
	url, err := s.Listen()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.ln.Close() })
	s.base = context.Background()
	return s, url
}

func do(s *Server, method, path string, mod func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	req.Host = s.ln.Addr().String()
	req.Header.Set("X-LD-Token", s.token)
	if mod != nil {
		mod(req)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func TestGuard(t *testing.T) {
	s, _ := newTestServer(t)
	cases := []struct {
		name string
		mod  func(*http.Request)
		want int
	}{
		{"ok", nil, 200},
		{"no token", func(r *http.Request) { r.Header.Del("X-LD-Token") }, 403},
		{"wrong token", func(r *http.Request) { r.Header.Set("X-LD-Token", "nope") }, 403},
		{"dns rebinding host", func(r *http.Request) { r.Host = "evil.example:80" }, 403},
		{"foreign origin", func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") }, 403},
	}
	for _, c := range cases {
		if got := do(s, "GET", "/api/state", c.mod).Code; got != c.want {
			t.Errorf("%s: status %d, want %d", c.name, got, c.want)
		}
	}
}

func TestStaticAssetsServed(t *testing.T) {
	s, _ := newTestServer(t)
	for _, p := range []string{"/", "/app.js", "/style.css"} {
		req := httptest.NewRequest("GET", p, nil)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		if rec.Code != 200 || rec.Body.Len() == 0 {
			t.Errorf("%s: %d, %d bytes", p, rec.Code, rec.Body.Len())
		}
	}
}

func TestStateAndCatalog(t *testing.T) {
	s, _ := newTestServer(t)
	var st struct {
		Version string
		Status  struct{ SDK, AVD, Running bool }
	}
	json.Unmarshal(do(s, "GET", "/api/state", nil).Body.Bytes(), &st)
	if st.Version != "test" || st.Status.SDK || st.Status.Running {
		t.Errorf("state = %+v", st)
	}
	var cat []app.Game
	json.Unmarshal(do(s, "GET", "/api/catalog", nil).Body.Bytes(), &cat)
	if len(cat) != len(app.Catalog) {
		t.Errorf("catalog len %d", len(cat))
	}
}

func TestActionsFailCleanlyWhenNotSetUp(t *testing.T) {
	s, _ := newTestServer(t)
	for _, p := range []string{"/api/launch", "/api/store", "/api/uninstall"} {
		rec := do(s, "POST", p, func(r *http.Request) { r.Body = nopBody(`{"package":"com.a.b"}`) })
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), "error") {
			t.Errorf("%s: %d %s", p, rec.Code, rec.Body)
		}
	}
	if rec := do(s, "GET", "/api/apps", nil); rec.Code != 409 {
		t.Errorf("apps: %d", rec.Code)
	}
}

func TestInstallRejectsBadUploads(t *testing.T) {
	s, _ := newTestServer(t)
	post := func(name string) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		if name != "" {
			fw, _ := mw.CreateFormFile("file", name)
			fw.Write([]byte("data"))
		}
		mw.Close()
		return do(s, "POST", "/api/install", func(r *http.Request) {
			r.Body = nopBody(buf.String())
			r.Header.Set("Content-Type", mw.FormDataContentType())
		})
	}
	if rec := post("evil.exe"); rec.Code != 400 {
		t.Errorf("exe accepted: %d", rec.Code)
	}
	if rec := post(""); rec.Code != 400 {
		t.Errorf("empty accepted: %d", rec.Code)
	}
}

func TestJobsOneAtATimeAndLog(t *testing.T) {
	j := &Jobs{}
	release := make(chan struct{})
	job, err := j.Start(context.Background(), "first", func(ctx context.Context) error {
		j.Write([]byte("hello\n"))
		<-release
		return nil
	})
	if err != nil || job.ID != 1 {
		t.Fatal(err)
	}
	if _, err := j.Start(context.Background(), "second", func(context.Context) error { return nil }); err != errBusy {
		t.Errorf("second job not rejected: %v", err)
	}
	waitFor(t, func() bool { return strings.Contains(j.Snapshot(0).Log, "hello") })
	close(release)
	waitFor(t, func() bool { return j.Snapshot(0).Job.State == "done" })
	if snap := j.Snapshot(3); snap.Log != "lo\n" {
		t.Errorf("incremental log = %q", snap.Log)
	}
	j.Write([]byte("ignored after finish"))
	if strings.Contains(j.Snapshot(0).Log, "ignored") {
		t.Error("log written after job end")
	}
}

func TestJobErrorAndCancel(t *testing.T) {
	j := &Jobs{}
	j.Start(context.Background(), "bad", func(context.Context) error { return context.DeadlineExceeded })
	waitFor(t, func() bool { return j.Snapshot(0).Job.State == "error" })

	var wg sync.WaitGroup
	wg.Add(1)
	j.Start(context.Background(), "slow", func(ctx context.Context) error { wg.Done(); <-ctx.Done(); return ctx.Err() })
	wg.Wait()
	j.Cancel()
	waitFor(t, func() bool { return j.Snapshot(0).Job.State == "cancelled" })
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met in time")
}
