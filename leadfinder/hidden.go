// The "already seen" list: agencies the user hid so later searches leave them out.
// Kept as a small JSON file in the user's settings folder, so it survives restarts and
// app updates (the browser's own storage would not: the page's port changes every run).
package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type hiddenEntry struct {
	Name     string `json:"name"`
	State    string `json:"state"`
	HiddenOn string `json:"hidden_on"`
}

type hiddenFile struct {
	Version  int                    `json:"version"`
	Agencies map[string]hiddenEntry `json:"agencies"`
}

var (
	hiddenMu  sync.Mutex
	hidden    map[string]hiddenEntry // nil until first loaded
	npiFormat = regexp.MustCompile(`^\d{10}$`)
)

func hiddenPath() string {
	if p := os.Getenv("LEADFINDER_HIDDEN_FILE"); p != "" { // for testing
		return p
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "LeadFinder", "hidden-agencies.json")
}

// loadHidden reads the file once; callers hold hiddenMu.
func loadHidden() map[string]hiddenEntry {
	if hidden != nil {
		return hidden
	}
	hidden = map[string]hiddenEntry{}
	if b, err := os.ReadFile(hiddenPath()); err == nil {
		var f hiddenFile
		if json.Unmarshal(b, &f) == nil && f.Agencies != nil {
			hidden = f.Agencies
		}
	}
	return hidden
}

// saveHidden writes to a temp file and renames it, so a crash never leaves half a file.
func saveHidden() error {
	p := hiddenPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(hiddenFile{Version: 1, Agencies: hidden}, "", " ")
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

type hiddenAdd struct {
	NPI   string `json:"npi"`
	Name  string `json:"name"`
	State string `json:"state"`
}

func hiddenRoutes(m *http.ServeMux) {
	// GET: the whole list. POST {add:[...], remove:[...]}: change it, then return it.
	m.HandleFunc("/api/hidden", func(w http.ResponseWriter, r *http.Request) {
		hiddenMu.Lock()
		defer hiddenMu.Unlock()
		h := loadHidden()
		if r.Method == "POST" {
			// Requiring JSON means another website can't change the list behind the user's back
			// (browsers won't send a cross-site JSON POST without asking this server first).
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				writeJSON(w, 415, map[string]string{"error": "expected JSON"})
				return
			}
			var req struct {
				Add    []hiddenAdd `json:"add"`
				Remove []string    `json:"remove"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<20)).Decode(&req); err != nil {
				writeJSON(w, 400, map[string]string{"error": "bad request"})
				return
			}
			today := time.Now().Format("2006-01-02")
			added := 0
			for _, a := range req.Add {
				if !npiFormat.MatchString(a.NPI) {
					continue
				}
				old, had := h[a.NPI]
				e := hiddenEntry{Name: a.Name, State: a.State, HiddenOn: today}
				if had { // keep the original date and any name we already knew
					e.HiddenOn = old.HiddenOn
					if e.Name == "" {
						e.Name = old.Name
					}
					if e.State == "" {
						e.State = old.State
					}
				} else {
					added++
				}
				h[a.NPI] = e
			}
			removed := 0
			for _, n := range req.Remove {
				if _, ok := h[n]; ok {
					delete(h, n)
					removed++
				}
			}
			if err := saveHidden(); err != nil {
				writeJSON(w, 500, map[string]string{"error": "Couldn’t save the hidden list: " + err.Error()})
				return
			}
			writeJSON(w, 200, map[string]any{"agencies": h, "added": added, "removed": removed})
			return
		}
		writeJSON(w, 200, map[string]any{"agencies": h})
	})
}
