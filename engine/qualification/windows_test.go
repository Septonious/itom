package qualification

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

func TestMinimumWindowBoundaries(t *testing.T) {
	const sec = time.Second
	// The only whole-second starts have 30 and 40 bytes. A half-second
	// shift loses both tied arrivals before the next delivery.
	at, n, err := MinimumWindow(sec, 4*sec, 2*sec, []Arrival{
		{0, 999}, {sec + sec/2, 4}, {sec + sec/2, 6}, {2 * sec, 20}, {3*sec + 3*sec/4, 20}, {4 * sec, 999},
	})
	if err != nil || at != sec+sec/2+1 || n != 20 {
		t.Fatal(at, n, err)
	}
	// The replacement lands exactly one window after its predecessor.
	at, n, err = MinimumWindow(0, 2*sec, sec, []Arrival{{0, 10}, {sec, 10}})
	if err != nil || at != 0 || n != 10 {
		t.Fatal(at, n, err)
	}
	at, n, err = MinimumWindow(time.Duration(math.MaxInt64-5), math.MaxInt64, 5, nil)
	if err != nil || at != math.MaxInt64-5 || n != 0 {
		t.Fatal(at, n, err)
	}
	for _, v := range [][]Arrival{{{-1, 1}}, {{0, 0}}, {{2, 1}, {1, 1}}, {{0, math.MaxUint64}, {1, 1}}} {
		if _, _, err := MinimumWindow(0, 5, 2, v); err == nil {
			t.Fatal("invalid series", v)
		}
	}
	for _, v := range [][3]time.Duration{{-1, 2, 1}, {1, 1, 1}, {3, 4, 2}, {0, 4, 0}} {
		if _, _, err := MinimumWindow(v[0], v[1], v[2], nil); err == nil {
			t.Fatal("invalid range", v)
		}
	}
}

func TestMinimumWindowEveryStart(t *testing.T) {
	r := rand.New(rand.NewPCG(27, 9))
	for range 1000 {
		var series []Arrival
		from := time.Duration(r.IntN(10))
		until := from + 1 + time.Duration(r.IntN(40))
		width := time.Duration(1 + r.IntN(int(until-from)))
		for at := time.Duration(0); at < until+5; at++ {
			for range r.IntN(3) {
				series = append(series, Arrival{at, 1 + r.Uint64N(1000)})
			}
		}
		want, least := from, uint64(math.MaxUint64)
		for s := from; s <= until-width; s++ {
			var sum uint64
			for _, a := range series {
				if a.At >= s && a.At < s+width {
					sum += a.Bytes
				}
			}
			if sum < least {
				least, want = sum, s
			}
		}
		at, n, err := MinimumWindow(from, until, width, series)
		if at != want || n != least || err != nil {
			t.Fatal(from, until, width, at, n, want, least, err)
		}
	}
}
