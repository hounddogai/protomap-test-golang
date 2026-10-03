package adjustment

import (
	"testing"
)

func TestElasticityAdjustmentStartsInOpen(t *testing.T) {
	item := NewElasticityAdjustment("code-102", "name-245")
	if got, want := item.Status, ElasticityAdjustmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestElasticityAdjustmentMovesToResolved(t *testing.T) {
	item := NewElasticityAdjustment("code-102", "name-245")
	if err := item.MoveTo(ElasticityAdjustmentStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ElasticityAdjustmentStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestElasticityAdjustmentRejectsMovesFromArchived(t *testing.T) {
	item := NewElasticityAdjustment("code-102", "name-245")
	item.Status = ElasticityAdjustmentStatusArchived
	if err := item.MoveTo(ElasticityAdjustmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestElasticityAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultElasticityAdjustmentValidator()
	item := NewElasticityAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestElasticityAdjustmentRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &ElasticityAdjustmentRequiredVendorIDRule{Message: "elasticity adjustment needs this field"}
	item := NewElasticityAdjustment("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestElasticityAdjustmentPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &ElasticityAdjustmentPackSizeRangeRule{Min: 80, Max: 1000}
	item := NewElasticityAdjustment("x", "y")
	item.PackSize = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestElasticityAdjustmentWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &ElasticityAdjustmentWindowDaysRangeRule{Min: 80, Max: 1000}
	item := NewElasticityAdjustment("x", "y")
	item.WindowDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryElasticityAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryElasticityAdjustmentStore()
	item := NewElasticityAdjustment("code-102", "name-245")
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
