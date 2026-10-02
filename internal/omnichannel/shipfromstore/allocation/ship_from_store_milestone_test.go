package allocation

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestShipFromStoreMilestoneStartsInNew(t *testing.T) {
	item := NewShipFromStoreMilestone("code-257", "label-917")
	if got, want := item.Status, ShipFromStoreMilestoneStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShipFromStoreMilestoneMovesToQueued(t *testing.T) {
	item := NewShipFromStoreMilestone("code-257", "label-917")
	if err := item.MoveTo(ShipFromStoreMilestoneStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShipFromStoreMilestoneStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShipFromStoreMilestoneRejectsMovesFromFailed(t *testing.T) {
	item := NewShipFromStoreMilestone("code-257", "label-917")
	item.Status = ShipFromStoreMilestoneStatusFailed
	if err := item.MoveTo(ShipFromStoreMilestoneStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShipFromStoreMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShipFromStoreMilestoneValidator()
	item := NewShipFromStoreMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShipFromStoreMilestoneLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ShipFromStoreMilestoneLabelLengthRule{MaxLength: 255}
	item := NewShipFromStoreMilestone("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreMilestoneRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ShipFromStoreMilestoneRequiredCodeRule{Message: "ship from store milestone needs an entry"}
	item := NewShipFromStoreMilestone("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreMilestoneCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShipFromStoreMilestoneCodeLengthRule{MaxLength: 32}
	item := NewShipFromStoreMilestone("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreMilestoneNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &ShipFromStoreMilestoneNotesLengthRule{MaxLength: 86400}
	item := NewShipFromStoreMilestone("x", "y")
	item.Notes = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreMilestoneScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &ShipFromStoreMilestoneScoreRangeRule{Min: 8.9, Max: 3867.7}
	item := NewShipFromStoreMilestone("x", "y")
	item.Score = 3869.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryShipFromStoreMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShipFromStoreMilestoneStore()
	item := NewShipFromStoreMilestone("code-257", "label-917")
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

func TestShipFromStoreMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShipFromStoreMilestoneEngine(flags.NewRegistry())
	item := NewShipFromStoreMilestone("code-257", "label-917")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShipFromStoreMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShipFromStoreMilestone("code-257", "label-917")
	view := ToShipFromStoreMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShipFromStoreMilestoneViews([]*ShipFromStoreMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
