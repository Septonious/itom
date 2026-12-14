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
			if pinned != (i%2 == 1) || delay != 125*time.Millisecond {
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
		if len(seen) != n || adaptive != 8 || elapsed != 2*time.Second || n == 8 && attempts != 8 {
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
