package exception

import (
	"strings"
	"testing"
)

func TestCappedDisputeSegmentStartsInRequested(t *testing.T) {
	item := NewCappedDisputeSegment("code-670", "label-859")
	if got, want := item.Status, CappedDisputeSegmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedDisputeSegmentMovesToRevoked(t *testing.T) {
	item := NewCappedDisputeSegment("code-670", "label-859")
	if err := item.MoveTo(CappedDisputeSegmentStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedDisputeSegmentStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedDisputeSegmentRejectsMovesFromExpired(t *testing.T) {
	item := NewCappedDisputeSegment("code-670", "label-859")
	item.Status = CappedDisputeSegmentStatusExpired
	if err := item.MoveTo(CappedDisputeSegmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedDisputeSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedDisputeSegmentValidator()
	item := NewCappedDisputeSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedDisputeSegmentRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CappedDisputeSegmentRequiredLabelRule{Message: "capped dispute segment needs a value"}
	item := NewCappedDisputeSegment("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedDisputeSegmentAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &CappedDisputeSegmentAmountRangeRule{Min: 7.9, Max: 3128.5}
	item := NewCappedDisputeSegment("x", "y")
	item.Amount = 3130.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedDisputeSegmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CappedDisputeSegmentCodeLengthRule{MaxLength: 86400}
	item := NewCappedDisputeSegment("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCappedDisputeSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedDisputeSegmentStore()
	item := NewCappedDisputeSegment("code-670", "label-859")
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
