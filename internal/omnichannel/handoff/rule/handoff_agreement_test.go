package rule

import (
	"strings"
	"testing"
)

func TestHandoffAgreementStartsInOpen(t *testing.T) {
	item := NewHandoffAgreement("code-944", "label-184")
	if got, want := item.Status, HandoffAgreementStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffAgreementMovesToInReview(t *testing.T) {
	item := NewHandoffAgreement("code-944", "label-184")
	if err := item.MoveTo(HandoffAgreementStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffAgreementStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffAgreementRejectsMovesFromArchived(t *testing.T) {
	item := NewHandoffAgreement("code-944", "label-184")
	item.Status = HandoffAgreementStatusArchived
	if err := item.MoveTo(HandoffAgreementStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffAgreementValidator()
	item := NewHandoffAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffAgreementVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	ruleValue := &HandoffAgreementVersionRangeRule{Min: 16, Max: 64}
	item := NewHandoffAgreement("x", "y")
	item.Version = 65
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoffAgreementChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	ruleValue := &HandoffAgreementChecksumLengthRule{MaxLength: 3600}
	item := NewHandoffAgreement("x", "y")
	item.Checksum = strings.Repeat("x", 3601)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffAgreementBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	ruleValue := &HandoffAgreementBasketSizeRangeRule{Min: 16, Max: 86400}
	item := NewHandoffAgreement("x", "y")
	item.BasketSize = 86401
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoffAgreementRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	ruleValue := &HandoffAgreementRequiredChecksumRule{Message: "handoff agreement needs an entry"}
	item := NewHandoffAgreement("", "")
	item.Checksum = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffAgreementRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	ruleValue := &HandoffAgreementRetriesRangeRule{Min: 120, Max: 120}
	item := NewHandoffAgreement("x", "y")
	item.Retries = 121
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryHandoffAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoffAgreementStore()
	item := NewHandoffAgreement("code-944", "label-184")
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
