package adminapi

import "testing"

func TestBoundedSingleAdminOperation(t *testing.T) {
	q, err := DecodeRequest([]byte(`{"operation":"status"}`))
	if err != nil || q.Operation != "status" {
		t.Fatal(err)
	}
	for _, raw := range [][]byte{nil, make([]byte, MaxRequest+1), []byte(`{"other":1}`), []byte(`{"operation":"status"} {}`)} {
		if _, err := DecodeRequest(raw); err == nil {
			t.Fatal("invalid request accepted")
		}
	}
}
