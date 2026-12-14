package mailstream

import (
	"encoding/json"
	"testing"
	"time"
)

// Command and probe counts are the p95 counts per 250 ms window in RC12.
// The benchmark includes taking and marshaling a window, excluding the file
// system, transport, Android scheduler, UI and other periodic diagnostics.
func BenchmarkRC13TraceWindow(b *testing.B) {
	for _, load := range []struct {
		name             string
		commands, probes int
	}{{"phone", 255, 6}, {"primary", 342, 12}} {
		for _, enabled := range []bool{false, true} {
			state := "off"
			if enabled {
				state = "on"
			}
			b.Run(load.name+"/"+state, func(b *testing.B) {
				l := &IMAPLink{}
				a := &mailAccountState{config: MailAccount{ID: "test"}, link: l}
				l.accounts = []*mailAccountState{a}
				s := &Session{link: l, cipher: &cipherPair{id: SessionID{1}}}
				if enabled {
					s.EnableFieldTrace()
					defer s.DisableFieldTrace()
				}
				p := &mailPipe{}
				p.path.ID = 14
				b.ReportAllocs()
				for b.Loop() {
					now := time.Now()
					for range load.commands {
						cmd := a.fieldAppend(p, true, time.Now(), now, 230)
						cmd.row()
						cmd.finish(nil)
					}
					for i := range load.probes {
						s.field.Load().probe(time.Now(), a.config.ID, FieldProbe{Kind: "received", Token: uint64(i + 1)})
					}
					w := s.SampleFieldTrace()
					if enabled {
						if w == nil || len(w.Commands) != load.commands || len(w.Probes) != load.probes || w.CommandDrops != 0 || w.ProbeDrops != 0 {
							b.Fatal("incomplete sample")
						}
						if _, err := json.Marshal(w); err != nil {
							b.Fatal(err)
						}
					} else if w != nil {
						b.Fatal("tracing unexpectedly active")
					}
				}
			})
		}
	}
}
