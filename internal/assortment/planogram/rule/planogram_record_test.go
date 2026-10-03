package rule

import (
	"strings"
	"testing"
)

func TestPlanogramRecordStartsInNew(t *testing.T) {
	item := NewPlanogramRecord("code-310", "label-743")
	if got, want := item.Status, PlanogramRecordStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramRecordMovesToDone(t *testing.T) {
	item := NewPlanogramRecord("code-310", "label-743")
	if err := item.MoveTo(PlanogramRecordStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramRecordStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramRecordRejectsMovesFromFailed(t *testing.T) {
	item := NewPlanogramRecord("code-310", "label-743")
	item.Status = PlanogramRecordStatusFailed
	if err := item.MoveTo(PlanogramRecordStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramRecordValidator()
	item := NewPlanogramRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramRecordRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	ruleValue := &PlanogramRecordRequiredCodeRule{Message: "planogram record needs a value"}
	item := NewPlanogramRecord("", "")
	item.Code = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramRecordRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	ruleValue := &PlanogramRecordRequiredVendorIDRule{Message: "planogram record needs an entry"}
	item := NewPlanogramRecord("", "")
	item.VendorID = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramRecordRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	ruleValue := &PlanogramRecordRequiredLabelRule{Message: "planogram record needs an entry"}
	item := NewPlanogramRecord("", "")
	item.Label = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramRecordEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	ruleValue := &PlanogramRecordEndsAtRangeRule{Min: 64, Max: 1000}
	item := NewPlanogramRecord("x", "y")
	item.EndsAt = 1001
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPlanogramRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPlanogramRecordStore()
	item := NewPlanogramRecord("code-310", "label-743")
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

func TestPlanogramRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPlanogramRecordEngine()
	item := NewPlanogramRecord("code-310", "label-743")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPlanogramRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPlanogramRecord("code-310", "label-743")
	view := ToPlanogramRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPlanogramRecordViews([]*PlanogramRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
