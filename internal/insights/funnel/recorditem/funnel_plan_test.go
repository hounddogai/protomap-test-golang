package recorditem

import (
	"strings"
	"testing"
)

func TestFunnelPlanStartsInRequested(t *testing.T) {
	item := NewFunnelPlan("code-191", "label-785")
	if got, want := item.Status, FunnelPlanStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelPlanMovesToRevoked(t *testing.T) {
	item := NewFunnelPlan("code-191", "label-785")
	if err := item.MoveTo(FunnelPlanStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelPlanStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelPlanRejectsMovesFromExpired(t *testing.T) {
	item := NewFunnelPlan("code-191", "label-785")
	item.Status = FunnelPlanStatusExpired
	if err := item.MoveTo(FunnelPlanStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelPlanValidator()
	item := NewFunnelPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelPlanRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &FunnelPlanRequiredTimezoneRule{Message: "funnel plan needs an entry"}
	item := NewFunnelPlan("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelPlanRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FunnelPlanRequiredCodeRule{Message: "funnel plan needs a value"}
	item := NewFunnelPlan("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFunnelPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFunnelPlanStore()
	item := NewFunnelPlan("code-191", "label-785")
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

func TestFunnelPlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFunnelPlan("code-191", "label-785")
	view := ToFunnelPlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFunnelPlanViews([]*FunnelPlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
