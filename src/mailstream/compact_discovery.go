package mailstream

import (
	"context"
	"errors"
	"itom.local/mailstream/v160"
	"sync"
	"time"
)

// CompactDiscovery owns one warm reader per configured physical account.
// The first admitted session borrows that connection as its CONTROL reader;
// it is never counted as an additional ninth role. Discovery and role reads
// serialize SELECT/FETCH on the borrowed connection's own mutex.
type CompactDiscovery struct {
	life     context.Context
	registry *v160.Registry
	mu       sync.Mutex
	accounts map[string]*compactDiscoveryAccount
}
type compactDiscoveryAccount struct {
	cfg     MailAccount
	reader  *compactMailbox
	claimed bool
	opening bool
}

func OpenCompactDiscovery(ctx context.Context, r *v160.Registry, accounts []MailAccount, parallelism int) (*CompactDiscovery, error) {
	if _, err := compactAccountMap(accounts); err != nil {
		return nil, err
	}
	if r == nil {
		return nil, v160.ErrState
	}
	d := &CompactDiscovery{life: ctx, registry: r, accounts: make(map[string]*compactDiscoveryAccount, len(accounts))}
	for _, a := range accounts {
		d.accounts[a.ID] = &compactDiscoveryAccount{cfg: a}
	}
	sem := make(chan struct{}, max(1, parallelism))
	errs := make(chan error, len(accounts))
	var wg sync.WaitGroup
	for _, a := range d.accounts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				errs <- ctx.Err()
				return
			}
			defer func() { <-sem }()
			m, e := openCompactMailbox(ctx, a.cfg, r, false)
			if e == nil {
				a.reader = m
			}
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	var result error
	for e := range errs {
		result = errors.Join(result, e)
	}
	if result != nil {
		d.Close()
		return nil, result
	}
	return d, nil
}
func (d *CompactDiscovery) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, a := range d.accounts {
		if a.reader != nil {
			a.reader.close()
			a.reader = nil
		}
	}
}
func (d *CompactDiscovery) reader(ctx context.Context, id string) (*compactMailbox, bool, error) {
	d.mu.Lock()
	a := d.accounts[id]
	if a == nil {
		d.mu.Unlock()
		return nil, false, v160.ErrProtocol
	}
	if compactRoleReady(a.reader) {
		m, claimed := a.reader, a.claimed
		d.mu.Unlock()
		return m, claimed, nil
	}
	if a.claimed || a.opening {
		d.mu.Unlock()
		return nil, true, nil
	}
	a.opening = true
	d.mu.Unlock()
	m, err := openCompactMailboxAttempt(ctx, d.life, a.cfg, d.registry, false)
	d.mu.Lock()
	defer d.mu.Unlock()
	a.opening = false
	if err != nil {
		return nil, false, err
	}
	a.reader = m
	return m, false, nil
}
func (d *CompactDiscovery) claim(ctx context.Context, id string) (*compactMailbox, bool, error) {
	for {
		d.mu.Lock()
		a := d.accounts[id]
		if a == nil {
			d.mu.Unlock()
			return nil, false, v160.ErrProtocol
		}
		if a.claimed {
			d.mu.Unlock()
			return nil, false, nil
		}
		if !a.opening {
			a.claimed = true
			m := a.reader
			if !compactRoleReady(m) {
				m = nil
				a.reader = nil
			}
			d.mu.Unlock()
			return m, true, nil
		}
		d.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, false, ctx.Err()
		case <-time.After(5 * time.Millisecond):
		}
	}
}
func (d *CompactDiscovery) adopt(id string, m *compactMailbox) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if a := d.accounts[id]; a != nil && a.claimed {
		a.reader = m
	}
}
func (d *CompactDiscovery) release(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	a := d.accounts[id]
	if a != nil && a.claimed {
		a.claimed = false
		a.reader = nil
	}
}

// Snapshot reports the actual shared warm reader pool, not allocated sessions.
func (d *CompactDiscovery) Snapshot() MailSnapshot {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := MailSnapshot{Accounts: len(d.accounts), Durable: true}
	for id, a := range d.accounts {
		ready := compactRoleReady(a.reader)
		row := MailAccountSnapshot{Account: id, Ready: ready, Stage: "warming"}
		if ready {
			s.Ready++
			row.Stage = "warm"
		}
		s.Lines = append(s.Lines, row)
	}
	return s
}
