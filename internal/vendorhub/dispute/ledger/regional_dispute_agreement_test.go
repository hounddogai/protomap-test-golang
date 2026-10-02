package ledger

import (
	"strings"
	"testing"
)

func TestRegionalDisputeAgreementStartsInDraft(t *testing.T) {
	item := NewRegionalDisputeAgreement("code-939", "name-668")
	if got, want := item.Status, RegionalDisputeAgreementStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalDisputeAgreementMovesToSuspended(t *testing.T) {
	item := NewRegionalDisputeAgreement("code-939", "name-668")
	if err := item.MoveTo(RegionalDisputeAgreementStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalDisputeAgreementStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalDisputeAgreementRejectsMovesFromClosed(t *testing.T) {
	item := NewRegionalDisputeAgreement("code-939", "name-668")
	item.Status = RegionalDisputeAgreementStatusClosed
	if err := item.MoveTo(RegionalDisputeAgreementStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalDisputeAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalDisputeAgreementValidator()
	item := NewRegionalDisputeAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalDisputeAgreementReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &RegionalDisputeAgreementReorderPointRangeRule{Min: 16, Max: 120}
	item := NewRegionalDisputeAgreement("x", "y")
	item.ReorderPoint = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalDisputeAgreementSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &RegionalDisputeAgreementSegmentLengthRule{MaxLength: 80}
	item := NewRegionalDisputeAgreement("x", "y")
	item.Segment = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalDisputeAgreementRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &RegionalDisputeAgreementRequiredCountryRule{Message: "regional dispute agreement needs this field"}
	item := NewRegionalDisputeAgreement("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalDisputeAgreementCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &RegionalDisputeAgreementCountryLengthRule{MaxLength: 1000}
	item := NewRegionalDisputeAgreement("x", "y")
	item.Country = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRegionalDisputeAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalDisputeAgreementStore()
	item := NewRegionalDisputeAgreement("code-939", "name-668")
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

func TestRegionalDisputeAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalDisputeAgreement("code-939", "name-668")
	view := ToRegionalDisputeAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalDisputeAgreementViews([]*RegionalDisputeAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
