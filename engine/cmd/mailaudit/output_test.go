package main

import (
	"errors"
	"strings"
	"testing"
)

type rejectedOutput struct{}

func (rejectedOutput) Write([]byte) (int, error) {
	return 0, errors.New("output unavailable")
}

func TestReportOutputFailure(t *testing.T) {
	if got := check(strings.NewReader("{}"), rejectedOutput{}); got != 2 {
		t.Fatalf("output failure returned %d", got)
	}
}

type shortOutput struct{}

func (shortOutput) Write(p []byte) (int,error) {
	return len(p)/2,nil
}

func TestReportOutputFailureShortWrite(t *testing.T) {
	if got:=check(strings.NewReader("{}"),shortOutput{});got!=2 {
		t.Fatalf("incomplete report returned %d",got)
	}
}
