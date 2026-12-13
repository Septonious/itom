package mailstream

import (
	"fmt"
	"testing"
	"time"
)

// The first permitted writer must not inherit the turns of seven parked
// writers. Drain after each publication so the empty-first pass cannot hide
// the bias. Force fresh feedback bursts between ordinary requests too.
func TestInteractiveGrantRotation(t *testing.T) {
	id := SessionID{1}
	for _, slots := range [][]int{{0, 1, 2, 3, 4, 5, 6, 7}, {3, 7, 9, 13}, {1, 12}} {
		for _, interleave := range []bool{false, true} {
			t.Run(fmt.Sprint(slots, interleave), func(t *testing.T) {
				l := &IMAPLink{ctx: t.Context(), client: true, attached: id, grantSession: id, grant: make(map[string]bool)}
				for i := range 15 {
					a := &mailAccountState{link: l, id: id, ready: true, config: MailAccount{ID: fmt.Sprintf("a%02d", i+1)}, fast: make(chan mailWork, 1), interactive: make(chan mailWork, 1), controlWriter: &mailPipe{interactiveTags: make(chan struct{}, 2)}}
					l.accounts = append(l.accounts, a)
				}
				for _, i := range slots {
					l.grant[l.accounts[i].config.ID] = true
				}
				for turn := range 120 {
					wire := header(sealed, id, uint64(turn+1))
					if interleave {
						l.feedbackAt = time.Time{}
						a, err := l.sendClassMode(t.Context(), wire, true, nil, false, true, false)
						if err != nil {
							t.Fatal(err)
						}
						select {
						case <-a.fast:
						default:
							t.Fatal("feedback queue")
						}
					}
					a, err := l.send(t.Context(), wire, true, nil)
					if err != nil {
						t.Fatal(err)
					}
					want := l.accounts[slots[turn%len(slots)]]
					if a != want {
						t.Fatalf("turn %d chose %s, want %s", turn, a.config.ID, want.config.ID)
					}
					select {
					case <-a.interactive:
					default:
						t.Fatal("interactive queue")
					}
				}
			})
		}
	}
}

func TestInteractiveSparseGrantExploresWithoutAccountZero(t *testing.T) {
	l := &IMAPLink{}
	var allowed [20]bool
	for i := range 15 {
		a := &mailAccountState{ready: true, controlWriter: &mailPipe{interactiveTags: make(chan struct{}, 2)}}
		a.observeControlPublication(time.Duration(10+i*8) * time.Millisecond)
		l.accounts = append(l.accounts, a)
		allowed[i] = i == 2 || i == 7
	}
	var ranked [20]int
	for _, loaded := range []bool{false, true} {
		if loaded {
			l.lastBulk.Store(time.Now().UnixNano())
		}
		if o := l.rc35InteractiveOrder(7, 15, allowed, nil, &ranked); o != nil {
			t.Fatal("lost exploration", o)
		}
		if o := l.rc35InteractiveOrder(7, 16, allowed, nil, &ranked); len(o) != 15 || o[0] != 2 {
			t.Fatal("lost measured preference", o)
		}
		if allocs := testing.AllocsPerRun(100, func() { l.rc35InteractiveOrder(7, 16, allowed, nil, &ranked) }); allocs != 0 {
			t.Fatal("ranking allocated", allocs)
		}
	}
}
