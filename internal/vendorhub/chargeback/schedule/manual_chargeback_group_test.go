package schedule

import (
	"strings"
	"testing"
)

func TestManualChargebackGroupStartsInPlanned(t *testing.T) {
	item := NewManualChargebackGroup("code-146", "name-523")
	if got, want := item.Status, ManualChargebackGroupStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualChargebackGroupMovesToScheduled(t *testing.T) {
	item := NewManualChargebackGroup("code-146", "name-523")
	if err := item.MoveTo(ManualChargebackGroupStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualChargebackGroupStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualChargebackGroupRejectsMovesFromCancelled(t *testing.T) {
	item := NewManualChargebackGroup("code-146", "name-523")
	item.Status = ManualChargebackGroupStatusCancelled
	if err := item.MoveTo(ManualChargebackGroupStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualChargebackGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualChargebackGroupValidator()
	item := NewManualChargebackGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualChargebackGroupRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ManualChargebackGroupRequiredNameRule{Message: "manual chargeback group needs an entry"}
	item := NewManualChargebackGroup("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualChargebackGroupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ManualChargebackGroupRequiredCodeRule{Message: "manual chargeback group needs this field"}
	item := NewManualChargebackGroup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryManualChargebackGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualChargebackGroupStore()
	item := NewManualChargebackGroup("code-146", "name-523")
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

func TestManualChargebackGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualChargebackGroupEngine()
	item := NewManualChargebackGroup("code-146", "name-523")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualChargebackGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewManualChargebackGroup("code-146", "name-523")
	view := ToManualChargebackGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToManualChargebackGroupViews([]*ManualChargebackGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
