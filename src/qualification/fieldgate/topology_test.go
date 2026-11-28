package fieldgate

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExitTopologyRejectsZeroLatencyAndFallback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "candidate-server-trace.jsonl")
	put := func(body string) {
		t.Helper()
		if e := os.WriteFile(path, []byte(body+"\n"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	r := Result{EncryptedExit: true, ExitRTTMS: 20}
	put(`{"Event":"runtime","EncryptedExit":true,"RelayNegotiation":{"credit":4}}`)
	if e := CheckExitTopology(dir, r, "20"); e != nil {
		t.Fatal(e)
	}
	bad := r
	bad.ExitRTTMS = 0
	if CheckExitTopology(dir, bad, "20") == nil {
		t.Fatal("zero-hop encrypted test accepted")
	}
	put(`{"Event":"runtime","EncryptedExit":true,"RelayNegotiation":{"credit":4,"direct_fallback_attempts":1}}`)
	if CheckExitTopology(dir, r, "20") == nil {
		t.Fatal("fallback accepted")
	}
	put(`{"Event":"runtime","EncryptedExit":true,"RelayNegotiation":{"credit":0}}`)
	if CheckExitTopology(dir, r, "20") == nil {
		t.Fatal("missing credit negotiation accepted")
	}
	put(`{"Event":"runtime","EncryptedExit":false}`)
	if e := CheckExitTopology(dir, Result{}, "0"); e != nil {
		t.Fatal(e)
	}
}
