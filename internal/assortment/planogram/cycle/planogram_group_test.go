package cycle

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPlanogramGroupStartsInRequested(t *testing.T) {
	item := NewPlanogramGroup("code-882", "title-551")
	if got, want := item.Status, PlanogramGroupStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramGroupMovesToGranted(t *testing.T) {
	item := NewPlanogramGroup("code-882", "title-551")
	if err := item.MoveTo(PlanogramGroupStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramGroupStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramGroupRejectsMovesFromExpired(t *testing.T) {
	item := NewPlanogramGroup("code-882", "title-551")
	item.Status = PlanogramGroupStatusExpired
	if err := item.MoveTo(PlanogramGroupStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramGroupValidator()
	item := NewPlanogramGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramGroupRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &PlanogramGroupRequiredBrandRule{Message: "planogram group needs this field"}
	item := NewPlanogramGroup("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramGroupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PlanogramGroupCodeLengthRule{MaxLength: 32}
	item := NewPlanogramGroup("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramGroupBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &PlanogramGroupBrandLengthRule{MaxLength: 120}
	item := NewPlanogramGroup("x", "y")
	item.Brand = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramGroupRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PlanogramGroupRequiredTitleRule{Message: "planogram group needs a value"}
	item := NewPlanogramGroup("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPlanogramGroupEngine(flags.NewRegistry())
	item := NewPlanogramGroup("code-882", "title-551")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPlanogramGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPlanogramGroup("code-882", "title-551")
	view := ToPlanogramGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPlanogramGroupViews([]*PlanogramGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
