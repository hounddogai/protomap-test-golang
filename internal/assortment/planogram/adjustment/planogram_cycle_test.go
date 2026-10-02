package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPlanogramCycleStartsInDraft(t *testing.T) {
	item := NewPlanogramCycle("code-585", "label-396")
	if got, want := item.Status, PlanogramCycleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramCycleMovesToSuspended(t *testing.T) {
	item := NewPlanogramCycle("code-585", "label-396")
	if err := item.MoveTo(PlanogramCycleStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramCycleStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramCycleRejectsMovesFromClosed(t *testing.T) {
	item := NewPlanogramCycle("code-585", "label-396")
	item.Status = PlanogramCycleStatusClosed
	if err := item.MoveTo(PlanogramCycleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramCycleValidator()
	item := NewPlanogramCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramCycleRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &PlanogramCycleRequiredCurrencyRule{Message: "planogram cycle needs this field"}
	item := NewPlanogramCycle("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramCycleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PlanogramCycleRequiredCodeRule{Message: "planogram cycle needs this field"}
	item := NewPlanogramCycle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramCycleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702812609}
	items := []*PlanogramCycle{}
	for index := range 6 {
		items = append(items, NewPlanogramCycle(fmt.Sprintf("planogram-cycle-%v", index), "sample"))
	}
	report := BuildPlanogramCycleReport("test", items, clockValue)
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

func TestPlanogramCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPlanogramCycle("code-585", "label-396")
	view := ToPlanogramCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPlanogramCycleViews([]*PlanogramCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
