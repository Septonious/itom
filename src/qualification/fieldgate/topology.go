package fieldgate

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// Configuration alone is insufficient: require observed encrypted negotiation
// in the server trace, and disallow automatic fallback in the encrypted screen.
func CheckExitTopology(dir string, r Result, expected string) error {
	ms, err := strconv.ParseInt(expected, 10, 64)
	if err != nil || ms < 0 || ms > 500 || r.ExitRTTMS != ms || r.EncryptedExit != (ms > 0) {
		return fmt.Errorf("exit topology mismatch: configured %s ms, recorded %d ms, encrypted=%v", expected, r.ExitRTTMS, r.EncryptedExit)
	}
	paths, err := filepath.Glob(filepath.Join(dir, "candidate-server-trace.jsonl*"))
	if err != nil {
		return err
	}
	var samples, credit uint64
	for _, p := range paths {
		f, e := os.Open(p)
		if e != nil {
			return e
		}
		s := bufio.NewScanner(f)
		s.Buffer(make([]byte, 64<<10), 8<<20)
		for s.Scan() {
			var row struct {
				Event            string
				EncryptedExit    bool
				RelayNegotiation map[string]uint64
			}
			if e = json.Unmarshal(s.Bytes(), &row); e != nil {
				f.Close()
				return e
			}
			if row.Event != "runtime" {
				continue
			}
			samples++
			if row.EncryptedExit != r.EncryptedExit || row.RelayNegotiation["direct_fallback_attempts"] != 0 || row.RelayNegotiation["legacy"] != 0 {
				f.Close()
				return fmt.Errorf("unexpected route, legacy relay or fallback in %s", p)
			}
			credit = max(credit, row.RelayNegotiation["credit"])
		}
		e = s.Err()
		f.Close()
		if e != nil {
			return e
		}
	}
	if samples == 0 || (r.EncryptedExit && credit == 0) || (!r.EncryptedExit && credit != 0) {
		return fmt.Errorf("missing actual route evidence: runtime=%d credit=%d", samples, credit)
	}
	return nil
}
