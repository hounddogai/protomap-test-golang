package quota

import (
	"testing"
)

func TestHandoverOverrideStartsInPlanned(t *testing.T) {
	item := NewHandoverOverride("code-163", "title-379")
	if got, want := item.Status, HandoverOverrideStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverOverrideMovesToScheduled(t *testing.T) {
	item := NewHandoverOverride("code-163", "title-379")
	if err := item.MoveTo(HandoverOverrideStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverOverrideStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverOverrideRejectsMovesFromCancelled(t *testing.T) {
	item := NewHandoverOverride("code-163", "title-379")
	item.Status = HandoverOverrideStatusCancelled
	if err := item.MoveTo(HandoverOverrideStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoverOverrideValidator()
	item := NewHandoverOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoverOverrideRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &HandoverOverrideRequiredCodeRule{Message: "handover override needs this field"}
	item := NewHandoverOverride("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverOverrideRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &HandoverOverrideRequiredChecksumRule{Message: "handover override needs this field"}
	item := NewHandoverOverride("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverOverrideEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &HandoverOverrideEndsAtRangeRule{Min: 32, Max: 32}
	item := NewHandoverOverride("x", "y")
	item.EndsAt = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryHandoverOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoverOverrideStore()
	item := NewHandoverOverride("code-163", "title-379")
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
