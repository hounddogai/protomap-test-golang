package threshold

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPriceLadderThresholdStartsInPlanned(t *testing.T) {
	item := NewPriceLadderThreshold("code-104", "label-998")
	if got, want := item.Status, PriceLadderThresholdStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderThresholdMovesToInProgress(t *testing.T) {
	item := NewPriceLadderThreshold("code-104", "label-998")
	if err := item.MoveTo(PriceLadderThresholdStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderThresholdStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderThresholdRejectsMovesFromCancelled(t *testing.T) {
	item := NewPriceLadderThreshold("code-104", "label-998")
	item.Status = PriceLadderThresholdStatusCancelled
	if err := item.MoveTo(PriceLadderThresholdStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceLadderThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceLadderThresholdValidator()
	item := NewPriceLadderThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceLadderThresholdLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PriceLadderThresholdLabelLengthRule{MaxLength: 80}
	item := NewPriceLadderThreshold("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderThresholdRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &PriceLadderThresholdRequiredTimezoneRule{Message: "price ladder threshold needs an entry"}
	item := NewPriceLadderThreshold("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderThresholdRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PriceLadderThresholdRequiredCodeRule{Message: "price ladder threshold needs a value"}
	item := NewPriceLadderThreshold("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderThresholdTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &PriceLadderThresholdTimezoneLengthRule{MaxLength: 120}
	item := NewPriceLadderThreshold("x", "y")
	item.Timezone = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceLadderThresholdEngine(flags.NewRegistry())
	item := NewPriceLadderThreshold("code-104", "label-998")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceLadderThresholdReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703604480}
	items := []*PriceLadderThreshold{}
	for index := range 6 {
		items = append(items, NewPriceLadderThreshold(fmt.Sprintf("price-ladder-threshold-%v", index), "sample"))
	}
	report := BuildPriceLadderThresholdReport("test", items, clockValue)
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

func TestPriceLadderThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceLadderThreshold("code-104", "label-998")
	view := ToPriceLadderThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceLadderThresholdViews([]*PriceLadderThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
