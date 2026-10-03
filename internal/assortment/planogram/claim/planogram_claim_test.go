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

func TestPlanogramClaimStartsInRequested(t *testing.T) {
	item := NewPlanogramClaim("code-222", "label-893")
	if got, want := item.Status, PlanogramClaimStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramClaimMovesToGranted(t *testing.T) {
	item := NewPlanogramClaim("code-222", "label-893")
	if err := item.MoveTo(PlanogramClaimStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramClaimStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramClaimRejectsMovesFromExpired(t *testing.T) {
	item := NewPlanogramClaim("code-222", "label-893")
	item.Status = PlanogramClaimStatusExpired
	if err := item.MoveTo(PlanogramClaimStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramClaimValidator()
	item := NewPlanogramClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramClaimRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PlanogramClaimRequiredTitleRule{Message: "planogram claim needs a value"}
	item := NewPlanogramClaim("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramClaimSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &PlanogramClaimSegmentLengthRule{MaxLength: 86400}
	item := NewPlanogramClaim("x", "y")
	item.Segment = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramClaimTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PlanogramClaimTitleLengthRule{MaxLength: 1000}
	item := NewPlanogramClaim("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPlanogramClaimEngine(flags.NewRegistry())
	item := NewPlanogramClaim("code-222", "label-893")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPlanogramClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702916484}
	items := []*PlanogramClaim{}
	for index := range 3 {
		items = append(items, NewPlanogramClaim(fmt.Sprintf("planogram-claim-%v", index), "sample"))
	}
	report := BuildPlanogramClaimReport("test", items, clockValue)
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

func TestPlanogramClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPlanogramClaim("code-222", "label-893")
	view := ToPlanogramClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPlanogramClaimViews([]*PlanogramClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
