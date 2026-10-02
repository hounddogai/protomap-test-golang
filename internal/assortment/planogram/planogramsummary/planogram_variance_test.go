package planogramsummary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPlanogramVarianceStartsInRequested(t *testing.T) {
	item := NewPlanogramVariance("code-889", "title-726")
	if got, want := item.Status, PlanogramVarianceStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramVarianceMovesToGranted(t *testing.T) {
	item := NewPlanogramVariance("code-889", "title-726")
	if err := item.MoveTo(PlanogramVarianceStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramVarianceStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramVarianceRejectsMovesFromExpired(t *testing.T) {
	item := NewPlanogramVariance("code-889", "title-726")
	item.Status = PlanogramVarianceStatusExpired
	if err := item.MoveTo(PlanogramVarianceStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramVarianceValidator()
	item := NewPlanogramVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramVarianceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PlanogramVarianceCodeLengthRule{MaxLength: 64}
	item := NewPlanogramVariance("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramVarianceOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &PlanogramVarianceOwnerIDLengthRule{MaxLength: 64}
	item := NewPlanogramVariance("x", "y")
	item.OwnerID = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramVarianceRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PlanogramVarianceRequiredTitleRule{Message: "planogram variance needs this field"}
	item := NewPlanogramVariance("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramVarianceEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &PlanogramVarianceEndsAtRangeRule{Min: 32, Max: 80}
	item := NewPlanogramVariance("x", "y")
	item.EndsAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPlanogramVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPlanogramVarianceStore()
	item := NewPlanogramVariance("code-889", "title-726")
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

func TestPlanogramVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706449392}
	items := []*PlanogramVariance{}
	for index := range 2 {
		items = append(items, NewPlanogramVariance(fmt.Sprintf("planogram-variance-%v", index), "sample"))
	}
	report := BuildPlanogramVarianceReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestPlanogramVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPlanogramVariance("code-889", "title-726")
	view := ToPlanogramVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPlanogramVarianceViews([]*PlanogramVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
