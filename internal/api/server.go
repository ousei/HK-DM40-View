// Package api serves the local HTTP API (127.0.0.1 only), SSE events and the embedded UI.
package api

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"dm40studio/internal/apiclient"
	"dm40studio/internal/engine"
	"dm40studio/internal/link"
)

const DefaultPort = apiclient.DefaultPort

//go:embed web
var webFS embed.FS

type Server struct {
	E        *engine.Engine
	Port     int
	OnTarget func(string) // persist the chosen device
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

func fail(w http.ResponseWriter, err error) {
	writeJSON(w, 400, map[string]string{"error": err.Error()})
}

func qf(r *http.Request, k string, def float64) float64 {
	if v, err := strconv.ParseFloat(r.URL.Query().Get(k), 64); err == nil {
		return v
	}
	return def
}

// guard: only same-origin pages and non-browser local clients may call the API.
func (s *Server) guard(h http.Handler) http.Handler {
	own := map[string]bool{fmt.Sprintf("127.0.0.1:%d", s.Port): true, fmt.Sprintf("localhost:%d", s.Port): true}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !own[r.Host] {
			http.Error(w, "forbidden host", 403)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && !own[strings.TrimPrefix(o, "http://")] {
			http.Error(w, "forbidden origin", 403)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	e := s.E
	sub, _ := fs.Sub(webFS, "web")
	m.Handle("GET /", http.FileServer(http.FS(sub)))

	s.prefsRoutes(m)
	m.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, e.Status()) })
	m.HandleFunc("GET /api/info", func(w http.ResponseWriter, r *http.Request) {
		exe, _ := os.Executable()
		// prefer the console build next to the GUI build for MCP/CLI use
		if c := filepath.Join(filepath.Dir(exe), "hkdm40.exe"); fileExists(c) {
			exe = c
		}
		writeJSON(w, 200, map[string]any{"exe": exe, "port": s.Port})
	})
	m.HandleFunc("GET /api/firmware", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, listFirmware()) })
	m.HandleFunc("POST /api/firmware/open", func(w http.ResponseWriter, r *http.Request) {
		if err := openFolder(firmwareDir()); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	m.HandleFunc("GET /api/devices", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, link.List()) })
	m.HandleFunc("POST /api/connect", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Target string }
		_ = json.NewDecoder(r.Body).Decode(&b)
		if b.Target == "" {
			b.Target = "auto"
		}
		e.SetTarget(b.Target)
		if s.OnTarget != nil {
			s.OnTarget(b.Target)
		}
		writeJSON(w, 200, e.Status())
	})
	m.HandleFunc("POST /api/disconnect", func(w http.ResponseWriter, r *http.Request) {
		e.SetTarget("")
		writeJSON(w, 200, e.Status())
	})
	m.HandleFunc("POST /api/interval", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Seconds float64 }
		_ = json.NewDecoder(r.Body).Decode(&b)
		e.SetInterval(time.Duration(b.Seconds * float64(time.Second)))
		writeJSON(w, 200, e.Status())
	})

	m.HandleFunc("GET /api/reading", func(w http.ResponseWriter, r *http.Request) {
		if l := e.Latest(); l != nil {
			writeJSON(w, 200, l)
			return
		}
		writeJSON(w, 503, map[string]any{"error": "暂无读数", "status": e.Status()})
	})
	m.HandleFunc("GET /api/history", func(w http.ResponseWriter, r *http.Request) {
		h := e.History(qf(r, "seconds", 0), int(qf(r, "limit", 2000)))
		if h == nil { // encode an empty history as [] rather than null
			writeJSON(w, 200, []any{})
			return
		}
		writeJSON(w, 200, h)
	})
	m.HandleFunc("GET /api/stats", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, engine.ComputeStats(e.History(qf(r, "seconds", 60), 0)))
	})
	m.HandleFunc("DELETE /api/history", func(w http.ResponseWriter, r *http.Request) {
		e.ClearHistory()
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	m.HandleFunc("POST /api/dmm", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Action string
			On     *bool
			Gear   string
			Range  int
		}
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			fail(w, err)
			return
		}
		res, err := e.DMMCommand(b.Action, b.On, b.Gear, b.Range)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, res)
	})

	m.HandleFunc("GET /api/scope", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("fresh") == "1" || e.LatestScope() == nil {
			fr, err := e.CaptureScope()
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, 200, fr)
			return
		}
		writeJSON(w, 200, e.LatestScope())
	})
	m.HandleFunc("POST /api/scope", func(w http.ResponseWriter, r *http.Request) {
		var b engine.ScopeSet
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			fail(w, err)
			return
		}
		if err := e.ScopeApply(b); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	m.HandleFunc("POST /api/scope/live", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ On bool }
		_ = json.NewDecoder(r.Body).Decode(&b)
		e.SetScopeLive(b.On)
		writeJSON(w, 200, e.Status())
	})
	m.HandleFunc("GET /api/gen", func(w http.ResponseWriter, r *http.Request) {
		g, err := e.Generator()
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, g)
	})
	m.HandleFunc("POST /api/gen", func(w http.ResponseWriter, r *http.Request) {
		var b engine.GenSet
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			fail(w, err)
			return
		}
		g, err := e.GenApply(b)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, g)
	})
	m.HandleFunc("POST /api/scpi", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Cmd string }
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			fail(w, err)
			return
		}
		out, err := e.SCPI(b.Cmd)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, map[string]string{"reply": out})
	})

	m.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		fl, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "no streaming", 500)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		ch, cancel := e.Subscribe(r.URL.Query().Get("scope") == "1")
		defer cancel()
		send := func(ev engine.Event) {
			b, _ := json.Marshal(ev)
			fmt.Fprintf(w, "data: %s\n\n", b)
			fl.Flush()
		}
		send(engine.Event{Type: "status", Data: e.Status()})
		if l := e.Latest(); l != nil {
			send(engine.Event{Type: "reading", Data: l})
		}
		ping := time.NewTicker(15 * time.Second)
		defer ping.Stop()
		for {
			select {
			case ev := <-ch:
				send(ev)
			case <-ping.C:
				fmt.Fprint(w, ": ping\n\n")
				fl.Flush()
			case <-r.Context().Done():
				return
			}
		}
	})
	return s.guard(m)
}

// Listen binds 127.0.0.1:port; returns an error if another instance holds it.
func (s *Server) Listen() (net.Listener, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", s.Port))
	if err != nil {
		return nil, errors.New("端口被占用 (可能已有实例在运行)")
	}
	return ln, nil
}

func (s *Server) Serve(ln net.Listener) error {
	return (&http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}).Serve(ln)
}
