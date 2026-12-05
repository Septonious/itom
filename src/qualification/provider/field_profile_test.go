package main

import (
	"bytes"
	"io"
	"testing"
	"time"
)

type testLiteral struct {
	*bytes.Reader
	size int64
}

func (l testLiteral) Size() int64 { return l.size }

func TestFieldAppendServiceSeparatedFromWireAndVisibility(t *testing.T) {
	var distinct = map[appendTiming]bool{}
	for _, server := range []bool{false, true} {
		for _, control := range []bool{false, true} {
			var tails int
			for i := uint64(1); i <= 40; i++ {
				early := fieldAppendTiming(server, control, "a03", i, false)
				late := fieldAppendTiming(server, control, "a03", i, true)
				if early.visibility <= 0 || early.confirmation <= 0 || late.confirmation != 0 || late.visibility != early.visibility+early.confirmation {
					t.Fatalf("invalid visibility/confirmation split %+v %+v", early, late)
				}
				if late.visibility >= 100*time.Millisecond {
					tails++
				}
				if late.visibility > 170*time.Millisecond {
					t.Fatalf("service outside calibrated hypothesis %v", late.visibility)
				}
				distinct[early] = true
			}
			if tails < 2 {
				t.Fatal("missing provider service tails")
			}
		}
	}
	if len(distinct) < 12 {
		t.Fatal("constant service model")
	}
	different := false
	for i := uint64(1); i <= 20; i++ {
		if fieldAppendTiming(false, true, "a01", i, false) != fieldAppendTiming(false, true, "a02", i, false) {
			different = true
		}
	}
	if !different {
		t.Fatal("account timing synchronized")
	}
}

func TestFieldAppendVisibilityWaitsForCompleteLiteral(t *testing.T) {
	body := []byte("1234567890")
	d := &delayedLiteral{LiteralReader: testLiteral{bytes.NewReader(body), int64(len(body))}, remaining: int64(len(body)), delay: 20 * time.Millisecond}
	first := make([]byte, 3)
	if _, err := io.ReadFull(d, first); err != nil {
		t.Fatal(err)
	}
	if d.delay == 0 || d.remaining != 7 {
		t.Fatal("service applied before complete literal")
	}
	start := time.Now()
	rest, err := io.ReadAll(d)
	if err != nil || string(append(first, rest...)) != string(body) {
		t.Fatal("literal corruption", err)
	}
	if time.Since(start) < 20*time.Millisecond || d.delay != 0 || d.remaining != 0 {
		t.Fatal("missing or repeated commit service")
	}
}

func TestRC4ControlPollTailDeterministic(t *testing.T) {
	for _, account := range []string{"a01", "a02", "a08"} {
		var long, short int
		for i := uint64(1); i <= 100; i++ {
			switch d := fieldControlPollTail(account, i); d {
			case 200 * time.Millisecond:
				long++
			case 60 * time.Millisecond:
				short++
			case 0:
			default:
				t.Fatal("unexpected delay", d)
			}
		}
		if long != 1 || short != 4 {
			t.Fatalf("%s: %d long and %d short", account, long, short)
		}
	}
}
