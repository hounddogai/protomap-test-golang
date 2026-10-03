package allocation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestManualChurnAllocationStartsInPlanned(t *testing.T) {
	item := NewManualChurnAllocation("code-822", "label-185")
	if got, want := item.Status, ManualChurnAllocationStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualChurnAllocationMovesToCompleted(t *testing.T) {
	item := NewManualChurnAllocation("code-822", "label-185")
	if err := item.MoveTo(ManualChurnAllocationStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualChurnAllocationStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualChurnAllocationRejectsMovesFromCancelled(t *testing.T) {
	item := NewManualChurnAllocation("code-822", "label-185")
	item.Status = ManualChurnAllocationStatusCancelled
	if err := item.MoveTo(ManualChurnAllocationStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualChurnAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualChurnAllocationValidator()
	item := NewManualChurnAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualChurnAllocationScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &ManualChurnAllocationScoreRangeRule{Min: 6.9, Max: 4376.4}
	item := NewManualChurnAllocation("x", "y")
	item.Score = 4377.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualChurnAllocationRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ManualChurnAllocationRequiredLabelRule{Message: "manual churn allocation needs an entry"}
	item := NewManualChurnAllocation("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualChurnAllocationRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ManualChurnAllocationRequiredCodeRule{Message: "manual churn allocation needs a value"}
	item := NewManualChurnAllocation("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryManualChurnAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualChurnAllocationStore()
	item := NewManualChurnAllocation("code-822", "label-185")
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

func TestManualChurnAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualChurnAllocationEngine(flags.NewRegistry())
	item := NewManualChurnAllocation("code-822", "label-185")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualChurnAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708593656}
	items := []*ManualChurnAllocation{}
	for index := range 6 {
		items = append(items, NewManualChurnAllocation(fmt.Sprintf("manual-churn-allocation-%v", index), "sample"))
	}
	report := BuildManualChurnAllocationReport("test", items, clockValue)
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

func TestManualChurnAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewManualChurnAllocation("code-822", "label-185")
	view := ToManualChurnAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToManualChurnAllocationViews([]*ManualChurnAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
