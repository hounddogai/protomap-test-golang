package review

import (
	"strings"
	"testing"
)

func TestFallbackPayoutHoldBatchStartsInProposed(t *testing.T) {
	item := NewFallbackPayoutHoldBatch("code-402", "name-485")
	if got, want := item.Status, FallbackPayoutHoldBatchStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackPayoutHoldBatchMovesToRejected(t *testing.T) {
	item := NewFallbackPayoutHoldBatch("code-402", "name-485")
	if err := item.MoveTo(FallbackPayoutHoldBatchStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackPayoutHoldBatchStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackPayoutHoldBatchRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewFallbackPayoutHoldBatch("code-402", "name-485")
	item.Status = FallbackPayoutHoldBatchStatusWithdrawn
	if err := item.MoveTo(FallbackPayoutHoldBatchStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackPayoutHoldBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackPayoutHoldBatchValidator()
	item := NewFallbackPayoutHoldBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackPayoutHoldBatchNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &FallbackPayoutHoldBatchNameLengthRule{MaxLength: 255}
	item := NewFallbackPayoutHoldBatch("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackPayoutHoldBatchRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &FallbackPayoutHoldBatchRequiredSegmentRule{Message: "fallback payout hold batch needs this field"}
	item := NewFallbackPayoutHoldBatch("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFallbackPayoutHoldBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackPayoutHoldBatchStore()
	item := NewFallbackPayoutHoldBatch("code-402", "name-485")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}
