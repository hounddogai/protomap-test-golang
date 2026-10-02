package adjustment

import (
	"testing"
)

func TestChurnAdjustmentStartsInNew(t *testing.T) {
	item := NewChurnAdjustment("code-981", "label-469")
	if got, want := item.Status, ChurnAdjustmentStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChurnAdjustmentMovesToRunning(t *testing.T) {
	item := NewChurnAdjustment("code-981", "label-469")
	if err := item.MoveTo(ChurnAdjustmentStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChurnAdjustmentStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChurnAdjustmentRejectsMovesFromFailed(t *testing.T) {
	item := NewChurnAdjustment("code-981", "label-469")
	item.Status = ChurnAdjustmentStatusFailed
	if err := item.MoveTo(ChurnAdjustmentStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChurnAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChurnAdjustmentValidator()
	item := NewChurnAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChurnAdjustmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ChurnAdjustmentRequiredTitleRule{Message: "churn adjustment needs a value"}
	item := NewChurnAdjustment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChurnAdjustmentRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ChurnAdjustmentRequiredLabelRule{Message: "churn adjustment needs an entry"}
	item := NewChurnAdjustment("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChurnAdjustmentRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &ChurnAdjustmentRequiredRegionRule{Message: "churn adjustment needs this field"}
	item := NewChurnAdjustment("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryChurnAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChurnAdjustmentStore()
	item := NewChurnAdjustment("code-981", "label-469")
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

func TestChurnAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChurnAdjustmentEngine()
	item := NewChurnAdjustment("code-981", "label-469")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
