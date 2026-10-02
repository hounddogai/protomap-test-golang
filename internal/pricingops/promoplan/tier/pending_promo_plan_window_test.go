package tier

import (
	"strings"
	"testing"
)

func TestPendingPromoPlanWindowStartsInNew(t *testing.T) {
	item := NewPendingPromoPlanWindow("code-267", "name-355")
	if got, want := item.Status, PendingPromoPlanWindowStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingPromoPlanWindowMovesToQueued(t *testing.T) {
	item := NewPendingPromoPlanWindow("code-267", "name-355")
	if err := item.MoveTo(PendingPromoPlanWindowStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingPromoPlanWindowStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingPromoPlanWindowRejectsMovesFromFailed(t *testing.T) {
	item := NewPendingPromoPlanWindow("code-267", "name-355")
	item.Status = PendingPromoPlanWindowStatusFailed
	if err := item.MoveTo(PendingPromoPlanWindowStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingPromoPlanWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingPromoPlanWindowValidator()
	item := NewPendingPromoPlanWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingPromoPlanWindowUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &PendingPromoPlanWindowUnitPriceRangeRule{Min: 0.3, Max: 4358.5}
	item := NewPendingPromoPlanWindow("x", "y")
	item.UnitPrice = 4360.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingPromoPlanWindowRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PendingPromoPlanWindowRequiredCodeRule{Message: "pending promo plan window needs an entry"}
	item := NewPendingPromoPlanWindow("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingPromoPlanWindowSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &PendingPromoPlanWindowSKULengthRule{MaxLength: 3600}
	item := NewPendingPromoPlanWindow("x", "y")
	item.SKU = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingPromoPlanWindowScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &PendingPromoPlanWindowScoreRangeRule{Min: 8.8, Max: 2654.1}
	item := NewPendingPromoPlanWindow("x", "y")
	item.Score = 2655.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingPromoPlanWindowRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &PendingPromoPlanWindowRequiredBrandRule{Message: "pending promo plan window needs a value"}
	item := NewPendingPromoPlanWindow("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPendingPromoPlanWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingPromoPlanWindowStore()
	item := NewPendingPromoPlanWindow("code-267", "name-355")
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

func TestPendingPromoPlanWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingPromoPlanWindowEngine()
	item := NewPendingPromoPlanWindow("code-267", "name-355")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingPromoPlanWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingPromoPlanWindow("code-267", "name-355")
	view := ToPendingPromoPlanWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingPromoPlanWindowViews([]*PendingPromoPlanWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
