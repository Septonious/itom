package mailstream

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"strconv"
	"strings"
)

const folderAlphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
const folderSlots = folderAlphabet + "-_"

func folderBase62(n uint64, width int) string {
	b := make([]byte, width)
	for i := width - 1; i >= 0; i-- {
		b[i] = folderAlphabet[n%62]
		n /= 62
	}
	return string(b)
}

// The short labels are mailbox routing identifiers, never authentication IDs.
// Preserve the full legacy namespace for migration and the ownership fence.
func (l *IMAPLink) legacyFolderPrefix() string {
	sum := sha256.Sum256([]byte("ITOM mailbox namespace\x00" + l.identity))
	return "itom-" + base64.RawURLEncoding.EncodeToString(sum[:16])
}
func (l *IMAPLink) folderPrefix() string {
	sum := sha256.Sum256([]byte("ITOM compact folder alias v1\x00" + l.identity))
	return folderBase62(binary.BigEndian.Uint64(sum[:8]), 4)
}
func (l *IMAPLink) ownerFolder() string { return "ITOM-OWNER-" + l.folderPrefix() }
func (l *IMAPLink) ownerProof() []byte {
	return []byte("From: transport@itom.invalid\r\nTo: transport@itom.invalid\r\nSubject: ITOM namespace\r\n\r\n" + l.legacyFolderPrefix() + "\r\n")
}
func folderSession(id SessionID) string {
	if id == (SessionID{}) {
		return "000000"
	}
	sum := sha256.Sum256(append([]byte("ITOM folder session v1\x00"), id[:]...))
	n := binary.BigEndian.Uint32(sum[:4])
	if n == 0 {
		n = 1
	}
	return folderBase62(uint64(n), 6)
}
func (l *IMAPLink) direction(out bool) string {
	if l.client == out {
		return "U"
	}
	return "D"
}

// RC7 discovery is persistent, so reserve the all-zero session for bootstrap.
func (l *IMAPLink) controlFolder(out bool) string {
	return l.folderPrefix() + "-C" + l.direction(out) + "-000000-0"
}
func (l *IMAPLink) dataFolder(id SessionID, out bool) string {
	return l.folderPrefix() + "-D" + l.direction(out) + "-" + folderSession(id)
}
func (l *IMAPLink) parkingFolder(id SessionID, out bool) string {
	return l.folderPrefix() + "-P" + l.direction(out) + "-" + folderSession(id) + "-0"
}
func (l *IMAPLink) compactSession(name string) (string, bool) {
	if len(name) != 16 || !strings.HasPrefix(name, l.folderPrefix()+"-") || name[7] != '-' || name[14] != '-' {
		return "", false
	}
	kind := name[5:7]
	if kind != "DU" && kind != "DD" && kind != "PU" && kind != "PD" && kind != "SU" {
		return "", false
	}
	if strings.IndexByte(folderSlots, name[15]) < 0 || ((kind[0] == 'P' || kind == "SU") && name[15] != '0') {
		return "", false
	}
	s := name[8:14]
	var n uint64
	for i := range s {
		d := strings.IndexByte(folderAlphabet, s[i])
		if d < 0 {
			return "", false
		}
		n = n*62 + uint64(d)
	}
	if n == 0 || n > 0xffffffff {
		return "", false
	}
	return s, true
}

// Caller must have verified the full namespace ownership fence on this account.
func (l *IMAPLink) obsoleteFolder(name string, current SessionID) bool {
	if s, ok := l.compactSession(name); ok {
		return s != folderSession(current)
	}
	return l.obsoleteLegacyFolder(name, current)
}
func (l *IMAPLink) obsoleteLegacyFolder(name string, current SessionID) bool {
	prefix := l.legacyFolderPrefix() + "-"
	if !strings.HasPrefix(name, prefix) {
		return false
	}
	rest := strings.TrimPrefix(name, prefix)
	// The previous two persistent control folders are no longer active in RC15.
	if rest == "c-u" || rest == "c-d" {
		return true
	}
	if len(rest) < 24 {
		return false
	}
	raw, e := base64.RawURLEncoding.Strict().DecodeString(rest[:22])
	if e != nil || len(raw) != 16 {
		return false
	}
	var id SessionID
	copy(id[:], raw)
	if id == (SessionID{}) || id == current {
		return false
	}
	tail := rest[22:]
	if tail == "-u" || tail == "-d" || tail == "-u-p" || tail == "-d-p" {
		return true
	}
	if len(tail) != 5 || tail[0] != '-' || tail[1] != 'u' && tail[1] != 'd' || tail[2] != '-' {
		return false
	}
	slot, e := strconv.ParseUint(tail[3:], 16, 8)
	return e == nil && slot < uint64(dataSlots)
}
