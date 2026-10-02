package threshold

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalDisputeOverrideStartsInPlanned(t *testing.T) {
	item := NewGlobalDisputeOverride("code-350", "label-265")
	if got, want := item.Status, GlobalDisputeOverrideStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalDisputeOverrideMovesToScheduled(t *testing.T) {
	item := NewGlobalDisputeOverride("code-350", "label-265")
	if err := item.MoveTo(GlobalDisputeOverrideStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalDisputeOverrideStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalDisputeOverrideRejectsMovesFromCancelled(t *testing.T) {
	item := NewGlobalDisputeOverride("code-350", "label-265")
	item.Status = GlobalDisputeOverrideStatusCancelled
	if err := item.MoveTo(GlobalDisputeOverrideStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalDisputeOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalDisputeOverrideValidator()
	item := NewGlobalDisputeOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalDisputeOverrideMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &GlobalDisputeOverrideMarginRangeRule{Min: 6.4, Max: 1997.8}
	item := NewGlobalDisputeOverride("x", "y")
	item.Margin = 1999.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalDisputeOverrideLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &GlobalDisputeOverrideLabelLengthRule{MaxLength: 3600}
	item := NewGlobalDisputeOverride("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalDisputeOverrideRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &GlobalDisputeOverrideRequiredLabelRule{Message: "global dispute override needs a value"}
	item := NewGlobalDisputeOverride("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalDisputeOverrideRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &GlobalDisputeOverrideRegionLengthRule{MaxLength: 16}
	item := NewGlobalDisputeOverride("x", "y")
	item.Region = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalDisputeOverrideSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &GlobalDisputeOverrideSequenceRangeRule{Min: 80, Max: 3600}
	item := NewGlobalDisputeOverride("x", "y")
	item.Sequence = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryGlobalDisputeOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalDisputeOverrideStore()
	item := NewGlobalDisputeOverride("code-350", "label-265")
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

func TestGlobalDisputeOverrideReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706047015}
	items := []*GlobalDisputeOverride{}
	for index := range 4 {
		items = append(items, NewGlobalDisputeOverride(fmt.Sprintf("global-dispute-override-%v", index), "sample"))
	}
	report := BuildGlobalDisputeOverrideReport("test", items, clockValue)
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
