package retention

import "slices"

// Charge describes reserved literal bytes, including unresolved writes.
type Charge struct {
	Records int
	Bytes   uint64
}

func (c *Charge) add(r Record) {
	c.Records++
	c.Bytes += r.Bytes
}

// Review partitions one generation's records by evidence in the ledger.
// Missing is an overlapping subset of the last three categories whose
// known UID was absent from the inventory. Unmatched counts visible UIDs
// with no ledger binding. Never pair them by position with reservations.
type Review struct {
	Reserved, Tagged, Received, Both Charge
	Missing                          Charge
	Visible, Unmatched               int
}

// Review compares an existing generation with a read-only inventory.
// The caller owns the account connection and must verify UIDVALIDITY on
// that connection. A comparison is diagnostic only. It never authenticates
// an observation, settles an uncertain command, or authorizes reuse.
// The inventory function returns sorted, unique UIDs in a stable slice.
func (l *Ledger) Review(account string, slot Slot, read func(Slot) ([]uint32, error)) (Review, error) {
	if read == nil {
		return Review{}, ErrEvidence
	}
	before, err := l.reviewGeneration(account, slot)
	if err != nil {
		return Review{}, err
	}
	// Leave the ledger unlocked throughout I/O. Only one bounded generation
	// is copied. Other generations can continue making progress.
	ids, err := read(slot)
	if err != nil {
		return Review{}, err
	}
	if len(ids) > GenerationMessages {
		return Review{}, ErrEvidence
	}
	for i, uid := range ids {
		if uid == 0 || i != 0 && ids[i-1] >= uid {
			return Review{}, ErrEvidence
		}
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fenced {
		return Review{}, ErrState
	}
	current, err := find(&l.s, slot)
	if err != nil || current.Retired != before.Retired || !slices.Equal(current.Records, before.Records) {
		return Review{}, ErrEvidence
	}
	result := Review{Visible: len(ids), Unmatched: len(ids)}
	for _, r := range current.Records {
		switch {
		case r.Terminal && r.Received:
			result.Both.add(r)
		case r.Terminal:
			result.Tagged.add(r)
		case r.Received:
			result.Received.add(r)
		default:
			result.Reserved.add(r)
			continue
		}
		// Ledger validation ensures a unique UID per record and equality
		// whenever both forms of evidence exist.
		if _, ok := slices.BinarySearch(ids, max(r.UID, r.ReceiptUID)); ok {
			result.Unmatched--
		} else {
			result.Missing.add(r)
		}
	}
	return result, nil
}

func (l *Ledger) reviewGeneration(account string, slot Slot) (Generation, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fenced {
		return Generation{}, ErrState
	}
	if l.s.Account != account {
		return Generation{}, ErrEvidence
	}
	g, err := find(&l.s, slot)
	if err != nil {
		return Generation{}, err
	}
	return Generation{Slot: g.Slot, Retired: g.Retired, Records: slices.Clone(g.Records)}, nil
}
