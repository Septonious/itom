package mailstream

import (
	"encoding/ascii85"
	"encoding/binary"
)

// Mandatory format for every ITOM 1.1.6 IMAP APPEND: 7-bit MIME and
// ASCII85 ciphertext. No Base64 encoder, dual format, or negotiation.
// Line lengths are bounded below the mail-format 998-octet limit.
const ascii85MIMEHeader = "From: transport@itom.invalid\r\nTo: transport@itom.invalid\r\nSubject: ITOM4\r\nMIME-Version: 1.0\r\nContent-Type: application/octet-stream\r\nContent-Transfer-Encoding: 7bit\r\n\r\n"

const (
	ascii85LineWidth  = 480
	ascii85PlainBlock = ascii85LineWidth / 5 * 4
)

// Encode straight into one allocated MIME buffer. Raw blocks are divisible
// by four, so independently encoding each block is equivalent to encoding
// the entire stream. The final block may be shorter.
func encodeMail(body []byte) []byte {
	maxEncoded := ascii85.MaxEncodedLen(len(body))
	capacity := len(ascii85MIMEHeader) + maxEncoded + 2*((maxEncoded+ascii85LineWidth-1)/ascii85LineWidth)
	out := make([]byte, 0, capacity)
	out = append(out, ascii85MIMEHeader...)
	for len(body) > 0 {
		n := min(ascii85PlainBlock, len(body))
		begin := len(out)
		out = out[:begin+ascii85.MaxEncodedLen(n)]
		written := encodeASCII85Block(out[begin:], body[:n])
		out = out[:begin+written]
		out = append(out, '\r', '\n')
		body = body[n:]
	}
	return out
}

const ascii85PairBase = 85 * 85

// Store the two encoded digits together so that each four-byte word only
// needs two divisions. The emitted byte order is explicit on all hosts.
var ascii85Pairs = func() [ascii85PairBase]uint16 {
	var pairs [ascii85PairBase]uint16
	for i := range pairs {
		a, b := uint16(i/85)+'!', uint16(i%85)+'!'
		pairs[i] = a | b<<8
	}
	return pairs
}()

func encodeASCII85Block(dst, src []byte) int {
	written := 0
	for len(src) >= 4 {
		value := binary.BigEndian.Uint32(src)
		src = src[4:]
		if value == 0 {
			dst[written] = 'z'
			written++
			continue
		}
		upper, lower := value/ascii85PairBase, value%ascii85PairBase
		lead, middle := upper/ascii85PairBase, upper%ascii85PairBase
		tuple := dst[written : written+5]
		tuple[0] = byte(lead) + '!'
		binary.LittleEndian.PutUint16(tuple[1:3], ascii85Pairs[middle])
		binary.LittleEndian.PutUint16(tuple[3:5], ascii85Pairs[lower])
		written += 5
	}
	return written + ascii85.Encode(dst[written:], src)
}
