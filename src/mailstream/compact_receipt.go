package mailstream

import (
	"encoding/binary"
	"math"
	"slices"
)

// A receipt is a set, not a cumulative acknowledgement. Encoding gaps never
// implies acceptance of missing packets. Choose the shorter of sparse deltas
// and consecutive ranges. Decode restores the internal fixed-width list.
func encodeReceipt(data []byte) ([]byte, bool, error) {
	if len(data) == 0 || len(data)%8 != 0 || len(data) > 8*maxReceiptEntries {
		return nil, false, ErrProtocol
	}
	var storage [maxReceiptEntries]uint64
	seqs := storage[:len(data)/8]
	for i := range seqs {
		seqs[i] = binary.BigEndian.Uint64(data[i*8:])
	}
	slices.Sort(seqs)
	seqs = slices.Compact(seqs)
	sparse := binary.AppendUvarint(nil, seqs[0])
	for i := 1; i < len(seqs); i++ {
		sparse = binary.AppendUvarint(sparse, seqs[i]-seqs[i-1])
	}
	ranges := binary.AppendUvarint(nil, seqs[0])
	for i := 0; i < len(seqs); {
		j := i + 1
		for j < len(seqs) && seqs[j]-seqs[j-1] == 1 {
			j++
		}
		ranges = binary.AppendUvarint(ranges, uint64(j-i-1))
		if j < len(seqs) {
			ranges = binary.AppendUvarint(ranges, seqs[j]-seqs[j-1]-1)
		}
		i = j
	}
	if len(ranges) < len(sparse) {
		return ranges, true, nil
	}
	return sparse, false, nil
}

func decodeReceipt(b []byte, ranges bool) ([]byte, error) {
	first, rest, ok := takeVarint(b)
	if !ok {
		return nil, ErrProtocol
	}
	b = rest
	var out [8 * maxReceiptEntries]byte
	count := 0
	add := func(v uint64) bool {
		if count == maxReceiptEntries {
			return false
		}
		binary.BigEndian.PutUint64(out[count*8:], v)
		count++
		return true
	}
	seq := first
	if !ranges {
		if !add(seq) {
			return nil, ErrProtocol
		}
		for len(b) > 0 {
			delta, rest, ok := takeVarint(b)
			if !ok || delta == 0 || seq > math.MaxUint64-delta {
				return nil, ErrProtocol
			}
			seq += delta
			if !add(seq) {
				return nil, ErrProtocol
			}
			b = rest
		}
	} else {
		for {
			n, rest, ok := takeVarint(b)
			if !ok || n >= uint64(maxReceiptEntries-count) || seq > math.MaxUint64-n {
				return nil, ErrProtocol
			}
			for i := uint64(0); i <= n; i++ {
				if !add(seq + i) {
					return nil, ErrProtocol
				}
			}
			seq += n
			b = rest
			if len(b) == 0 {
				break
			}
			gap, rest, ok := takeVarint(b)
			if !ok || gap == 0 || gap == math.MaxUint64 || seq > math.MaxUint64-gap-1 {
				return nil, ErrProtocol
			}
			seq += gap + 1
			b = rest
		}
	}
	return slices.Clone(out[:count*8]), nil
}
