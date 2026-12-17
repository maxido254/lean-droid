// Package gui serves LeanDroid's graphical interface: a small local web app
// shown in a standalone browser window.
package gui

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"leandroid/internal/app"
	"leandroid/internal/host"
	"leandroid/internal/preset"
	"leandroid/internal/ui"
)

//go:embed web
var webFS embed.FS

// Server is the GUI backend.
type Server struct {
	App     *app.App
	Version string

	token string
	ln    net.Listener
	http  *http.Server
	jobs  *Jobs
	base  context.Context
	quit  chan struct{}
}

// New creates a Server. Call Listen, then Serve.
func New(a *app.App, version string) *Server {
	b := make([]byte, 16)
	rand.Read(b)
	return &Server{App: a, Version: version, token: hex.EncodeToString(b), jobs: &Jobs{}, quit: make(chan struct{})}
}

// Listen binds to a free port on the loopback interface and returns the URL to open.
func (s *Server) Listen() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	s.ln = ln
	return fmt.Sprintf("http://%s/?t=%s", ln.Addr().String(), s.token), nil
}

// Handler returns the HTTP handler (exposed for tests).
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(webFS, "web")
	files := http.FileServer(http.FS(sub))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		files.ServeHTTP(w, r)
	})
	api := func(path string, h http.HandlerFunc) { mux.HandleFunc("/api/"+path, s.guard(h)) }
	api("state", s.state)
	api("catalog", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, app.Catalog) })
	api("doctor", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.App.Doctor(r.Context())) })
	api("apps", s.apps)
	api("job", s.job)
	api("job/cancel", func(w http.ResponseWriter, r *http.Request) { s.jobs.Cancel(); writeJSON(w, 200, ok) })
	api("setup", s.startJob("Setting up LeanDroid", func(ctx context.Context, _ request) error { return s.App.Setup(ctx, false) }))
	api("run", s.startJob("Starting Android", func(ctx context.Context, q request) error { return s.App.RunWith(ctx, q.Preset, q.GPU, true) }))
	api("stop", s.startJob("Stopping Android", func(ctx context.Context, _ request) error { return s.App.Stop(ctx) }))
	api("wipe", s.startJob("Resetting the device", func(ctx context.Context, _ request) error { return s.App.Wipe(ctx) }))
	api("install", s.install)
	api("launch", s.act(func(ctx context.Context, q request) error { return s.App.Launch(ctx, q.Package) }))
	api("uninstall", s.act(func(ctx context.Context, q request) error { return s.App.Uninstall(ctx, q.Package) }))
	api("store", s.act(func(ctx context.Context, q request) error { return s.App.OpenStore(ctx, q.Package, q.Query) }))
	api("inspect", s.inspectPkg)
	api("diagnostics", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
		defer cancel()
		path, err := s.App.Diagnostics(ctx, host.DesktopDir(), s.Version)
		if err != nil {
			fail(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, 200, map[string]string{"path": path})
	})
	api("quit", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, ok)
		go s.Shutdown()
	})
	return mux
}

// Serve blocks until Shutdown is called or ctx ends.
func (s *Server) Serve(ctx context.Context) error {
	s.base = ctx
	ui.Out = s.jobs
	s.http = &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- s.http.Serve(s.ln) }()
	select {
	case <-ctx.Done():
	case <-s.quit:
	case err := <-errc:
		return err
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return s.http.Shutdown(shutdown)
}

// Shutdown ends Serve. Safe to call more than once.
func (s *Server) Shutdown() {
	select {
	case <-s.quit:
	default:
		close(s.quit)
	}
}

var ok = map[string]bool{"ok": true}

