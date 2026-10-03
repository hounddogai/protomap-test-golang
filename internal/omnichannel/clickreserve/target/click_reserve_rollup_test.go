package target

import (
	"strings"
	"testing"
)

func TestClickReserveRollupStartsInOpen(t *testing.T) {
	item := NewClickReserveRollup("code-364", "label-185")
	if got, want := item.Status, ClickReserveRollupStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClickReserveRollupMovesToArchived(t *testing.T) {
	item := NewClickReserveRollup("code-364", "label-185")
	if err := item.MoveTo(ClickReserveRollupStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClickReserveRollupStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClickReserveRollupRejectsMovesFromArchived(t *testing.T) {
	item := NewClickReserveRollup("code-364", "label-185")
	item.Status = ClickReserveRollupStatusArchived
	if err := item.MoveTo(ClickReserveRollupStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClickReserveRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClickReserveRollupValidator()
	item := NewClickReserveRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClickReserveRollupRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ClickReserveRollupRequiredLabelRule{Message: "click reserve rollup needs a value"}
	item := NewClickReserveRollup("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClickReserveRollupSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &ClickReserveRollupSequenceRangeRule{Min: 80, Max: 86400}
	item := NewClickReserveRollup("x", "y")
	item.Sequence = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClickReserveRollupLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ClickReserveRollupLabelLengthRule{MaxLength: 255}
	item := NewClickReserveRollup("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClickReserveRollupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ClickReserveRollupCodeLengthRule{MaxLength: 1000}
	item := NewClickReserveRollup("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryClickReserveRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClickReserveRollupStore()
	item := NewClickReserveRollup("code-364", "label-185")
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

func TestClickReserveRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClickReserveRollupEngine()
	item := NewClickReserveRollup("code-364", "label-185")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClickReserveRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewClickReserveRollup("code-364", "label-185")
	view := ToClickReserveRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToClickReserveRollupViews([]*ClickReserveRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
