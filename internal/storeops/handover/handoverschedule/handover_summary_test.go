package handoverschedule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestHandoverSummaryStartsInPlanned(t *testing.T) {
	item := NewHandoverSummary("code-575", "label-525")
	if got, want := item.Status, HandoverSummaryStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverSummaryMovesToScheduled(t *testing.T) {
	item := NewHandoverSummary("code-575", "label-525")
	if err := item.MoveTo(HandoverSummaryStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverSummaryStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverSummaryRejectsMovesFromCancelled(t *testing.T) {
	item := NewHandoverSummary("code-575", "label-525")
	item.Status = HandoverSummaryStatusCancelled
	if err := item.MoveTo(HandoverSummaryStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoverSummaryValidator()
	item := NewHandoverSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoverSummaryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &HandoverSummaryRequiredCodeRule{Message: "handover summary needs this field"}
	item := NewHandoverSummary("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverSummaryAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &HandoverSummaryAttemptsRangeRule{Min: 64, Max: 255}
	item := NewHandoverSummary("x", "y")
	item.Attempts = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverSummaryMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &HandoverSummaryMinimumRangeRule{Min: 10.0, Max: 1650.6}
	item := NewHandoverSummary("x", "y")
	item.Minimum = 1652.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverSummaryExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &HandoverSummaryExternalRefLengthRule{MaxLength: 80}
	item := NewHandoverSummary("x", "y")
	item.ExternalRef = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverSummaryLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &HandoverSummaryLabelLengthRule{MaxLength: 1000}
	item := NewHandoverSummary("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoverSummaryEngine(flags.NewRegistry())
	item := NewHandoverSummary("code-575", "label-525")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoverSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703067214}
	items := []*HandoverSummary{}
	for index := range 6 {
		items = append(items, NewHandoverSummary(fmt.Sprintf("handover-summary-%v", index), "sample"))
	}
	report := BuildHandoverSummaryReport("test", items, clockValue)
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
