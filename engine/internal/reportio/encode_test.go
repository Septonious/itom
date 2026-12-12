package reportio

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"testing"
)

type resultWriter struct {
	n int
	err error
}

func (w resultWriter) Write([]byte) (int, error) { return w.n, w.err }

func TestEncodeCompleteReport(t *testing.T) {
	var out bytes.Buffer
	want := struct{ Count int }{3}
	if err := Encode(&out, want); err != nil {
		t.Fatal(err)
	}
	var got struct{ Count int }
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got != want {
		t.Fatal(got, err)
	}
}

func TestEncodeRejectsIncompleteReport(t *testing.T) {
	for _, w := range []resultWriter{{n:0}, {n:1}} {
		if err := Encode(w, struct{ Count int }{3}); !errors.Is(err, io.ErrShortWrite) {
			t.Fatalf("short write returned %v", err)
		}
	}
	sentinel := errors.New("disk full")
	if err := Encode(resultWriter{n:1,err:sentinel}, struct{ Count int }{3}); !errors.Is(err,sentinel) {
		t.Fatalf("lost original error: %v",err)
	}
}

func TestEncodeRejectsUnsupportedValue(t *testing.T) {
	var out bytes.Buffer
	if err := Encode(&out, make(chan int)); err == nil || out.Len()!=0 {
		t.Fatal(err,out.String())
	}
}
