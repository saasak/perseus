package main

import (
	"encoding/json"
	"fmt"
	"os"
	"text/tabwriter"
)

func (u upgrader) latency() error {
	c, err := u.inspect("caddy")
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "CONTAINER\tPATH\tN\tP50 (ms)\tP95 (ms)\tMEAN (ms)")
	for _, id := range c.ids {
		raw, err := u.command("exec", "-T", "--container", id, "caddy", "curl", "-fsS", "--max-time", "5", "--unix-socket", "/run/caddy/admin.sock", "http://localhost/perseus/latency").Output()
		if err != nil {
			return fmt.Errorf("read Caddy latency on %s: %w", id, err)
		}
		var data map[string]struct {
			N    int
			P50  float64 `json:"p50_ns"`
			P95  float64 `json:"p95_ns"`
			Mean float64 `json:"mean_ns"`
		}
		if err = json.Unmarshal(raw, &data); err != nil {
			return err
		}
		for _, path := range []string{"public", "protected", "fallback"} {
			s, ok := data[path]
			if !ok {
				return fmt.Errorf("missing %s latency", path)
			}
			if s.N == 0 {
				fmt.Fprintf(w, "%s\t%s\t0\t-\t-\t-\n", id, path)
				continue
			}
			fmt.Fprintf(w, "%s\t%s\t%d\t%.4f\t%.4f\t%.4f\n", id, path, s.N, s.P50/1e6, s.P95/1e6, s.Mean/1e6)
		}
	}
	return w.Flush()
}
