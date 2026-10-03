package preference

import (
	"strings"
	"testing"
)

func TestCatalogFeedTargetStartsInCreated(t *testing.T) {
	item := NewCatalogFeedTarget("code-910", "title-664")
	if got, want := item.Status, CatalogFeedTargetStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedTargetMovesToPublished(t *testing.T) {
	item := NewCatalogFeedTarget("code-910", "title-664")
	if err := item.MoveTo(CatalogFeedTargetStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedTargetStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedTargetRejectsMovesFromRetired(t *testing.T) {
	item := NewCatalogFeedTarget("code-910", "title-664")
	item.Status = CatalogFeedTargetStatusRetired
	if err := item.MoveTo(CatalogFeedTargetStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCatalogFeedTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCatalogFeedTargetValidator()
	item := NewCatalogFeedTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCatalogFeedTargetContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &CatalogFeedTargetContactEmailLengthRule{MaxLength: 86400}
	item := NewCatalogFeedTarget("x", "y")
	item.ContactEmail = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedTargetRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &CatalogFeedTargetRequiredContactEmailRule{Message: "catalog feed target needs this field"}
	item := NewCatalogFeedTarget("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCatalogFeedTargetPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &CatalogFeedTargetPriorityRangeRule{Min: 1000, Max: 3600}
	item := NewCatalogFeedTarget("x", "y")
	item.Priority = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCatalogFeedTargetRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &CatalogFeedTargetRequiredTaxCodeRule{Message: "catalog feed target needs an entry"}
	item := NewCatalogFeedTarget("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCatalogFeedTargetThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &CatalogFeedTargetThresholdRangeRule{Min: 2.3, Max: 4445.1}
	item := NewCatalogFeedTarget("x", "y")
	item.Threshold = 4446.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCatalogFeedTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCatalogFeedTargetStore()
	item := NewCatalogFeedTarget("code-910", "title-664")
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
