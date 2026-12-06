package main

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestRC6GracefulStopPreservesIndependentError(t *testing.T) {
	debt := errors.New("retention commit failed")
	if err := withoutCancellation(errors.Join(context.Canceled, fmt.Errorf("stop: %w", context.Canceled))); err != nil {
		t.Fatal(err)
	}
	if err := withoutCancellation(errors.Join(context.Canceled, errors.Join(context.Canceled, debt))); !errors.Is(err, debt) || errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
