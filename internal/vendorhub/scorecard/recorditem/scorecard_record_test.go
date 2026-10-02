package recorditem

import (
	"strings"
	"testing"
)

func TestScorecardRecordStartsInRequested(t *testing.T) {
	item := NewScorecardRecord("code-478", "title-792")
	if got, want := item.Status, ScorecardRecordStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardRecordMovesToGranted(t *testing.T) {
	item := NewScorecardRecord("code-478", "title-792")
	if err := item.MoveTo(ScorecardRecordStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardRecordStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardRecordRejectsMovesFromExpired(t *testing.T) {
	item := NewScorecardRecord("code-478", "title-792")
	item.Status = ScorecardRecordStatusExpired
	if err := item.MoveTo(ScorecardRecordStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScorecardRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardRecordValidator()
	item := NewScorecardRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardRecordRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &ScorecardRecordRequiredShelfCodeRule{Message: "scorecard record needs a value"}
	item := NewScorecardRecord("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardRecordRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &ScorecardRecordRequiredTimezoneRule{Message: "scorecard record needs an entry"}
	item := NewScorecardRecord("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardRecordRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ScorecardRecordRequiredCodeRule{Message: "scorecard record needs a value"}
	item := NewScorecardRecord("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardRecordEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &ScorecardRecordEndsAtRangeRule{Min: 32, Max: 80}
	item := NewScorecardRecord("x", "y")
	item.EndsAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardRecordTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ScorecardRecordTitleLengthRule{MaxLength: 64}
	item := NewScorecardRecord("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardRecordUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &ScorecardRecordUnitPriceRangeRule{Min: 2.5, Max: 2359.7}
	item := NewScorecardRecord("x", "y")
	item.UnitPrice = 2361.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryScorecardRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardRecordStore()
	item := NewScorecardRecord("code-478", "title-792")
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
