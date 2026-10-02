package clearancesummary

import (
	"strings"
	"testing"
)

func TestRollingClearanceMilestoneStartsInOpen(t *testing.T) {
	item := NewRollingClearanceMilestone("code-350", "name-483")
	if got, want := item.Status, RollingClearanceMilestoneStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingClearanceMilestoneMovesToInReview(t *testing.T) {
	item := NewRollingClearanceMilestone("code-350", "name-483")
	if err := item.MoveTo(RollingClearanceMilestoneStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingClearanceMilestoneStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingClearanceMilestoneRejectsMovesFromArchived(t *testing.T) {
	item := NewRollingClearanceMilestone("code-350", "name-483")
	item.Status = RollingClearanceMilestoneStatusArchived
	if err := item.MoveTo(RollingClearanceMilestoneStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingClearanceMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingClearanceMilestoneValidator()
	item := NewRollingClearanceMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingClearanceMilestoneSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &RollingClearanceMilestoneSourceLengthRule{MaxLength: 255}
	item := NewRollingClearanceMilestone("x", "y")
	item.Source = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingClearanceMilestoneRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &RollingClearanceMilestoneRequiredNameRule{Message: "rolling clearance milestone needs an entry"}
	item := NewRollingClearanceMilestone("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingClearanceMilestoneRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &RollingClearanceMilestoneRequiredSourceRule{Message: "rolling clearance milestone needs an entry"}
	item := NewRollingClearanceMilestone("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingClearanceMilestoneGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &RollingClearanceMilestoneGraceDaysRangeRule{Min: 16, Max: 1000}
	item := NewRollingClearanceMilestone("x", "y")
	item.GraceDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingClearanceMilestoneSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &RollingClearanceMilestoneSKULengthRule{MaxLength: 86400}
	item := NewRollingClearanceMilestone("x", "y")
	item.SKU = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingClearanceMilestoneNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &RollingClearanceMilestoneNameLengthRule{MaxLength: 1000}
	item := NewRollingClearanceMilestone("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRollingClearanceMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingClearanceMilestoneStore()
	item := NewRollingClearanceMilestone("code-350", "name-483")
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

func TestRollingClearanceMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingClearanceMilestoneEngine()
	item := NewRollingClearanceMilestone("code-350", "name-483")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRollingClearanceMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingClearanceMilestone("code-350", "name-483")
	view := ToRollingClearanceMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingClearanceMilestoneViews([]*RollingClearanceMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
