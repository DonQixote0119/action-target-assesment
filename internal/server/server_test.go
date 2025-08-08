package server

import (
    "encoding/json"
    "net/http/httptest"
    "testing"
    "time"

    "github.com/DonQixote0119/action-target-assessment/internal/monitor"
)

func TestAPIMetricsEndpoint(t *testing.T) {
    mon := monitor.NewMonitor([]string{"127.0.0.1"}, 10*time.Millisecond, 5*time.Millisecond, 10)
    s := NewServer(mon)

    req := httptest.NewRequest("GET", "/api/metrics", nil)
    w := httptest.NewRecorder()
    s.Mux().ServeHTTP(w, req)

    if w.Code != 200 {
        t.Fatalf("unexpected status: %d", w.Code)
    }
    var data map[string]monitor.HostMetrics
    if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
        t.Fatalf("bad json: %v", err)
    }
    if _, ok := data["127.0.0.1"]; !ok {
        t.Fatalf("expected host in snapshot")
    }
}


