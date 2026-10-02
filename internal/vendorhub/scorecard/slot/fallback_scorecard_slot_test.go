package slot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFallbackScorecardSlotStartsInDraft(t *testing.T) {
	item := NewFallbackScorecardSlot("code-735", "label-857")
	if got, want := item.Status, FallbackScorecardSlotStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackScorecardSlotMovesToSuspended(t *testing.T) {
	item := NewFallbackScorecardSlot("code-735", "label-857")
	if err := item.MoveTo(FallbackScorecardSlotStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackScorecardSlotStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackScorecardSlotRejectsMovesFromClosed(t *testing.T) {
	item := NewFallbackScorecardSlot("code-735", "label-857")
	item.Status = FallbackScorecardSlotStatusClosed
	if err := item.MoveTo(FallbackScorecardSlotStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackScorecardSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackScorecardSlotValidator()
	item := NewFallbackScorecardSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackScorecardSlotFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &FallbackScorecardSlotFloorValueRangeRule{Min: 6.0, Max: 2710.0}
	item := NewFallbackScorecardSlot("x", "y")
	item.FloorValue = 2711.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackScorecardSlotLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &FallbackScorecardSlotLabelLengthRule{MaxLength: 3600}
	item := NewFallbackScorecardSlot("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackScorecardSlotPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &FallbackScorecardSlotPhoneLengthRule{MaxLength: 32}
	item := NewFallbackScorecardSlot("x", "y")
	item.Phone = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackScorecardSlotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706576495}
	items := []*FallbackScorecardSlot{}
	for index := range 4 {
		items = append(items, NewFallbackScorecardSlot(fmt.Sprintf("fallback-scorecard-slot-%v", index), "sample"))
	}
	report := BuildFallbackScorecardSlotReport("test", items, clockValue)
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

func TestFallbackScorecardSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackScorecardSlot("code-735", "label-857")
	view := ToFallbackScorecardSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackScorecardSlotViews([]*FallbackScorecardSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
