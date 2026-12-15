package tunnel

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"itom.local/mailstream"
)

func TestRC7ProbeBudgetAndCoverage(t *testing.T) {
	for n := 2; n <= 20; n++ {
		var clock probeClock
		ids := make([]string, n)
		for i := range ids {
			ids[i] = fmt.Sprintf("a%02d", i+1)
		}
		last := ""
		seen := map[string]bool{}
		adaptive, attempts := 0, 0
		var elapsed time.Duration
		for i := 0; i < 16; i++ {
			pinned, delay := clock.take()
			if pinned != (i%2 == 1) || delay != 250*time.Millisecond {
				t.Fatal("colliding clocks", i, delay)
			}
			elapsed += delay
			if !pinned {
				adaptive++
				continue
			}
			group := nextProbeGroup(ids, last)
			last = group[len(group)-1]
			attempts += len(group)
			for _, id := range group {
				seen[id] = true
			}
		}
		if len(seen) != n || adaptive != 8 || elapsed != 4*time.Second || n == 8 && attempts != 8 {
			t.Fatalf("n=%d sampled=%d adaptive=%d pinned=%d time=%v", n, len(seen), adaptive, attempts, elapsed)
		}
	}
}

func TestRC7MedianDoesNotHideSlowSecondSample(t *testing.T) {
	now := time.Now()
	var h accountRTTHistory
	for i, d := range []time.Duration{210, 615} {
		h.record(mailstream.PathProbeResult{Token: uint64(i + 1), Completed: now, RTT: d * time.Millisecond})
	}
	if got := h.snapshot(now); got.MinMS != 210 || got.MedianMS != 413 || got.P95MS != 615 || got.MaxMS != 615 || got.Samples != 2 {
		t.Fatal(got)
	}
}

func TestRC7GrantPreference(t *testing.T) {
	now := time.Now()
	var ids []string
	var lines []mailstream.MailAccountSnapshot
	for i := 1; i <= 20; i++ {
		id := fmt.Sprintf("line-%02d", i)
		ids = append(ids, id)
		lines = append(lines, mailstream.MailAccountSnapshot{Account: id, Ready: true, BulkHeadroomBytes: 32 << 20})
		got := grantPreferenceAt(ids, lines, now)
		sorted := slices.Clone(got)
		slices.Sort(sorted)
		if !slices.Equal(sorted, ids) {
			t.Fatalf("lost or duplicated member %v", got)
		}
		if i >= 2 && !slices.Equal(got[:2], ids[:2]) {
			t.Fatal("bootstrap changed", got)
		}
	}
	ids, lines = ids[:15], lines[:15]
	preferred := func() []string { return grantPreferenceAt(ids, lines, now) }
	want := []string{ids[0], ids[1], ids[2], ids[3], ids[4], ids[5], ids[8], ids[9]}
	if got := preferred(); !slices.Equal(got[:8], want) {
		t.Fatal(got)
	}
	a := &sessionAdmission{accounts: ids, limit: 2, owners: map[string]int{}}
	release, e := a.acquirePreferred("first", preferred())
	if e != nil {
		t.Fatal(e)
	}
	defer release()
	a.setScope("first", 8, ids)
	release2, e := a.acquirePreferred("second", preferred())
	if e != nil {
		t.Fatal(e)
	}
	defer release2()
	first, second := a.grant("first"), a.grant("second")
	if !slices.Equal(first, want) || len(second) != 7 {
		t.Fatal(first, second)
	}
	for _, id := range first {
		if slices.Contains(second, id) {
			t.Fatal("unexpected overlap")
		}
	}
	a.setScope("first", 2, ids[2:6])
	if g := a.grant("first"); len(g) != 2 || !slices.Contains(ids[2:6], g[0]) || !slices.Contains(ids[2:6], g[1]) {
		t.Fatal(g)
	}
	lines[8].PeerUnavailable = true
	lines[9].Ready = false
	lines[10].BulkBlocked = true
	lines[11].ControlBackpressure = true
	lines[12].StoragePressure = true
	lines[13].BulkHeadroomBytes = 1
	lines[14].WriterRecovering = true
	if got := preferred(); !slices.Equal(got[:8], ids[:8]) {
		t.Fatal("unsafe standby", got)
	}
}

func TestRC7RejoinUsesRecentService(t *testing.T) {
	now := time.Now()
	var ids []string
	lines := map[string]mailstream.MailAccountSnapshot{}
	for i := 0; i < 10; i++ {
		id := fmt.Sprint(i)
		ids = append(ids, id)
		lines[id] = mailstream.MailAccountSnapshot{ControlAppended: 10, ControlPublicationAtMS: now.UnixMilli(), ControlPublicationMeanUS: int64(90000 + 1000*i)}
	}
	got := slices.Clone(ids)
	diversifyReady(got, 8, lines, now)
	if !slices.Equal(got, ids) {
		t.Fatal("worse observed service", got)
	}
	diversifyReady(got, 8, lines, now.Add(time.Minute))
	if slices.Equal(got, ids) {
		t.Fatal("stale service prevented exploration")
	}
}

