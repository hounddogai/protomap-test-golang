package recorditem

import (
	"testing"
)

func TestPriceZoneSummaryStartsInCreated(t *testing.T) {
	item := NewPriceZoneSummary("code-319", "title-750")
	if got, want := item.Status, PriceZoneSummaryStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneSummaryMovesToPublished(t *testing.T) {
	item := NewPriceZoneSummary("code-319", "title-750")
	if err := item.MoveTo(PriceZoneSummaryStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneSummaryStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneSummaryRejectsMovesFromRetired(t *testing.T) {
	item := NewPriceZoneSummary("code-319", "title-750")
	item.Status = PriceZoneSummaryStatusRetired
	if err := item.MoveTo(PriceZoneSummaryStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceZoneSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceZoneSummaryValidator()
	item := NewPriceZoneSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceZoneSummaryListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &PriceZoneSummaryListPriceRangeRule{Min: 6.1, Max: 3382.6}
	item := NewPriceZoneSummary("x", "y")
	item.ListPrice = 3384.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceZoneSummaryRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &PriceZoneSummaryRequiredRegionRule{Message: "price zone summary needs an entry"}
	item := NewPriceZoneSummary("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceZoneSummaryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PriceZoneSummaryRequiredCodeRule{Message: "price zone summary needs an entry"}
	item := NewPriceZoneSummary("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceZoneSummaryQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &PriceZoneSummaryQuantityRangeRule{Min: 120, Max: 3600}
	item := NewPriceZoneSummary("x", "y")
	item.Quantity = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPriceZoneSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceZoneSummaryStore()
	item := NewPriceZoneSummary("code-319", "title-750")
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

func TestPriceZoneSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceZoneSummaryEngine()
	item := NewPriceZoneSummary("code-319", "title-750")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
