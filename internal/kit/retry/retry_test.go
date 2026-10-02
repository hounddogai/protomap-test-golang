package retry

import (
	"testing"
)

func TestStopsAtTheFirstSuccess(t *testing.T) {
	policy := &Policy{Attempts: 4, Backoff: &ConstantBackoff{Millis: 10}}
	used, err := policy.Run(func(attempt int) bool { return attempt == 2 })
	if err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := used, 3; got != want {
		t.Errorf("attempts: got %v, want %v", got, want)
	}
	if got, want := policy.TotalDelay(), 40; got != want {
		t.Errorf("total delay: got %v, want %v", got, want)
	}
}
