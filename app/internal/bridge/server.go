package bridge

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"
)

// DefaultAddr is the loopback address shared with the Chrome extension's "Open in Desktop" button.
const DefaultAddr = "127.0.0.1:47832"

// OpenPayload is posted by the Chrome extension when handing a webpage/selection to the desktop app.
type OpenPayload struct {
	Title string `json:"title"`
	HTML  string `json:"html"`
	Text  string `json:"text"`
	URL   string `json:"url"`
}

// Start runs a local-only HTTP bridge on 127.0.0.1:47832 so the Chrome extension can send
// extracted web articles straight into the lightweight MyGo desktop window.
func Start(onOpen func(OpenPayload)) (closeFn func(), err error) {
	ln, err := net.Listen("tcp", DefaultAddr)
	if err != nil {
		return func() {}, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		setCORS(w, r)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"app":"Rhythmic Reading"}`))
	})
	mux.HandleFunc("/api/open", func(w http.ResponseWriter, r *http.Request) {
		setCORS(w, r)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
		var p OpenPayload
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		if onOpen != nil {
			onOpen(p)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	srv := &http.Server{Handler: mux}
	go func() {
		_ = srv.Serve(ln)
	}()
	return func() { _ = srv.Close() }, nil
}

func setCORS(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if strings.HasPrefix(origin, "chrome-extension://") || strings.HasPrefix(origin, "edge-extension://") || strings.HasPrefix(origin, "http://127.0.0.1") || strings.HasPrefix(origin, "http://localhost") {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	}
}
