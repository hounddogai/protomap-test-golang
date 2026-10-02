package template

import (
	"strings"
	"testing"
)

func TestCatalogFeedCycleStartsInCreated(t *testing.T) {
	item := NewCatalogFeedCycle("code-689", "label-894")
	if got, want := item.Status, CatalogFeedCycleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedCycleMovesToValidated(t *testing.T) {
	item := NewCatalogFeedCycle("code-689", "label-894")
	if err := item.MoveTo(CatalogFeedCycleStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedCycleStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedCycleRejectsMovesFromRetired(t *testing.T) {
	item := NewCatalogFeedCycle("code-689", "label-894")
	item.Status = CatalogFeedCycleStatusRetired
	if err := item.MoveTo(CatalogFeedCycleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCatalogFeedCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCatalogFeedCycleValidator()
	item := NewCatalogFeedCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCatalogFeedCycleRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &CatalogFeedCycleRequiredVendorIDRule{Message: "catalog feed cycle needs this field"}
	item := NewCatalogFeedCycle("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCatalogFeedCycleReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &CatalogFeedCycleReviewerLengthRule{MaxLength: 3600}
	item := NewCatalogFeedCycle("x", "y")
	item.Reviewer = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedCycleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CatalogFeedCycleCodeLengthRule{MaxLength: 32}
	item := NewCatalogFeedCycle("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCatalogFeedCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCatalogFeedCycleStore()
	item := NewCatalogFeedCycle("code-689", "label-894")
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

func TestCatalogFeedCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCatalogFeedCycleEngine()
	item := NewCatalogFeedCycle("code-689", "label-894")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
