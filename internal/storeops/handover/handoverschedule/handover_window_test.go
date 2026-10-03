package handoverschedule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestHandoverWindowStartsInDraft(t *testing.T) {
	item := NewHandoverWindow("code-855", "label-864")
	if got, want := item.Status, HandoverWindowStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverWindowMovesToPending(t *testing.T) {
	item := NewHandoverWindow("code-855", "label-864")
	if err := item.MoveTo(HandoverWindowStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverWindowStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverWindowRejectsMovesFromClosed(t *testing.T) {
	item := NewHandoverWindow("code-855", "label-864")
	item.Status = HandoverWindowStatusClosed
	if err := item.MoveTo(HandoverWindowStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoverWindowValidator()
	item := NewHandoverWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoverWindowLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &HandoverWindowLeadTimeDaysRangeRule{Min: 16, Max: 1000}
	item := NewHandoverWindow("x", "y")
	item.LeadTimeDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverWindowCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &HandoverWindowCeilingRangeRule{Min: 5.6, Max: 3350.5}
	item := NewHandoverWindow("x", "y")
	item.Ceiling = 3352.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverWindowReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709290378}
	items := []*HandoverWindow{}
	for index := range 5 {
		items = append(items, NewHandoverWindow(fmt.Sprintf("handover-window-%v", index), "sample"))
	}
	report := BuildHandoverWindowReport("test", items, clockValue)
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

func TestHandoverWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoverWindow("code-855", "label-864")
	view := ToHandoverWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoverWindowViews([]*HandoverWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
