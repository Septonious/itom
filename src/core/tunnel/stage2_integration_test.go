package tunnel

import (
	"context"
	"slices"
	"testing"
	"time"

	"itom.local/mailstream"
)

func TestStageTwoConstrainedAssignments(t *testing.T) {
	a := sessionAdmission{limit: 2, accounts: []string{"a", "b", "c", "d"}, owners: map[string]int{}}
	release, e := a.acquire("first")
	if e != nil {
		t.Fatal(e)
	}
	defer release()
	done, e := a.acquire("second")
	if e != nil {
		t.Fatal(e)
	}
	defer done()
	if !slices.Equal(a.grant("first"), []string{"a", "b"}) || !slices.Equal(a.grant("second"), []string{"c", "d"}) {
		t.Fatal(a.grants)
	}
	a.setScope("second", 2, []string{"a", "b"})
	if !slices.Equal(a.grant("first"), []string{"c", "d"}) || !slices.Equal(a.grant("second"), []string{"a", "b"}) {
		t.Fatal(a.grants)
	}
}
func TestStageTwoRealEcho(t *testing.T) {
	c := new(Client)
	start := time.Now()
	for i, ms := range []int{120, 160, 180, 210, 220} {
		d := time.Duration(ms) * time.Millisecond
		r := mailstream.PathProbeResult{Started: start, Completed: start.Add(d), Token: uint64(i + 1), RTT: d}
		c.recordPathRTT(r)
		c.recordPathRTT(r)
	}
	c.recordPathRTT(mailstream.PathProbeResult{Started: start, Completed: start.Add(time.Second), Token: 6, Err: context.DeadlineExceeded})
	s := c.echo.snapshot(start.Add(2 * time.Second))
	if s.Replies != 5 || s.Timeouts != 1 || s.MinMS != 120 || s.MedianMS != 180 || s.P95MS != 220 || s.MaxMS != 220 {
		t.Fatal(s)
	}
	if s := c.echo.snapshot(start.Add(32 * time.Second)); s.Replies != 0 {
		t.Fatal(s)
	}
}
