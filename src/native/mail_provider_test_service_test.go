package mobile

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"itom.local/core/tunnel"
)

func mailProviderTestState(t *testing.T, run *MailProviderTest) tunnel.MailProviderTestReport {
	t.Helper()
	var state tunnel.MailProviderTestReport
	if err := json.Unmarshal([]byte(run.Snapshot()), &state); err != nil {
		t.Fatal(err)
	}
	return state
}

func TestNativeMailProviderConstructionAndEarlyCancelHaveNoIO(t *testing.T) {
	dir := t.TempDir()
	run, err := NewMailProviderTest(androidRuntimeFixture(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if mailProviderTestState(t, run).State != "ready" {
		t.Fatal("new handle is not ready")
	}
	run.Cancel()
	run.Run()
	if state := mailProviderTestState(t, run); state.State != "cancelled" || state.SkippedCases != 72 {
		t.Fatalf("early cancellation was lost: %+v", state)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("early cancellation touched the ledger: count=%d, error=%v", len(files), err)
	}
}

func TestNativeMailProviderWillNotStartWhileNormalClientOwnsMail(t *testing.T) {
	dir := t.TempDir()
	release := reserveNativeMailClient()
	defer release()
	run, err := NewMailProviderTest(androidRuntimeFixture(), dir)
	if err != nil {
		t.Fatal(err)
	}
	run.Run()
	if state := mailProviderTestState(t, run); state.State != "failed" || state.Error != "native_busy" {
		t.Fatalf("normal client was not respected: %+v", state)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("denied test touched the ledger: count=%d, error=%v", len(files), err)
	}
}

func TestNativeMailProviderRejectsUnknownProfile(t *testing.T) {
	raw := strings.Replace(androidRuntimeFixture(), "itom-android", "invalid-kind", 1)
	if run, err := NewMailProviderTest(raw, t.TempDir()); run != nil || err == nil {
		t.Fatal("invalid profile returned a runnable diagnostic")
	}
}
