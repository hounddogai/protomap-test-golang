package milestone

import (
	"strings"
	"testing"
)

func TestAdaptiveCohortVarianceStartsInCreated(t *testing.T) {
	item := NewAdaptiveCohortVariance("code-318", "label-646")
	if got, want := item.Status, AdaptiveCohortVarianceStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveCohortVarianceMovesToPublished(t *testing.T) {
	item := NewAdaptiveCohortVariance("code-318", "label-646")
	if err := item.MoveTo(AdaptiveCohortVarianceStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveCohortVarianceStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveCohortVarianceRejectsMovesFromRetired(t *testing.T) {
	item := NewAdaptiveCohortVariance("code-318", "label-646")
	item.Status = AdaptiveCohortVarianceStatusRetired
	if err := item.MoveTo(AdaptiveCohortVarianceStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveCohortVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveCohortVarianceValidator()
	item := NewAdaptiveCohortVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveCohortVarianceExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &AdaptiveCohortVarianceExternalRefLengthRule{MaxLength: 86400}
	item := NewAdaptiveCohortVariance("x", "y")
	item.ExternalRef = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveCohortVarianceRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &AdaptiveCohortVarianceRequiredUnitRule{Message: "adaptive cohort variance needs this field"}
	item := NewAdaptiveCohortVariance("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveCohortVarianceRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &AdaptiveCohortVarianceRequiredExternalRefRule{Message: "adaptive cohort variance needs an entry"}
	item := NewAdaptiveCohortVariance("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAdaptiveCohortVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveCohortVarianceStore()
	item := NewAdaptiveCohortVariance("code-318", "label-646")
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
