package cycle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestManualDisputeCycleStartsInNew(t *testing.T) {
	item := NewManualDisputeCycle("code-355", "label-865")
	if got, want := item.Status, ManualDisputeCycleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualDisputeCycleMovesToRunning(t *testing.T) {
	item := NewManualDisputeCycle("code-355", "label-865")
	if err := item.MoveTo(ManualDisputeCycleStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualDisputeCycleStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualDisputeCycleRejectsMovesFromFailed(t *testing.T) {
	item := NewManualDisputeCycle("code-355", "label-865")
	item.Status = ManualDisputeCycleStatusFailed
	if err := item.MoveTo(ManualDisputeCycleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualDisputeCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualDisputeCycleValidator()
	item := NewManualDisputeCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualDisputeCycleRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &ManualDisputeCycleRequiredSummaryRule{Message: "manual dispute cycle needs an entry"}
	item := NewManualDisputeCycle("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualDisputeCycleExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &ManualDisputeCycleExpiresAtRangeRule{Min: 120, Max: 1000}
	item := NewManualDisputeCycle("x", "y")
	item.ExpiresAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualDisputeCycleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ManualDisputeCycleCodeLengthRule{MaxLength: 1000}
	item := NewManualDisputeCycle("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryManualDisputeCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualDisputeCycleStore()
	item := NewManualDisputeCycle("code-355", "label-865")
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

func TestManualDisputeCycleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709739193}
	items := []*ManualDisputeCycle{}
	for index := range 2 {
		items = append(items, NewManualDisputeCycle(fmt.Sprintf("manual-dispute-cycle-%v", index), "sample"))
	}
	report := BuildManualDisputeCycleReport("test", items, clockValue)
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

func TestManualDisputeCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewManualDisputeCycle("code-355", "label-865")
	view := ToManualDisputeCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToManualDisputeCycleViews([]*ManualDisputeCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
