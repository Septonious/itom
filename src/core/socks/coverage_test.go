package socks

import (
	"strings"
	"testing"
)

func TestLocalCredentialByteLimitsAndDisplay(t *testing.T) {
	for _, n := range []int{0, 1, 254, 255, 256} {
		p := strings.Repeat("X", n)
		c, err := NewCredentials("fixture", p)
		if (err == nil) != (n > 0 && n <= 255) {
			t.Fatalf("length %d", n)
		}
		if err == nil && (strings.Contains(c.String(), p) || strings.Contains(c.String(), "fixture")) {
			t.Fatal("sensitive display")
		}
	}
}
