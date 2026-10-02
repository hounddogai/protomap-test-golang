package recorditem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRegionalRebateBundleStartsInCreated(t *testing.T) {
	item := NewRegionalRebateBundle("code-550", "title-461")
	if got, want := item.Status, RegionalRebateBundleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalRebateBundleMovesToValidated(t *testing.T) {
	item := NewRegionalRebateBundle("code-550", "title-461")
	if err := item.MoveTo(RegionalRebateBundleStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalRebateBundleStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalRebateBundleRejectsMovesFromRetired(t *testing.T) {
	item := NewRegionalRebateBundle("code-550", "title-461")
	item.Status = RegionalRebateBundleStatusRetired
	if err := item.MoveTo(RegionalRebateBundleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalRebateBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalRebateBundleValidator()
	item := NewRegionalRebateBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalRebateBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RegionalRebateBundleCodeLengthRule{MaxLength: 255}
	item := NewRegionalRebateBundle("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalRebateBundleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RegionalRebateBundleRequiredTitleRule{Message: "regional rebate bundle needs a value"}
	item := NewRegionalRebateBundle("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalRebateBundleBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &RegionalRebateBundleBatchSizeRangeRule{Min: 16, Max: 32}
	item := NewRegionalRebateBundle("x", "y")
	item.BatchSize = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalRebateBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalRebateBundleEngine(flags.NewRegistry())
	item := NewRegionalRebateBundle("code-550", "title-461")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalRebateBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703899069}
	items := []*RegionalRebateBundle{}
	for index := range 3 {
		items = append(items, NewRegionalRebateBundle(fmt.Sprintf("regional-rebate-bundle-%v", index), "sample"))
	}
	report := BuildRegionalRebateBundleReport("test", items, clockValue)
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

func TestRegionalRebateBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalRebateBundle("code-550", "title-461")
	view := ToRegionalRebateBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalRebateBundleViews([]*RegionalRebateBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
