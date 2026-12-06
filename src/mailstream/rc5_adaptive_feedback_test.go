package mailstream

import (
	"testing"
	"time"
)

func TestRC5FeedbackCollectionAbsoluteDeadline(t *testing.T) {
	now := time.Unix(1, 0)
	for _, c := range []struct{ service, age, want time.Duration }{
		{0, 0, 2 * time.Millisecond}, {10 * time.Millisecond, 0, 2 * time.Millisecond},
		{60 * time.Millisecond, time.Millisecond, 5 * time.Millisecond},
		{200 * time.Millisecond, 0, 8 * time.Millisecond},
		{200 * time.Millisecond, 7 * time.Millisecond, time.Millisecond},
		{200 * time.Millisecond, 8 * time.Millisecond, 0},
		{200 * time.Millisecond, 20 * time.Millisecond, 0},
	} {
		if got := feedbackCollectionRemaining(now.Add(-c.age), now, int64(c.service)); got != c.want {
			t.Fatalf("service %v age %v got %v want %v", c.service, c.age, got, c.want)
		}
	}
}
