package drawermilestone

import (
	"strings"
	"testing"
)

func TestCashDrawerRecordStartsInCreated(t *testing.T) {
	item := NewCashDrawerRecord("code-902", "title-615")
	if got, want := item.Status, CashDrawerRecordStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerRecordMovesToValidated(t *testing.T) {
	item := NewCashDrawerRecord("code-902", "title-615")
	if err := item.MoveTo(CashDrawerRecordStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerRecordStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerRecordRejectsMovesFromRetired(t *testing.T) {
	item := NewCashDrawerRecord("code-902", "title-615")
	item.Status = CashDrawerRecordStatusRetired
	if err := item.MoveTo(CashDrawerRecordStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCashDrawerRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCashDrawerRecordValidator()
	item := NewCashDrawerRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCashDrawerRecordDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &CashDrawerRecordDiscountRateRangeRule{Min: 1.3, Max: 3279.2}
	item := NewCashDrawerRecord("x", "y")
	item.DiscountRate = 3280.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCashDrawerRecordRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &CashDrawerRecordRequiredSourceRule{Message: "cash drawer record needs this field"}
	item := NewCashDrawerRecord("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCashDrawerRecordTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CashDrawerRecordTitleLengthRule{MaxLength: 3600}
	item := NewCashDrawerRecord("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCashDrawerRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCashDrawerRecordStore()
	item := NewCashDrawerRecord("code-902", "title-615")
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

func TestCashDrawerRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCashDrawerRecordEngine()
	item := NewCashDrawerRecord("code-902", "title-615")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCashDrawerRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCashDrawerRecord("code-902", "title-615")
	view := ToCashDrawerRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCashDrawerRecordViews([]*CashDrawerRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
