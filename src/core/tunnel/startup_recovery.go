package tunnel

import (
	"context"
	"time"

	"itom.local/mailstream"
	"itom.local/mailstream/v160"
)

// Fenced ownership remains charged if a provider cannot prove deletion.
// A stale mailbox must not gate unrelated fresh authenticated sessions.
func recoverStartupDebt(ctx context.Context, registry *v160.Registry, accounts []mailstream.MailAccount, client bool, trace *traceWriter) error {
	if _, err := registry.FencedSessions(); err != nil {
		return err
	}
	recovery, stop := context.WithTimeout(ctx, time.Second)
	defer stop()
	if err := mailstream.RecoverCompactRegistry(recovery, registry, accounts, client); err != nil {
		_ = trace.record(map[string]any{"Event": "startup_recovery_deferred", "Revision": TransportRevision, "Code": failureCode(err), "SampledAtMS": time.Now().UnixMilli()})
	}
	return ctx.Err()
}