type request struct {
	Preset  string `json:"preset"`
	GPU     string `json:"gpu"`
	Package string `json:"package"`
	Query   string `json:"query"`
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

// guard blocks anything but this app's own page: wrong Host (DNS rebinding),
// foreign Origin, or a missing token.
func (s *Server) guard(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		own := s.ln.Addr().String()
		if r.Host != own && r.Host != "localhost:"+strings.SplitN(own, ":", 2)[1] {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if r.Header.Get("X-LD-Token") != s.token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		// Small cap for ordinary JSON posts. The upload endpoint sets its own,
		// larger limit: wrapping its body here too would cap every APK at 64 KB.
		if r.Method == http.MethodPost && r.URL.Path != "/api/install" {
			r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		}
		h(w, r)
	}
}

func decode(r *http.Request) request {
	var q request
	json.NewDecoder(r.Body).Decode(&q)
	return q
}

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	h := host.Detect()
	auto, _ := preset.Resolve("auto", h.RAMMB, h.Threads)
	writeJSON(w, 200, map[string]any{
		"version": s.Version,
		"status":  s.App.Status(r.Context()),
		"busy":    s.jobs.Busy(),
		"host":    map[string]any{"ram_mb": h.RAMMB, "threads": h.Threads},
		"auto":    auto.String(),
		"root":    s.App.Paths.Root,
	})
}

func (s *Server) apps(w http.ResponseWriter, r *http.Request) {
	pkgs, err := s.App.Packages(r.Context())
	if err != nil {
		fail(w, http.StatusConflict, err)
		return
	}
	if pkgs == nil {
		pkgs = []app.Pkg{}
	}
	writeJSON(w, 200, pkgs)
}

func (s *Server) job(w http.ResponseWriter, r *http.Request) {
	var since int
	fmt.Sscanf(r.URL.Query().Get("since"), "%d", &since)
	writeJSON(w, 200, s.jobs.Snapshot(since))
}

func (s *Server) startJob(title string, fn func(context.Context, request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		q := decode(r)
		if _, err := s.jobs.Start(s.base, title, func(ctx context.Context) error { return fn(ctx, q) }); err != nil {
			fail(w, http.StatusConflict, err)
			return
		}
		writeJSON(w, 202, ok)
	}
}

func (s *Server) act(fn func(context.Context, request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		if err := fn(ctx, decode(r)); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, 200, ok)
	}
}

func (s *Server) inspectPkg(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	sum, err := s.App.InspectPackage(ctx, decode(r).Package)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, 200, map[string]any{"summary": sum, "text": inspectText(sum)})
}

var allowedUpload = map[string]bool{".apk": true, ".xapk": true, ".apks": true, ".apkm": true}

// install receives a dropped/selected file, then installs it as a job.
func (s *Server) install(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	if s.jobs.Busy() {
		fail(w, http.StatusConflict, errBusy)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 12<<30)
	mr, err := r.MultipartReader()
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	var tmpDir, tmpFile, name string
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		if part.FileName() == "" {
			continue
		}
		name = filepath.Base(strings.ReplaceAll(part.FileName(), `\`, "/"))
		ext := strings.ToLower(filepath.Ext(name))
		if !allowedUpload[ext] {
			fail(w, http.StatusBadRequest, errors.New("choose an .apk, .xapk, .apks or .apkm file"))
			return
		}
		if tmpDir, err = os.MkdirTemp("", "leandroid-upload-"); err != nil {
			fail(w, http.StatusInternalServerError, err)
			return
		}
		tmpFile = filepath.Join(tmpDir, "upload"+ext)
		f, err := os.Create(tmpFile)
		if err == nil {
			_, err = io.Copy(f, part)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
		}
		if err != nil {
			os.RemoveAll(tmpDir)
			fail(w, http.StatusBadRequest, err)
			return
		}
		break
	}
	if tmpFile == "" {
		fail(w, http.StatusBadRequest, errors.New("no file received"))
		return
	}
	_, err = s.jobs.Start(s.base, "Installing "+name, func(ctx context.Context) error {
		defer os.RemoveAll(tmpDir)
		return s.App.Install(ctx, tmpFile)
	})
	if err != nil {
		os.RemoveAll(tmpDir)
		fail(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, 202, ok)
}
