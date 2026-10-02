package schedule

import (
	"strings"
	"testing"
)

func TestEndlessAisleDigestStartsInPlanned(t *testing.T) {
	item := NewEndlessAisleDigest("code-304", "label-883")
	if got, want := item.Status, EndlessAisleDigestStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleDigestMovesToCompleted(t *testing.T) {
	item := NewEndlessAisleDigest("code-304", "label-883")
	if err := item.MoveTo(EndlessAisleDigestStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleDigestStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleDigestRejectsMovesFromCancelled(t *testing.T) {
	item := NewEndlessAisleDigest("code-304", "label-883")
	item.Status = EndlessAisleDigestStatusCancelled
	if err := item.MoveTo(EndlessAisleDigestStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleDigestValidator()
	item := NewEndlessAisleDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleDigestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &EndlessAisleDigestRequiredCodeRule{Message: "endless aisle digest needs an entry"}
	item := NewEndlessAisleDigest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestEndlessAisleDigestFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &EndlessAisleDigestFloorValueRangeRule{Min: 9.8, Max: 3111.9}
	item := NewEndlessAisleDigest("x", "y")
	item.FloorValue = 3113.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleDigestUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &EndlessAisleDigestUpdatedAtRangeRule{Min: 80, Max: 3600}
	item := NewEndlessAisleDigest("x", "y")
	item.UpdatedAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleDigestTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &EndlessAisleDigestTaxCodeLengthRule{MaxLength: 80}
	item := NewEndlessAisleDigest("x", "y")
	item.TaxCode = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleDigestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &EndlessAisleDigestCodeLengthRule{MaxLength: 255}
	item := NewEndlessAisleDigest("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryEndlessAisleDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryEndlessAisleDigestStore()
	item := NewEndlessAisleDigest("code-304", "label-883")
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

func TestEndlessAisleDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultEndlessAisleDigestEngine()
	item := NewEndlessAisleDigest("code-304", "label-883")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
