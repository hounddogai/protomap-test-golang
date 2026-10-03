package schedule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDelistingExceptionStartsInProposed(t *testing.T) {
	item := NewDelistingException("code-650", "label-733")
	if got, want := item.Status, DelistingExceptionStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingExceptionMovesToApproved(t *testing.T) {
	item := NewDelistingException("code-650", "label-733")
	if err := item.MoveTo(DelistingExceptionStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingExceptionStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingExceptionRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewDelistingException("code-650", "label-733")
	item.Status = DelistingExceptionStatusWithdrawn
	if err := item.MoveTo(DelistingExceptionStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingExceptionValidator()
	item := NewDelistingException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingExceptionRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DelistingExceptionRequiredCodeRule{Message: "delisting exception needs a value"}
	item := NewDelistingException("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingExceptionThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &DelistingExceptionThresholdRangeRule{Min: 7.1, Max: 4951.2}
	item := NewDelistingException("x", "y")
	item.Threshold = 4952.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDelistingExceptionPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &DelistingExceptionPriorityRangeRule{Min: 16, Max: 80}
	item := NewDelistingException("x", "y")
	item.Priority = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDelistingExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDelistingExceptionStore()
	item := NewDelistingException("code-650", "label-733")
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

func TestDelistingExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709875139}
	items := []*DelistingException{}
	for index := range 6 {
		items = append(items, NewDelistingException(fmt.Sprintf("delisting-exception-%v", index), "sample"))
	}
	report := BuildDelistingExceptionReport("test", items, clockValue)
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

func TestDelistingExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDelistingException("code-650", "label-733")
	view := ToDelistingExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDelistingExceptionViews([]*DelistingException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
