package fieldprofile

import (
	"errors"
	"time"
)

const MaxBlockMS = 5000

// BlockReader maps a successful FETCH's wait for its first row onto
// the phase clock. Later commands can encounter the remaining wait,
// never another copy of the full delay. Exclude body transfer and drain.
func BlockReader(bins []Bin, slot int, control bool, startUS, waitUS int64) error {
	const width = int64(Interval / time.Millisecond)
	if slot < 0 || slot >= 8 || startUS < 0 || startUS >= int64(len(bins))*Interval.Microseconds() || waitUS < 1000 || waitUS > MaxBlockMS*1000 {
		return errors.New("invalid reader stall")
	}
	start := startUS / 1000
	end := min((startUS+waitUS)/1000, int64(len(bins))*width)
	for t := start / width; t*width < end; t++ {
		block := &bins[t].DataRead[slot]
		if control {
			block = &bins[t].ControlRead[slot]
		}
		from := uint16(max(0, start-t*width))
		until := uint16(end - t*width)
		if block.Until > 0 && (block.Until < from || until < block.Start) {
			return errors.New("separate reader stalls in one timing bin")
		}
		if block.Until == 0 || from < block.Start {
			block.Start = from
		}
		block.Until = max(block.Until, until)
		if block.Until-block.Start > MaxBlockMS {
			return errors.New("reader stall too long")
		}
	}
	return nil
}
