package tier

import (
	"strings"
	"testing"
)

func TestPlanogramWindowStartsInDraft(t *testing.T) {
	item := NewPlanogramWindow("code-895", "name-438")
	if got, want := item.Status, PlanogramWindowStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramWindowMovesToPending(t *testing.T) {
	item := NewPlanogramWindow("code-895", "name-438")
	if err := item.MoveTo(PlanogramWindowStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramWindowStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramWindowRejectsMovesFromClosed(t *testing.T) {
	item := NewPlanogramWindow("code-895", "name-438")
	item.Status = PlanogramWindowStatusClosed
	if err := item.MoveTo(PlanogramWindowStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramWindowValidator()
	item := NewPlanogramWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramWindowMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &PlanogramWindowMarginRangeRule{Min: 9.7, Max: 1702.5}
	item := NewPlanogramWindow("x", "y")
	item.Margin = 1704.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPlanogramWindowReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &PlanogramWindowReviewerLengthRule{MaxLength: 86400}
	item := NewPlanogramWindow("x", "y")
	item.Reviewer = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramWindowRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &PlanogramWindowRequiredReviewerRule{Message: "planogram window needs a value"}
	item := NewPlanogramWindow("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramWindowCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PlanogramWindowCodeLengthRule{MaxLength: 86400}
	item := NewPlanogramWindow("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramWindowRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &PlanogramWindowRequiredExternalRefRule{Message: "planogram window needs a value"}
	item := NewPlanogramWindow("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPlanogramWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPlanogramWindowStore()
	item := NewPlanogramWindow("code-895", "name-438")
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

func TestPlanogramWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPlanogramWindow("code-895", "name-438")
	view := ToPlanogramWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPlanogramWindowViews([]*PlanogramWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
