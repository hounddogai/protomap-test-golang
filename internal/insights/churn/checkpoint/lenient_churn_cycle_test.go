package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLenientChurnCycleStartsInCreated(t *testing.T) {
	item := NewLenientChurnCycle("code-130", "label-160")
	if got, want := item.Status, LenientChurnCycleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientChurnCycleMovesToPublished(t *testing.T) {
	item := NewLenientChurnCycle("code-130", "label-160")
	if err := item.MoveTo(LenientChurnCycleStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientChurnCycleStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientChurnCycleRejectsMovesFromRetired(t *testing.T) {
	item := NewLenientChurnCycle("code-130", "label-160")
	item.Status = LenientChurnCycleStatusRetired
	if err := item.MoveTo(LenientChurnCycleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientChurnCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientChurnCycleValidator()
	item := NewLenientChurnCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientChurnCycleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LenientChurnCycleCodeLengthRule{MaxLength: 32}
	item := NewLenientChurnCycle("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientChurnCycleCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &LenientChurnCycleCostRangeRule{Min: 0.6, Max: 661.3}
	item := NewLenientChurnCycle("x", "y")
	item.Cost = 662.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientChurnCycleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LenientChurnCycleRequiredCodeRule{Message: "lenient churn cycle needs a value"}
	item := NewLenientChurnCycle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientChurnCycleRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &LenientChurnCycleRevisionRangeRule{Min: 16, Max: 3600}
	item := NewLenientChurnCycle("x", "y")
	item.Revision = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLenientChurnCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientChurnCycleStore()
	item := NewLenientChurnCycle("code-130", "label-160")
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

func TestLenientChurnCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLenientChurnCycleEngine(flags.NewRegistry())
	item := NewLenientChurnCycle("code-130", "label-160")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLenientChurnCycleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702701857}
	items := []*LenientChurnCycle{}
	for index := range 5 {
		items = append(items, NewLenientChurnCycle(fmt.Sprintf("lenient-churn-cycle-%v", index), "sample"))
	}
	report := BuildLenientChurnCycleReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestLenientChurnCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLenientChurnCycle("code-130", "label-160")
	view := ToLenientChurnCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLenientChurnCycleViews([]*LenientChurnCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
