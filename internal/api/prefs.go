package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

// UI preferences (language for now), kept in the user's config folder so they
// survive a reset of the WebView's own storage:
// macOS ~/Library/Application Support/HK-DM40-View/prefs.json,
// Windows %AppData%\HK-DM40-View\prefs.json.
var prefsMu sync.Mutex

func prefsPath() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "HK-DM40-View", "prefs.json")
}

func loadPrefs() map[string]any {
	p := map[string]any{}
	if f := prefsPath(); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			_ = json.Unmarshal(b, &p)
		}
	}
	return p
}

func (s *Server) prefsRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/prefs", func(w http.ResponseWriter, r *http.Request) {
		prefsMu.Lock()
		defer prefsMu.Unlock()
		writeJSON(w, 200, loadPrefs())
	})
	m.HandleFunc("POST /api/prefs", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		prefsMu.Lock()
		defer prefsMu.Unlock()
		p := loadPrefs()
		for k, v := range in {
			if k == "lang" { // only known keys are stored
				if s, ok := v.(string); ok && (s == "zh" || s == "en" || s == "ja") {
					p[k] = s
				}
			}
		}
		f := prefsPath()
		if f == "" {
			writeJSON(w, 500, map[string]string{"error": "no config dir"})
			return
		}
		_ = os.MkdirAll(filepath.Dir(f), 0o755)
		b, _ := json.MarshalIndent(p, "", "  ")
		if err := os.WriteFile(f, b, 0o644); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, p)
	})
}
