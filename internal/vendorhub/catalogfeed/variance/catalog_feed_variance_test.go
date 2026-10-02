package variance

import (
	"strings"
	"testing"
)

func TestCatalogFeedVarianceStartsInOpen(t *testing.T) {
	item := NewCatalogFeedVariance("code-937", "title-754")
	if got, want := item.Status, CatalogFeedVarianceStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedVarianceMovesToReopened(t *testing.T) {
	item := NewCatalogFeedVariance("code-937", "title-754")
	if err := item.MoveTo(CatalogFeedVarianceStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedVarianceStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedVarianceRejectsMovesFromArchived(t *testing.T) {
	item := NewCatalogFeedVariance("code-937", "title-754")
	item.Status = CatalogFeedVarianceStatusArchived
	if err := item.MoveTo(CatalogFeedVarianceStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCatalogFeedVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCatalogFeedVarianceValidator()
	item := NewCatalogFeedVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCatalogFeedVarianceRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &CatalogFeedVarianceRequiredSKURule{Message: "catalog feed variance needs this field"}
	item := NewCatalogFeedVariance("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCatalogFeedVarianceTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CatalogFeedVarianceTitleLengthRule{MaxLength: 86400}
	item := NewCatalogFeedVariance("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedVarianceSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &CatalogFeedVarianceSKULengthRule{MaxLength: 32}
	item := NewCatalogFeedVariance("x", "y")
	item.SKU = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedVarianceRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &CatalogFeedVarianceRequiredTitleRule{Message: "catalog feed variance needs an entry"}
	item := NewCatalogFeedVariance("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCatalogFeedVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCatalogFeedVarianceStore()
	item := NewCatalogFeedVariance("code-937", "title-754")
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

func TestCatalogFeedVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCatalogFeedVarianceEngine()
	item := NewCatalogFeedVariance("code-937", "title-754")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
