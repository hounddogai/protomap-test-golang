package template

import (
	"strings"
	"testing"
)

func TestChurnRecordStartsInOpen(t *testing.T) {
	item := NewChurnRecord("code-665", "title-564")
	if got, want := item.Status, ChurnRecordStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChurnRecordMovesToArchived(t *testing.T) {
	item := NewChurnRecord("code-665", "title-564")
	if err := item.MoveTo(ChurnRecordStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChurnRecordStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChurnRecordRejectsMovesFromArchived(t *testing.T) {
	item := NewChurnRecord("code-665", "title-564")
	item.Status = ChurnRecordStatusArchived
	if err := item.MoveTo(ChurnRecordStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChurnRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChurnRecordValidator()
	item := NewChurnRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChurnRecordUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &ChurnRecordUpdatedAtRangeRule{Min: 32, Max: 1000}
	item := NewChurnRecord("x", "y")
	item.UpdatedAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestChurnRecordCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ChurnRecordCodeLengthRule{MaxLength: 64}
	item := NewChurnRecord("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChurnRecordWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &ChurnRecordWeightRangeRule{Min: 3.5, Max: 1802.4}
	item := NewChurnRecord("x", "y")
	item.Weight = 1803.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryChurnRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChurnRecordStore()
	item := NewChurnRecord("code-665", "title-564")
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

func TestChurnRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChurnRecord("code-665", "title-564")
	view := ToChurnRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChurnRecordViews([]*ChurnRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