func TestRC7ReplaysRC6StorageRollback(t *testing.T) {
	a, m := storageFixture(t)
	// session_ready and the following two controller ticks. Headroom alone
	// appeared ample, but this line had >16 MiB of inherited reservations.
	grant := a.grant("one")
	inv := map[string]mailstream.MailAccountSnapshot{}
	for i, l := range m.Lines {
		if i == 8 {
			l.RecoveredBytes = 17783416
			l.BulkHeadroomBytes = 48801160
			l.StoragePressure = true
		}
		l.Data, l.Writer, l.ControlWriter = true, true, true
		inv[l.Account] = l
		m.Lines[i] = l
	}
	if got := initialGrantPreference(a.accounts, m.Lines)[:8]; slices.Contains(got, "a09") || !slices.Contains(got, "a10") || !slices.Contains(got, "a11") {
		t.Fatal(got)
	}
	spare := a.readySpares("one", grant, nil, inv)
	if !slices.Equal(spare, a.accounts[9:]) {
		t.Fatal("borrowed distressed line", spare)
	}
	// Existing controller must still treat pressure after admission as severe.
	m.Lines[8].Allocated = true
	if o := new(capacityObserver).observe(time.Now(), m, mailstream.Snapshot{}, 0, 0); o.Severe || o.Ready != 9 {
		t.Fatal("unrelated pressure", o)
	}
	m.Lines[8].PeerStoragePressure = true
	if o := new(capacityObserver).observe(time.Now(), m, mailstream.Snapshot{}, 0, 0); !o.Severe {
		t.Fatal(o)
	}
	l := inv["a09"]
	l.StoragePressure = false
	inv["a09"] = l
	if got := a.readySpares("one", grant, map[string]bool{"a10": true}, inv); got[0] != "a09" || slices.Contains(got, "a10") {
		t.Fatal("recovered or occupied", got)
	}
}

func TestRC7CoverBusyPublisherWithoutReplacingNextSample(t *testing.T) {
	var sweep pinnedSweep
	ids := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	now := time.Now()
	var calls []string
	start := func(id string) bool { calls = append(calls, id); return id != "b" && id != "e" }
	for i := range 4 {
		at := now.Add(time.Duration(i) * accountGroupTick)
		sweep.offer(at, ids, start)
		if d := sweep.nextCheck(at); d > 0 {
			sweep.recheck(at.Add(d), start)
		}
	}
	if !slices.Equal(calls, []string{"a", "b", "b", "c", "d"}) {
		t.Fatal(calls)
	}
	sweep.offer(now, ids, start)
	sweep.offer(now.Add(accountGroupTick), []string{"c", "f", "g"}, start)
	if !slices.Equal(calls[5:], []string{"e", "f"}) {
		t.Fatal("retired account retried", calls)
	}
	sweep.offer(now, nil, start)
	if sweep != (pinnedSweep{}) {
		t.Fatal("obsolete grant retained", sweep)
	}
}

func TestRC7ProbePeakAndLongRunBound(t *testing.T) {
	for n := 2; n <= 20; n++ {
		ids := make([]string, n)
		for i := range ids {
			ids[i] = fmt.Sprintf("a%02d", i)
		}
		var s pinnedSweep
		successes := 0
		for tick := range 160 {
			calls := 0
			s.offer(time.Now(), ids, func(id string) bool {
				calls++
				if (tick+int(id[2]))%3 == 0 {
					return false
				}
				successes++
				return true
			})
			if calls > (n+4)/5 || successes > (tick+1)*((n+7)/8) {
				t.Fatalf("n=%d tick=%d calls=%d successes=%d", n, tick, calls, successes)
			}
		}
	}
}

func TestProbeAdmissionRechecksStayInSlot(t *testing.T) {
	now := time.Now()
	ids := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	for _, ready := range []int{1, 2, 3, 4} {
		var s pinnedSweep
		calls := 0
		start := func(id string) bool {
			if id != "a" {
				t.Fatal(id)
			}
			calls++
			return calls >= ready
		}
		s.offer(now, ids, start)
		at := now
		for i := 0; i < 4; i++ {
			d := s.nextCheck(at)
			if d == 0 {
				break
			}
			at = at.Add(d)
			s.recheck(at, start)
		}
		if calls != min(ready, 3) || at.Sub(now) > 150*time.Millisecond || s.nextCheck(at) != 0 {
			t.Fatal(ready, calls, at.Sub(now))
		}
	}
	var s pinnedSweep
	s.offer(now, ids, func(string) bool { return false })
	s.recheck(now.Add(time.Second), func(string) bool { t.Fatal("late burst"); return true })
	if s.nextCheck(now.Add(time.Second)) != 0 {
		t.Fatal("rescheduled old slot")
	}
}

func TestPinnedSweepBusySnapshotKeepsOnlyCursor(t *testing.T) {
	var s pinnedSweep
	var calls []string
	now := time.Now()
	start := func(id string) bool { calls = append(calls, id); return id != "c" }
	offer := func(active []string, complete bool) {
		now = now.Add(accountGroupTick)
		s.offerSnapshot(now, active, complete, start)
	}
	for range 3 {
		offer([]string{"a", "b", "c", "d"}, true)
	}
	s.recheck(now.Add(60*time.Millisecond), start)
	if s.deferred != "c" || s.rechecks != 1 {
		t.Fatal("expected a pending recheck", s)
	}
	for range 2 {
		offer(nil, false)
		if s != (pinnedSweep{last: "c"}) || s.nextCheck(now) != 0 {
			t.Fatal("carried work across a busy slot", s)
		}
	}
	// Only a member of the fresh list can be selected, even when it is partial.
	offer([]string{"a", "e", "f"}, false)
	offer([]string{"a", "b", "e", "f"}, true)
	if !slices.Equal(calls, []string{"a", "b", "c", "c", "e", "f"}) {
		t.Fatal("skipped or replayed a slot", calls)
	}
	offer(nil, true)
	if s != (pinnedSweep{}) {
		t.Fatal("retained cursor after confirmed empty snapshot", s)
	}
}
