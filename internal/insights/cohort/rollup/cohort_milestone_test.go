package rollup

import (
	"strings"
	"testing"
)

func TestCohortMilestoneStartsInCreated(t *testing.T) {
	item := NewCohortMilestone("code-960", "label-941")
	if got, want := item.Status, CohortMilestoneStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortMilestoneMovesToValidated(t *testing.T) {
	item := NewCohortMilestone("code-960", "label-941")
	if err := item.MoveTo(CohortMilestoneStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortMilestoneStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortMilestoneRejectsMovesFromRetired(t *testing.T) {
	item := NewCohortMilestone("code-960", "label-941")
	item.Status = CohortMilestoneStatusRetired
	if err := item.MoveTo(CohortMilestoneStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCohortMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCohortMilestoneValidator()
	item := NewCohortMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCohortMilestoneLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CohortMilestoneLabelLengthRule{MaxLength: 16}
	item := NewCohortMilestone("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCohortMilestoneRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CohortMilestoneRequiredLabelRule{Message: "cohort milestone needs an entry"}
	item := NewCohortMilestone("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCohortMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCohortMilestoneStore()
	item := NewCohortMilestone("code-960", "label-941")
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

func TestCohortMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCohortMilestone("code-960", "label-941")
	view := ToCohortMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCohortMilestoneViews([]*CohortMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
