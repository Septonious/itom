package main

import "slices"

// Compare timestamps only within the same device and account. A command
// can overlap multiple probes. There is no message-to-command identifier,
// so these counts describe proximity, not proven packet attribution.
type nearbyCommands struct {
	ReaderChecks, SlowFirstRow, WriterChecks, LongQueue, Both int
}

// Indexed by receiver (phone 0, primary 1) and granted slot. The queue
// timestamp comes from the opposite device's CONTROL writer.
type slowCommands [2][21]struct {
	firstRow, enqueued []int64
}

func indexSlowCommands(p pair) *slowCommands {
	var idx slowCommands
	for side, windows := range p {
		for _, w := range windows {
			for _, c := range w.Commands {
				slot := c[2]
				if c[4] <= 0 || slot < 1 || slot > 20 {
					continue
				}
				// Look for a single wait of at least half the 400 ms
				// diagnostic threshold, independent of the total command.
				switch {
				case c[3] == 1 && c[6] >= 200_000 && c[6] <= c[1]:
					row := &idx[side][slot]
					row.firstRow = append(row.firstRow, c[0]+c[6])
				case c[3] == 3 && c[8] >= 200_000 && c[8] <= c[0]:
					row := &idx[1-side][slot]
					row.enqueued = append(row.enqueued, c[0]-c[8])
				}
			}
		}
	}
	for side := range idx {
		for _, row := range idx[side] {
			slices.Sort(row.firstRow)
			slices.Sort(row.enqueued)
		}
	}
	return &idx
}

func nearby(us []int64, first, last int64) bool {
	i, _ := slices.BinarySearch(us, first)
	return i < len(us) && us[i] <= last
}

func (n *nearbyCommands) observe(idx *slowCommands, receiver int, sent, received probe) {
	if received.Slot < 1 || received.Slot > 20 {
		return
	}
	row := &idx[receiver][received.Slot]
	// Allow half a 250 ms trace window for dispatch of a fetched page.
	n.ReaderChecks++
	read := nearby(row.firstRow, received.AtUS-125_000, received.AtUS)
	if read {
		n.SlowFirstRow++
	}
	if sent.Kind == "" {
		return
	}
	// The admission event can land either side of the writer timestamp.
	// Use a single 5 ms scheduling tick around it.
	n.WriterChecks++
	if nearby(row.enqueued, sent.AtUS-5_000, sent.AtUS+5_000) {
		n.LongQueue++
		if read {
			n.Both++
		}
	}
}
