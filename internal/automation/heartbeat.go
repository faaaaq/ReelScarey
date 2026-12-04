package automation

import (
	"context"
	"log/slog"
	"runtime/debug"
	"time"
)

// jobHeartbeat renews a claimed job's lease until the work context ends. It
// runs in a nested goroutine, so a panic here must never unwind the process:
// the panic is logged, markFailed records the failure and must leave the same
// claimable terminal state the runner's normal failure path writes (lease
// released, bounded retry time), and the work context is cancelled so the pass
// stops. The supervisor loop keeps running with its normal retry delay.
func jobHeartbeat(ctx context.Context, cancel context.CancelFunc, every time.Duration, markFailed func(), renew func(context.Context) error) {
	defer func() {
		if r := recover(); r != nil {
			slog.Default().Error("automation job heartbeat panic", "panic", r, "stack", string(debug.Stack()))
			if markFailed != nil {
				markFailed()
			}
			cancel()
		}
	}()
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := renew(ctx); err != nil {
				cancel()
				return
			}
		}
	}
}
