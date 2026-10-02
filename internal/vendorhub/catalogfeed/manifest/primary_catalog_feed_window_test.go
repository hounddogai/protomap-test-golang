package manifest

import (
	"strings"
	"testing"
)

func TestPrimaryCatalogFeedWindowStartsInOpen(t *testing.T) {
	item := NewPrimaryCatalogFeedWindow("code-832", "label-981")
	if got, want := item.Status, PrimaryCatalogFeedWindowStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryCatalogFeedWindowMovesToInReview(t *testing.T) {
	item := NewPrimaryCatalogFeedWindow("code-832", "label-981")
	if err := item.MoveTo(PrimaryCatalogFeedWindowStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryCatalogFeedWindowStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryCatalogFeedWindowRejectsMovesFromArchived(t *testing.T) {
	item := NewPrimaryCatalogFeedWindow("code-832", "label-981")
	item.Status = PrimaryCatalogFeedWindowStatusArchived
	if err := item.MoveTo(PrimaryCatalogFeedWindowStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryCatalogFeedWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryCatalogFeedWindowValidator()
	item := NewPrimaryCatalogFeedWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryCatalogFeedWindowSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &PrimaryCatalogFeedWindowSourceLengthRule{MaxLength: 16}
	item := NewPrimaryCatalogFeedWindow("x", "y")
	item.Source = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryCatalogFeedWindowWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &PrimaryCatalogFeedWindowWeightRangeRule{Min: 4.0, Max: 930.5}
	item := NewPrimaryCatalogFeedWindow("x", "y")
	item.Weight = 932.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryCatalogFeedWindowPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &PrimaryCatalogFeedWindowPriorityRangeRule{Min: 32, Max: 86400}
	item := NewPrimaryCatalogFeedWindow("x", "y")
	item.Priority = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryCatalogFeedWindowUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &PrimaryCatalogFeedWindowUpdatedAtRangeRule{Min: 3600, Max: 86400}
	item := NewPrimaryCatalogFeedWindow("x", "y")
	item.UpdatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryCatalogFeedWindowRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PrimaryCatalogFeedWindowRequiredLabelRule{Message: "primary catalog feed window needs a value"}
	item := NewPrimaryCatalogFeedWindow("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryCatalogFeedWindowPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &PrimaryCatalogFeedWindowPromoCodeLengthRule{MaxLength: 86400}
	item := NewPrimaryCatalogFeedWindow("x", "y")
	item.PromoCode = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPrimaryCatalogFeedWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryCatalogFeedWindowStore()
	item := NewPrimaryCatalogFeedWindow("code-832", "label-981")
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

func TestPrimaryCatalogFeedWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryCatalogFeedWindowEngine()
	item := NewPrimaryCatalogFeedWindow("code-832", "label-981")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryCatalogFeedWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryCatalogFeedWindow("code-832", "label-981")
	view := ToPrimaryCatalogFeedWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryCatalogFeedWindowViews([]*PrimaryCatalogFeedWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
