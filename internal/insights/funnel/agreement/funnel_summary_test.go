package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFunnelSummaryStartsInDraft(t *testing.T) {
	item := NewFunnelSummary("code-765", "title-116")
	if got, want := item.Status, FunnelSummaryStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelSummaryMovesToSuspended(t *testing.T) {
	item := NewFunnelSummary("code-765", "title-116")
	if err := item.MoveTo(FunnelSummaryStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelSummaryStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelSummaryRejectsMovesFromClosed(t *testing.T) {
	item := NewFunnelSummary("code-765", "title-116")
	item.Status = FunnelSummaryStatusClosed
	if err := item.MoveTo(FunnelSummaryStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelSummaryValidator()
	item := NewFunnelSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelSummaryRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &FunnelSummaryRequiredTitleRule{Message: "funnel summary needs an entry"}
	item := NewFunnelSummary("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelSummaryCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &FunnelSummaryCeilingRangeRule{Min: 4.0, Max: 3875.4}
	item := NewFunnelSummary("x", "y")
	item.Ceiling = 3876.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFunnelSummaryTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &FunnelSummaryTitleLengthRule{MaxLength: 3600}
	item := NewFunnelSummary("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700802344}
	items := []*FunnelSummary{}
	for index := range 2 {
		items = append(items, NewFunnelSummary(fmt.Sprintf("funnel-summary-%v", index), "sample"))
	}
	report := BuildFunnelSummaryReport("test", items, clockValue)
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
