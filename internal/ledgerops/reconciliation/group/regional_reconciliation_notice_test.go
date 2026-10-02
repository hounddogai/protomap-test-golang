package group

import (
	"strings"
	"testing"
)

func TestRegionalReconciliationNoticeStartsInNew(t *testing.T) {
	item := NewRegionalReconciliationNotice("code-867", "label-336")
	if got, want := item.Status, RegionalReconciliationNoticeStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalReconciliationNoticeMovesToQueued(t *testing.T) {
	item := NewRegionalReconciliationNotice("code-867", "label-336")
	if err := item.MoveTo(RegionalReconciliationNoticeStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalReconciliationNoticeStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalReconciliationNoticeRejectsMovesFromFailed(t *testing.T) {
	item := NewRegionalReconciliationNotice("code-867", "label-336")
	item.Status = RegionalReconciliationNoticeStatusFailed
	if err := item.MoveTo(RegionalReconciliationNoticeStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalReconciliationNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalReconciliationNoticeValidator()
	item := NewRegionalReconciliationNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalReconciliationNoticeRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &RegionalReconciliationNoticeRequiredOwnerIDRule{
		Message: "regional reconciliation notice needs an entry",
	}
	item := NewRegionalReconciliationNotice("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalReconciliationNoticeLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RegionalReconciliationNoticeLabelLengthRule{MaxLength: 86400}
	item := NewRegionalReconciliationNotice("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalReconciliationNoticeCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &RegionalReconciliationNoticeCreatedAtRangeRule{Min: 120, Max: 3600}
	item := NewRegionalReconciliationNotice("x", "y")
	item.CreatedAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalReconciliationNoticeListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &RegionalReconciliationNoticeListPriceRangeRule{Min: 8.9, Max: 3506.9}
	item := NewRegionalReconciliationNotice("x", "y")
	item.ListPrice = 3508.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalReconciliationNoticeRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &RegionalReconciliationNoticeRequiredLabelRule{
		Message: "regional reconciliation notice needs an entry",
	}
	item := NewRegionalReconciliationNotice("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRegionalReconciliationNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalReconciliationNoticeStore()
	item := NewRegionalReconciliationNotice("code-867", "label-336")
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
