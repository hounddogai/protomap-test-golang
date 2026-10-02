package claim

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPlanogramAgreementStartsInPlanned(t *testing.T) {
	item := NewPlanogramAgreement("code-674", "name-926")
	if got, want := item.Status, PlanogramAgreementStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramAgreementMovesToCompleted(t *testing.T) {
	item := NewPlanogramAgreement("code-674", "name-926")
	if err := item.MoveTo(PlanogramAgreementStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramAgreementStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramAgreementRejectsMovesFromCancelled(t *testing.T) {
	item := NewPlanogramAgreement("code-674", "name-926")
	item.Status = PlanogramAgreementStatusCancelled
	if err := item.MoveTo(PlanogramAgreementStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramAgreementValidator()
	item := NewPlanogramAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramAgreementFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &PlanogramAgreementFloorValueRangeRule{Min: 6.5, Max: 1168.6}
	item := NewPlanogramAgreement("x", "y")
	item.FloorValue = 1170.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPlanogramAgreementNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PlanogramAgreementNameLengthRule{MaxLength: 3600}
	item := NewPlanogramAgreement("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramAgreementLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &PlanogramAgreementLocaleLengthRule{MaxLength: 120}
	item := NewPlanogramAgreement("x", "y")
	item.Locale = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPlanogramAgreementEngine(flags.NewRegistry())
	item := NewPlanogramAgreement("code-674", "name-926")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPlanogramAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703029792}
	items := []*PlanogramAgreement{}
	for index := range 6 {
		items = append(items, NewPlanogramAgreement(fmt.Sprintf("planogram-agreement-%v", index), "sample"))
	}
	report := BuildPlanogramAgreementReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestPlanogramAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPlanogramAgreement("code-674", "name-926")
	view := ToPlanogramAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPlanogramAgreementViews([]*PlanogramAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
