// Built inside the pinned caddy-uncloud storage package. The normal Load
// deliberately tolerates stale reads, which must never renew IAM policy.
package storage

import (
	"bytes"
	"context"
	"time"

	"github.com/psviderski/uncloud/api/pb"
	"github.com/psviderski/uncloud/pkg/client"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Storage) LeaseActive(key string) bool {
	s.locksMu.Lock()
	lease := s.locks[key]
	s.locksMu.Unlock()
	return lease != nil && lease.Context().Err() == nil
}

// ConfirmState checks the exact bytes on a majority while holding the same
// lease used by Lock. Never renew policy or acknowledge a change on a minority.
func (s *Storage) ConfirmState(ctx context.Context, key string, want []byte) bool {
	if !s.LeaseActive(key) {
		return false
	}
	machines, err := s.client.ListMachines(ctx, nil)
	if err != nil || len(machines) == 0 {
		return false
	}
	if len(machines) == 1 {
		return true
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	for {
		replies := make(chan bool, len(machines))
		for _, m := range machines {
			go func() {
				target := client.ProxySingleMachineContext(ctx, m.Machine.Id)
				r, e := s.client.Caddy.Storage.Load(target, &pb.LoadCaddyStorageRequest{Key: key})
				replies <- (want == nil && status.Code(e) == codes.NotFound) || (want != nil && e == nil && bytes.Equal(r.Value, want))
			}()
		}
		matches := 0
		for range machines {
			if <-replies {
				matches++
			}
			if matches > len(machines)/2 {
				return ctx.Err() == nil && s.LeaseActive(key)
			}
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(50 * time.Millisecond):
		}
	}
}
