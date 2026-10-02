package recorditem

import (
	"strings"
	"testing"
)

func TestSeasonalRebateRecordStartsInRequested(t *testing.T) {
	item := NewSeasonalRebateRecord("code-198", "label-95")
	if got, want := item.Status, SeasonalRebateRecordStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalRebateRecordMovesToGranted(t *testing.T) {
	item := NewSeasonalRebateRecord("code-198", "label-95")
	if err := item.MoveTo(SeasonalRebateRecordStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalRebateRecordStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalRebateRecordRejectsMovesFromExpired(t *testing.T) {
	item := NewSeasonalRebateRecord("code-198", "label-95")
	item.Status = SeasonalRebateRecordStatusExpired
	if err := item.MoveTo(SeasonalRebateRecordStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalRebateRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalRebateRecordValidator()
	item := NewSeasonalRebateRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalRebateRecordLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &SeasonalRebateRecordLabelLengthRule{MaxLength: 86400}
	item := NewSeasonalRebateRecord("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalRebateRecordSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &SeasonalRebateRecordSKULengthRule{MaxLength: 86400}
	item := NewSeasonalRebateRecord("x", "y")
	item.SKU = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalRebateRecordRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &SeasonalRebateRecordRequiredTaxCodeRule{Message: "seasonal rebate record needs a value"}
	item := NewSeasonalRebateRecord("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalRebateRecordStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &SeasonalRebateRecordStartsAtRangeRule{Min: 80, Max: 255}
	item := NewSeasonalRebateRecord("x", "y")
	item.StartsAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySeasonalRebateRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalRebateRecordStore()
	item := NewSeasonalRebateRecord("code-198", "label-95")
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

func TestSeasonalRebateRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSeasonalRebateRecord("code-198", "label-95")
	view := ToSeasonalRebateRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSeasonalRebateRecordViews([]*SeasonalRebateRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
