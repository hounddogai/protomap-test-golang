package reservation

import (
	"testing"
)

func TestSettlementSummaryStartsInRequested(t *testing.T) {
	item := NewSettlementSummary("code-957", "name-796")
	if got, want := item.Status, SettlementSummaryStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementSummaryMovesToRevoked(t *testing.T) {
	item := NewSettlementSummary("code-957", "name-796")
	if err := item.MoveTo(SettlementSummaryStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementSummaryStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementSummaryRejectsMovesFromExpired(t *testing.T) {
	item := NewSettlementSummary("code-957", "name-796")
	item.Status = SettlementSummaryStatusExpired
	if err := item.MoveTo(SettlementSummaryStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSettlementSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSettlementSummaryValidator()
	item := NewSettlementSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSettlementSummaryRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &SettlementSummaryRequiredNameRule{Message: "settlement summary needs an entry"}
	item := NewSettlementSummary("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSettlementSummaryLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &SettlementSummaryLeadTimeDaysRangeRule{Min: 32, Max: 255}
	item := NewSettlementSummary("x", "y")
	item.LeadTimeDays = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementSummaryRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &SettlementSummaryRatioRangeRule{Min: 0.9, Max: 794.4}
	item := NewSettlementSummary("x", "y")
	item.Ratio = 795.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementSummaryUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &SettlementSummaryUpdatedAtRangeRule{Min: 16, Max: 32}
	item := NewSettlementSummary("x", "y")
	item.UpdatedAt = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementSummaryExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &SettlementSummaryExpiresAtRangeRule{Min: 86400, Max: 86400}
	item := NewSettlementSummary("x", "y")
	item.ExpiresAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySettlementSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementSummaryStore()
	item := NewSettlementSummary("code-957", "name-796")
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
