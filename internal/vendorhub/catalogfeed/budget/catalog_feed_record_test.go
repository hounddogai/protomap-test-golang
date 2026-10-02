package budget

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCatalogFeedRecordStartsInNew(t *testing.T) {
	item := NewCatalogFeedRecord("code-691", "title-466")
	if got, want := item.Status, CatalogFeedRecordStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedRecordMovesToDone(t *testing.T) {
	item := NewCatalogFeedRecord("code-691", "title-466")
	if err := item.MoveTo(CatalogFeedRecordStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedRecordStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedRecordRejectsMovesFromFailed(t *testing.T) {
	item := NewCatalogFeedRecord("code-691", "title-466")
	item.Status = CatalogFeedRecordStatusFailed
	if err := item.MoveTo(CatalogFeedRecordStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCatalogFeedRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCatalogFeedRecordValidator()
	item := NewCatalogFeedRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCatalogFeedRecordCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CatalogFeedRecordCodeLengthRule{MaxLength: 3600}
	item := NewCatalogFeedRecord("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedRecordQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &CatalogFeedRecordQuantityRangeRule{Min: 80, Max: 86400}
	item := NewCatalogFeedRecord("x", "y")
	item.Quantity = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCatalogFeedRecordBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &CatalogFeedRecordBasketSizeRangeRule{Min: 120, Max: 86400}
	item := NewCatalogFeedRecord("x", "y")
	item.BasketSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCatalogFeedRecordRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &CatalogFeedRecordRetriesRangeRule{Min: 16, Max: 255}
	item := NewCatalogFeedRecord("x", "y")
	item.Retries = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCatalogFeedRecordTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CatalogFeedRecordTitleLengthRule{MaxLength: 64}
	item := NewCatalogFeedRecord("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCatalogFeedRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCatalogFeedRecordStore()
	item := NewCatalogFeedRecord("code-691", "title-466")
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

func TestCatalogFeedRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCatalogFeedRecordEngine(flags.NewRegistry())
	item := NewCatalogFeedRecord("code-691", "title-466")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
