package mailstream

import (
	"encoding/json"
	"testing"
	"time"
)

func TestDirectionWindowGrantPressure(t *testing.T) {
	now := time.Now()
	d := directionCapacity{limit: 8, maximum: 8}
	if _, ok := d.update(now, 0, false); ok {
		t.Fatal("initial partial window recorded")
	}
	step := func(delay time.Duration) CompactDirectionWindow {
		t.Helper()
		now = now.Add(time.Second)
		d.observeDelay(delay)
		w, ok := d.update(now, d.consumed+25_000_000, true)
		if !ok || w.PeerConsumedDelta != 25_000_000 || w.RateBytesPerSecond != 25_000_000 || w.BackloggedUS != 1_000_000 || w.DelaySamples != 1 || w.DelayMaxUS != delay.Microseconds() || w.WorkerBefore != 8 || w.WorkerAfter != 8 {
			t.Fatalf("incorrect sampled predicates: %+v", w)
		}
		return w
	}
	for i := 0; i < 3; i++ {
		w := step(190*time.Millisecond)
		if w.BlockReason != "awaiting_second_window" || w.Pressure != 1 || w.DelayBuckets != [4]int{0,1,0,0} {
			t.Fatalf("healthy first window: %+v", w)
		}
		w = step(220*time.Millisecond)
		if w.BlockReason != "delay_above_200ms" || w.Pressure != 0 || w.GrantDemandRemainingUS != 0 || w.DelayBuckets != [4]int{0,0,1,0} {
			t.Fatalf("unhealthy second window: %+v", w)
		}
	}
	step(190*time.Millisecond)
	w := step(200*time.Millisecond)
	if w.BlockReason != "eligible" || w.Pressure != 2 || w.GrantDemandRemainingUS != 2_000_000 {
		t.Fatalf("qualified demand: %+v", w)
	}
}

func TestDirectionWindowBlockReasons(t *testing.T) {
	for _, tc := range []struct {
		name string
		busy bool
		delta uint64
		delay time.Duration
		limit int
		want string
	}{
		{"idle",false,1,100*time.Millisecond,8,"insufficient_backlog"},
		{"stalled",true,0,100*time.Millisecond,8,"no_receiver_progress"},
		{"missing_samples",true,1,0,8,"no_delay_samples"},
		{"worker_cap",true,1,100*time.Millisecond,7,"workers_below_maximum"},
	} {
		t.Run(tc.name,func(t *testing.T) {
			now:=time.Now()
			d:=directionCapacity{limit:tc.limit,maximum:8}
			d.update(now,0,false)
			d.observeDelay(tc.delay)
			w,ok:=d.update(now.Add(time.Second),tc.delta,tc.busy)
			if !ok || w.BlockReason!=tc.want {
				t.Fatalf("expected %s, got %+v",tc.want,w)
			}
		})
	}
}

func TestDirectionWindowRingBounded(t *testing.T) {
	var r compactDirectionWindowRing
	for i:=0;i<80;i++ {
		r.add(CompactDirectionWindow{WaitingBytes:int64(i)})
	}
	w:=r.snapshot()
	if len(w)!=64 || w[0].Index!=17 || w[63].Index!=80 || r.count!=80 {
		t.Fatal("incorrect bounded ring")
	}
	r.add(CompactDirectionWindow{})
	if w[0].Index!=17 || w[0].WaitingBytes!=16 {
		t.Fatal("snapshot aliased owner storage")
	}
	if _,err:=json.Marshal(w);err!=nil { t.Fatal(err) }
}
