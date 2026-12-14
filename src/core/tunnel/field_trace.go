package tunnel

import (
	"context"
	"time"

	"itom.local/mailstream"
)

// Use the existing rolling trace and generation fence. Keep disk writes and
// JSON encoding off the scheduler, receipt dispatcher and four mailbox roles.
func (t *traceWriter) fieldWindows(ctx context.Context, current func() *mailstream.Session, server bool) {
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s := current()
			if s == nil {
				continue
			}
			w := s.SampleFieldTrace()
			if w == nil {
				continue
			}
			row := struct {
				Event, Revision string
				SampledAtMS     int64
				Server          bool
				Window          *mailstream.FieldWindow
			}{"field_window_v1", TransportRevision, w.WallUS / 1000, server, w}
			if server {
				_ = t.sessionRecord(s, row, false)
			} else {
				_ = t.record(row)
			}
		}
	}
}
