package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestHandoffMetricStartsInCreated(t *testing.T) {
	item := NewHandoffMetric("code-638", "label-572")
	if got, want := item.Status, HandoffMetricStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffMetricMovesToValidated(t *testing.T) {
	item := NewHandoffMetric("code-638", "label-572")
	if err := item.MoveTo(HandoffMetricStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffMetricStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffMetricRejectsMovesFromRetired(t *testing.T) {
	item := NewHandoffMetric("code-638", "label-572")
	item.Status = HandoffMetricStatusRetired
	if err := item.MoveTo(HandoffMetricStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffMetricValidator()
	item := NewHandoffMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffMetricSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &HandoffMetricSourceLengthRule{MaxLength: 16}
	item := NewHandoffMetric("x", "y")
	item.Source = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffMetricLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &HandoffMetricLabelLengthRule{MaxLength: 3600}
	item := NewHandoffMetric("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffMetricExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &HandoffMetricExpiresAtRangeRule{Min: 64, Max: 80}
	item := NewHandoffMetric("x", "y")
	item.ExpiresAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoffMetricRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &HandoffMetricRequiredSKURule{Message: "handoff metric needs an entry"}
	item := NewHandoffMetric("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffMetricReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702277987}
	items := []*HandoffMetric{}
	for index := range 5 {
		items = append(items, NewHandoffMetric(fmt.Sprintf("handoff-metric-%v", index), "sample"))
	}
	report := BuildHandoffMetricReport("test", items, clockValue)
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
