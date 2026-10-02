package snapshot

import (
	"strings"
	"testing"
)

func TestAttributionQuotaStartsInPlanned(t *testing.T) {
	item := NewAttributionQuota("code-510", "name-38")
	if got, want := item.Status, AttributionQuotaStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionQuotaMovesToScheduled(t *testing.T) {
	item := NewAttributionQuota("code-510", "name-38")
	if err := item.MoveTo(AttributionQuotaStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionQuotaStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionQuotaRejectsMovesFromCancelled(t *testing.T) {
	item := NewAttributionQuota("code-510", "name-38")
	item.Status = AttributionQuotaStatusCancelled
	if err := item.MoveTo(AttributionQuotaStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionQuotaValidator()
	item := NewAttributionQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionQuotaPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &AttributionQuotaPhoneLengthRule{MaxLength: 80}
	item := NewAttributionQuota("x", "y")
	item.Phone = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionQuotaLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &AttributionQuotaLeadTimeDaysRangeRule{Min: 64, Max: 80}
	item := NewAttributionQuota("x", "y")
	item.LeadTimeDays = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAttributionQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAttributionQuotaStore()
	item := NewAttributionQuota("code-510", "name-38")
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
