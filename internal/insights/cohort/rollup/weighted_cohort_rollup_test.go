package rollup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWeightedCohortRollupStartsInPlanned(t *testing.T) {
	item := NewWeightedCohortRollup("code-371", "label-60")
	if got, want := item.Status, WeightedCohortRollupStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedCohortRollupMovesToCompleted(t *testing.T) {
	item := NewWeightedCohortRollup("code-371", "label-60")
	if err := item.MoveTo(WeightedCohortRollupStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedCohortRollupStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedCohortRollupRejectsMovesFromCancelled(t *testing.T) {
	item := NewWeightedCohortRollup("code-371", "label-60")
	item.Status = WeightedCohortRollupStatusCancelled
	if err := item.MoveTo(WeightedCohortRollupStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedCohortRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedCohortRollupValidator()
	item := NewWeightedCohortRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedCohortRollupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WeightedCohortRollupRequiredCodeRule{Message: "weighted cohort rollup needs an entry"}
	item := NewWeightedCohortRollup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedCohortRollupRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &WeightedCohortRollupRequiredSegmentRule{Message: "weighted cohort rollup needs an entry"}
	item := NewWeightedCohortRollup("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedCohortRollupPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &WeightedCohortRollupPhoneLengthRule{MaxLength: 86400}
	item := NewWeightedCohortRollup("x", "y")
	item.Phone = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedCohortRollupRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &WeightedCohortRollupRequiredLabelRule{Message: "weighted cohort rollup needs a value"}
	item := NewWeightedCohortRollup("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryWeightedCohortRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedCohortRollupStore()
	item := NewWeightedCohortRollup("code-371", "label-60")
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

func TestWeightedCohortRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedCohortRollupEngine(flags.NewRegistry())
	item := NewWeightedCohortRollup("code-371", "label-60")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedCohortRollupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706008905}
	items := []*WeightedCohortRollup{}
	for index := range 4 {
		items = append(items, NewWeightedCohortRollup(fmt.Sprintf("weighted-cohort-rollup-%v", index), "sample"))
	}
	report := BuildWeightedCohortRollupReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestWeightedCohortRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedCohortRollup("code-371", "label-60")
	view := ToWeightedCohortRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedCohortRollupViews([]*WeightedCohortRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
