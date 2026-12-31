package main

import (
	"encoding/json"
	"github.com/caddyserver/caddy/v2"
	"net/http"
	"slices"
	"sync"
	"time"
)

// Keep durations only, never hostnames, paths or credentials.
type samples struct {
	mu    sync.Mutex
	ns    [1024]int64
	count uint64
}

func (s *samples) observe(start time.Time) {
	d := time.Since(start).Nanoseconds()
	s.mu.Lock()
	s.ns[s.count%uint64(len(s.ns))] = d
	s.count++
	s.mu.Unlock()
}
func (s *samples) summary() map[string]any {
	s.mu.Lock()
	values := slices.Clone(s.ns[:min(s.count, uint64(len(s.ns)))])
	s.mu.Unlock()
	n := len(values)
	if n == 0 {
		return map[string]any{"n": 0}
	}
	slices.Sort(values)
	var sum float64
	for _, v := range values {
		sum += float64(v)
	}
	return map[string]any{"n": n, "p50_ns": values[(n-1)/2], "p95_ns": values[(95*n-1)/100], "mean_ns": sum / float64(n)}
}

var public, protected, fallback samples

type latency struct{}

func init() { caddy.RegisterModule(latency{}) }
func (latency) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{ID: "admin.api.perseus", New: func() caddy.Module { return latency{} }}
}
func (latency) Routes() []caddy.AdminRoute {
	return []caddy.AdminRoute{{Pattern: "/perseus/latency", Handler: caddy.AdminHandlerFunc(func(w http.ResponseWriter, r *http.Request) error {
		w.Header().Set("Content-Type", "application/json")
		return json.NewEncoder(w).Encode(map[string]any{"public": public.summary(), "protected": protected.summary(), "fallback": fallback.summary()})
	})}}
}
