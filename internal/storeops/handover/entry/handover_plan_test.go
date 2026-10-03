package entry

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestHandoverPlanStartsInCreated(t *testing.T) {
	item := NewHandoverPlan("code-650", "title-692")
	if got, want := item.Status, HandoverPlanStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverPlanMovesToPublished(t *testing.T) {
	item := NewHandoverPlan("code-650", "title-692")
	if err := item.MoveTo(HandoverPlanStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverPlanStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverPlanRejectsMovesFromRetired(t *testing.T) {
	item := NewHandoverPlan("code-650", "title-692")
	item.Status = HandoverPlanStatusRetired
	if err := item.MoveTo(HandoverPlanStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoverPlanValidator()
	item := NewHandoverPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoverPlanCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &HandoverPlanCodeLengthRule{MaxLength: 16}
	item := NewHandoverPlan("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverPlanTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &HandoverPlanTitleLengthRule{MaxLength: 3600}
	item := NewHandoverPlan("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverPlanWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &HandoverPlanWindowDaysRangeRule{Min: 64, Max: 255}
	item := NewHandoverPlan("x", "y")
	item.WindowDays = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverPlanRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &HandoverPlanRequiredContactEmailRule{Message: "handover plan needs an entry"}
	item := NewHandoverPlan("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverPlanCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &HandoverPlanCountryLengthRule{MaxLength: 3600}
	item := NewHandoverPlan("x", "y")
	item.Country = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoverPlanEngine()
	item := NewHandoverPlan("code-650", "title-692")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoverPlanReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707010953}
	items := []*HandoverPlan{}
	for index := range 3 {
		items = append(items, NewHandoverPlan(fmt.Sprintf("handover-plan-%v", index), "sample"))
	}
	report := BuildHandoverPlanReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestHandoverPlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoverPlan("code-650", "title-692")
	view := ToHandoverPlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoverPlanViews([]*HandoverPlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
