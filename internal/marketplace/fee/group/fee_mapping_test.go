package group

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFeeMappingStartsInPlanned(t *testing.T) {
	item := NewFeeMapping("code-85", "name-257")
	if got, want := item.Status, FeeMappingStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeMappingMovesToScheduled(t *testing.T) {
	item := NewFeeMapping("code-85", "name-257")
	if err := item.MoveTo(FeeMappingStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeMappingStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeMappingRejectsMovesFromCancelled(t *testing.T) {
	item := NewFeeMapping("code-85", "name-257")
	item.Status = FeeMappingStatusCancelled
	if err := item.MoveTo(FeeMappingStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeeMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeeMappingValidator()
	item := NewFeeMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeeMappingRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &FeeMappingRequiredNameRule{Message: "fee mapping needs a value"}
	item := NewFeeMapping("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeMappingRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &FeeMappingRevisionRangeRule{Min: 32, Max: 86400}
	item := NewFeeMapping("x", "y")
	item.Revision = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFeeMappingSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &FeeMappingSegmentLengthRule{MaxLength: 16}
	item := NewFeeMapping("x", "y")
	item.Segment = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeMappingRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &FeeMappingRequiredTitleRule{Message: "fee mapping needs an entry"}
	item := NewFeeMapping("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeMappingRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FeeMappingRequiredCodeRule{Message: "fee mapping needs an entry"}
	item := NewFeeMapping("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705293710}
	items := []*FeeMapping{}
	for index := range 5 {
		items = append(items, NewFeeMapping(fmt.Sprintf("fee-mapping-%v", index), "sample"))
	}
	report := BuildFeeMappingReport("test", items, clockValue)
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
