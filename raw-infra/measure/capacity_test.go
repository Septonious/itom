package measure

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestCapacityPeerAndFiveAccountTraffic(t *testing.T) {
	c, shutdown := fixture(t)
	defer shutdown()
	for i := 3; i <= 5; i++ {
		c.Accounts = append(c.Accounts, Account{fmt.Sprintf("probe%d", i), "test-password"})
	}
	c.Mode = "capacity-peer"
	c.Token = NewToken()
	c.BudgetMB = 1500
	if e := c.Validate(); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	ready := make(chan struct{})
	done := make(chan Report, 1)
	go func() {
		done <- Run(ctx, c, func(s string) {
			if strings.HasPrefix(s, "READY") {
				close(ready)
			}
		})
	}()
	select {
	case <-ready:
	case <-ctx.Done():
		t.Fatal("peer readiness")
	}
	c.Mode = "capacity"
	l := testCollector()
	if e := fieldRun(ctx, c, l, 40*time.Millisecond, func(string) {}); e != nil {
		t.Fatal(e)
	}
	if len(l.r.Field) != 18 || len(l.r.Warnings) > 0 {
		t.Fatalf("windows=%d warnings=%v", len(l.r.Field), l.r.Warnings)
	}
	if peer := <-done; peer.Result != "ok" {
		t.Fatal(peer.Result, peer.Warnings)
	}
	accounts := map[int]bool{}
	for _, p := range l.r.FieldEcho {
		if p.Result != "ok" {
			t.Fatal(p)
		}
		accounts[p.Account] = true
	}
	if len(accounts) != 5 {
		t.Fatal(accounts)
	}
	for _, w := range l.r.Field {
		if w.Result != "ok" {
			t.Fatal(w.Result)
		}
		if w.Direction == "duplex" && w.OfferedMbps == 0 {
			for _, a := range w.Accounts {
				if a.TX == 0 || a.RX == 0 {
					t.Fatal("missing account", a)
				}
			}
		}
	}
	if strings.Contains(Text(l.r), c.Token) {
		t.Fatal("token in report")
	}
}

func TestFieldGateRequiresEveryAccountAndBothDirections(t *testing.T) {
	base := FieldWindow{Direction: "duplex", WallMS: 12000, TXMbps: 55, RXMbps: 65, Result: "ok"}
	r := Report{}
	for a := 0; a < 5; a++ {
		base.Accounts = append(base.Accounts, FieldRate{a, 100, 100})
		for j := 1; j <= 5; j++ {
			start := float64(j * 2000)
			r.FieldEcho = append(r.FieldEcho, EchoPoint{a, start, start + 400, "ok"})
		}
	}
	r.Field = []FieldWindow{base}
	check := func(want string) {
		t.Helper()
		classifyField(&r, 12*time.Second)
		if r.Field[0].Gate != want {
			t.Fatal(r.Field[0].Gate, want)
		}
	}
	check("pass")
	r.Field[0].RXMbps = 49
	check("miss")
	r.Field[0].RXMbps = 65
	r.FieldEcho[0] = EchoPoint{0, 11990, 12800, "ok"}
	check("miss")
	r.FieldEcho = r.FieldEcho[1:]
	check("incomplete")
}
