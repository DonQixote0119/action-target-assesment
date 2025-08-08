package server

import (
    "embed"
    "encoding/json"
    "io/fs"
    "log"
    "net/http"
    "time"

    "github.com/DonQixote0119/action-target-assessment/internal/monitor"
)

//go:embed web/*
var embeddedWebFS embed.FS

type Server struct {
    mon *monitor.Monitor
    mux *http.ServeMux
}

func NewServer(m *monitor.Monitor) *Server {
    s := &Server{mon: m, mux: http.NewServeMux()}
    s.routes()
    return s
}

func (s *Server) routes() {
    // Static files
    sub, err := fs.Sub(embeddedWebFS, "web")
    if err != nil {
        log.Fatalf("failed to sub fs: %v", err)
    }
    staticSub, err := fs.Sub(sub, "static")
    if err != nil {
        log.Fatalf("failed to sub static fs: %v", err)
    }
    fileServer := http.FileServer(http.FS(staticSub))
    s.mux.Handle("/static/", http.StripPrefix("/static/", fileServer))
    s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
        data, err := fs.ReadFile(sub, "index.html")
        if err != nil {
            http.NotFound(w, r)
            return
        }
        w.Header().Set("Content-Type", "text/html; charset=utf-8")
        _, _ = w.Write(data)
    })

    // JSON snapshot
    s.mux.HandleFunc("/api/metrics", func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "application/json")
        _ = json.NewEncoder(w).Encode(s.mon.Snapshot())
    })

    // SSE stream of updates
    s.mux.HandleFunc("/events", s.handleSSE)

    // Health
    s.mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
}

func (s *Server) ListenAndServe(addr string) error {
    srv := &http.Server{
        Addr:              addr,
        Handler:           s.mux,
        ReadHeaderTimeout: 5 * time.Second,
    }
    log.Printf("Web UI listening on %s", addr)
    return srv.ListenAndServe()
}

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
    flusher, ok := w.(http.Flusher)
    if !ok {
        http.Error(w, "streaming unsupported", http.StatusInternalServerError)
        return
    }
    w.Header().Set("Content-Type", "text/event-stream")
    w.Header().Set("Cache-Control", "no-cache")
    w.Header().Set("Connection", "keep-alive")

    updates, unsubscribe := s.mon.Subscribe()
    defer unsubscribe()

    ctx := r.Context()
    for {
        select {
        case <-ctx.Done():
            return
        case snap := <-updates:
            data, _ := json.Marshal(snap)
            _, _ = w.Write([]byte("data: "))
            _, _ = w.Write(data)
            _, _ = w.Write([]byte("\n\n"))
            flusher.Flush()
        case <-time.After(10 * time.Second):
            // heartbeat to keep connection alive
            _, _ = w.Write([]byte(": keep-alive\n\n"))
            flusher.Flush()
        }
    }
}


