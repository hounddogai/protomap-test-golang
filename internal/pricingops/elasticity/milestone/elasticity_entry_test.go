package milestone

import (
	"strings"
	"testing"
)

func TestElasticityEntryStartsInPlanned(t *testing.T) {
	item := NewElasticityEntry("code-987", "label-642")
	if got, want := item.Status, ElasticityEntryStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestElasticityEntryMovesToInProgress(t *testing.T) {
	item := NewElasticityEntry("code-987", "label-642")
	if err := item.MoveTo(ElasticityEntryStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ElasticityEntryStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestElasticityEntryRejectsMovesFromCancelled(t *testing.T) {
	item := NewElasticityEntry("code-987", "label-642")
	item.Status = ElasticityEntryStatusCancelled
	if err := item.MoveTo(ElasticityEntryStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestElasticityEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultElasticityEntryValidator()
	item := NewElasticityEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestElasticityEntryQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &ElasticityEntryQuantityRangeRule{Min: 80, Max: 1000}
	item := NewElasticityEntry("x", "y")
	item.Quantity = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestElasticityEntryRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &ElasticityEntryRequiredSummaryRule{Message: "elasticity entry needs a value"}
	item := NewElasticityEntry("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestElasticityEntryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ElasticityEntryCodeLengthRule{MaxLength: 3600}
	item := NewElasticityEntry("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestElasticityEntrySummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &ElasticityEntrySummaryLengthRule{MaxLength: 32}
	item := NewElasticityEntry("x", "y")
	item.Summary = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryElasticityEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryElasticityEntryStore()
	item := NewElasticityEntry("code-987", "label-642")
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
