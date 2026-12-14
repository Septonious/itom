package mailstream

import (
	"testing"
	"time"
)

// RC9 entered the same account again while both DATA tags were waiting.
// Exercise actual admission without waiting for a provider timeout.
func TestHomeDataTurnBacklog(t *testing.T) {
	for _, tc := range []struct {
		name                                          string
		tags, otherTags                               int32
		recent, overdue                               bool
		partial, startup, ungranted, changing, legacy bool
		want                                          int
	}{
		{name: "two pending", tags: 2, want: 1},
		{name: "one pending can pipeline", tags: 1},
		{name: "slow pipeline", tags: 1, recent: true, want: 1},
		{name: "already stalled", tags: 1, overdue: true, want: 1},
		{name: "fresh retry when idle", recent: true},
		{name: "reuse slow with spare", tags: 1, recent: true, otherTags: 2},
		{name: "slow partial stays together", tags: 1, recent: true, partial: true},
		{name: "slow first flight unchanged", tags: 1, recent: true, startup: true},
		{name: "slow excluded spare", tags: 1, recent: true, ungranted: true},
		{name: "both saturated keep rotation", tags: 2, otherTags: 2},
		{name: "partial stays together", tags: 2, partial: true},
		{name: "startup spread", tags: 2, startup: true},
		{name: "spare excluded", tags: 2, ungranted: true},
		{name: "grant in progress", tags: 2, changing: true},
		{name: "legacy order", tags: 2, legacy: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := SessionID{4}
			grant := map[string]bool{"a": true, "b": !tc.ungranted}
			l := &IMAPLink{ctx: t.Context(), attached: id, peerSession: id, grantSession: id, peers: grant, grant: grant, grantChanging: tc.changing}
			l.adaptiveAccounts.Store(!tc.legacy)
			for i, name := range []string{"a", "b"} {
				a := &mailAccountState{link: l, id: id, ready: true, writer: &mailPipe{}, bulk: make(chan mailWork, 4)}
				a.config.ID = name
				a.writer.dataPublishing.Store([]int32{tc.tags, tc.otherTags}[i])
				l.accounts = append(l.accounts, a)
			}
			now := time.Now()
			p := l.accounts[0].writer
			if tc.recent {
				p.observeDataAppend(now.Add(-402*time.Millisecond), now)
			}
			if tc.overdue {
				p.dataStarted.Store(now.Add(-175 * time.Millisecond).UnixNano())
			}
			if tc.partial {
				l.bulkPackets = 1
				l.bulkBytes = 64
			}
			if tc.startup {
				l.bulkStartupBytes = initialDeliveryWindow
			}
			l.lastBulk.Store(time.Now().UnixNano())
			if err := l.Send(t.Context(), header(sealed, id, 3), false); err != nil {
				t.Fatal(err)
			}
			if (tc.recent || tc.overdue) && tc.tags == 1 && !tc.partial && !tc.startup {
				if l.accounts[0].delayedDataSkips.Load() != 1 || l.accounts[0].delayedDataFallbacks.Load() != uint64(1-tc.want) {
					t.Error("wrong DATA counters")
				}
			}
			if len(l.accounts[tc.want].bulk) != 1 || len(l.accounts[1-tc.want].bulk) != 0 {
				t.Fatalf("want writer %d, queued %d/%d", tc.want, len(l.accounts[0].bulk), len(l.accounts[1].bulk))
			}
		})
	}
}

func TestHomeDataTurnDelayExpiry(t *testing.T) {
	now := time.Now()
	p := &mailPipe{}
	p.observeDataAppend(now.Add(-199*time.Millisecond), now)
	if p.delayedData(now) {
		t.Fatal("ordinary tag")
	}
	p.observeDataAppend(now.Add(-432*time.Millisecond), now)
	if !p.delayedData(now) || p.delayedData(now.Add(-time.Millisecond)) || p.delayedData(now.Add(2001*time.Millisecond)) || (&mailPipe{}).delayedData(now) {
		t.Fatal("delay did not stay scoped to the current pipe and window")
	}
}
