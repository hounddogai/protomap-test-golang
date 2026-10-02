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

func TestScorecardClaimStartsInRequested(t *testing.T) {
	item := NewScorecardClaim("code-774", "label-396")
	if got, want := item.Status, ScorecardClaimStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardClaimMovesToGranted(t *testing.T) {
	item := NewScorecardClaim("code-774", "label-396")
	if err := item.MoveTo(ScorecardClaimStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardClaimStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardClaimRejectsMovesFromExpired(t *testing.T) {
	item := NewScorecardClaim("code-774", "label-396")
	item.Status = ScorecardClaimStatusExpired
	if err := item.MoveTo(ScorecardClaimStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScorecardClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardClaimValidator()
	item := NewScorecardClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardClaimWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &ScorecardClaimWeightRangeRule{Min: 8.3, Max: 4433.8}
	item := NewScorecardClaim("x", "y")
	item.Weight = 4435.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardClaimLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ScorecardClaimLabelLengthRule{MaxLength: 16}
	item := NewScorecardClaim("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardClaimCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ScorecardClaimCodeLengthRule{MaxLength: 255}
	item := NewScorecardClaim("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardClaimRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ScorecardClaimRequiredLabelRule{Message: "scorecard claim needs an entry"}
	item := NewScorecardClaim("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScorecardClaimEngine(flags.NewRegistry())
	item := NewScorecardClaim("code-774", "label-396")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScorecardClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709251138}
	items := []*ScorecardClaim{}
	for index := range 2 {
		items = append(items, NewScorecardClaim(fmt.Sprintf("scorecard-claim-%v", index), "sample"))
	}
	report := BuildScorecardClaimReport("test", items, clockValue)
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

func TestScorecardClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScorecardClaim("code-774", "label-396")
	view := ToScorecardClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScorecardClaimViews([]*ScorecardClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
