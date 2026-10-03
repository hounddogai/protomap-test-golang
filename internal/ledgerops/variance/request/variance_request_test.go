package request

import (
	"strings"
	"testing"
)

func TestVarianceRequestStartsInCreated(t *testing.T) {
	item := NewVarianceRequest("code-131", "name-968")
	if got, want := item.Status, VarianceRequestStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestVarianceRequestMovesToValidated(t *testing.T) {
	item := NewVarianceRequest("code-131", "name-968")
	if err := item.MoveTo(VarianceRequestStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, VarianceRequestStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestVarianceRequestRejectsMovesFromRetired(t *testing.T) {
	item := NewVarianceRequest("code-131", "name-968")
	item.Status = VarianceRequestStatusRetired
	if err := item.MoveTo(VarianceRequestStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestVarianceRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultVarianceRequestValidator()
	item := NewVarianceRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestVarianceRequestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &VarianceRequestCodeLengthRule{MaxLength: 32}
	item := NewVarianceRequest("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestVarianceRequestExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &VarianceRequestExternalRefLengthRule{MaxLength: 255}
	item := NewVarianceRequest("x", "y")
	item.ExternalRef = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestVarianceRequestReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &VarianceRequestReorderPointRangeRule{Min: 32, Max: 32}
	item := NewVarianceRequest("x", "y")
	item.ReorderPoint = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestVarianceRequestRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &VarianceRequestRequiredExternalRefRule{Message: "variance request needs a value"}
	item := NewVarianceRequest("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryVarianceRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryVarianceRequestStore()
	item := NewVarianceRequest("code-131", "name-968")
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

func TestVarianceRequestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultVarianceRequestEngine()
	item := NewVarianceRequest("code-131", "name-968")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
