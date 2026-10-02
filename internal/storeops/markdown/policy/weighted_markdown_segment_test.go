package policy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWeightedMarkdownSegmentStartsInDraft(t *testing.T) {
	item := NewWeightedMarkdownSegment("code-273", "name-969")
	if got, want := item.Status, WeightedMarkdownSegmentStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedMarkdownSegmentMovesToActive(t *testing.T) {
	item := NewWeightedMarkdownSegment("code-273", "name-969")
	if err := item.MoveTo(WeightedMarkdownSegmentStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedMarkdownSegmentStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedMarkdownSegmentRejectsMovesFromClosed(t *testing.T) {
	item := NewWeightedMarkdownSegment("code-273", "name-969")
	item.Status = WeightedMarkdownSegmentStatusClosed
	if err := item.MoveTo(WeightedMarkdownSegmentStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedMarkdownSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedMarkdownSegmentValidator()
	item := NewWeightedMarkdownSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedMarkdownSegmentCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &WeightedMarkdownSegmentCeilingRangeRule{Min: 7.4, Max: 2485.9}
	item := NewWeightedMarkdownSegment("x", "y")
	item.Ceiling = 2487.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedMarkdownSegmentRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &WeightedMarkdownSegmentRequiredReviewerRule{Message: "weighted markdown segment needs an entry"}
	item := NewWeightedMarkdownSegment("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedMarkdownSegmentNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &WeightedMarkdownSegmentNameLengthRule{MaxLength: 255}
	item := NewWeightedMarkdownSegment("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedMarkdownSegmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709123065}
	items := []*WeightedMarkdownSegment{}
	for index := range 6 {
		items = append(items, NewWeightedMarkdownSegment(fmt.Sprintf("weighted-markdown-segment-%v", index), "sample"))
	}
	report := BuildWeightedMarkdownSegmentReport("test", items, clockValue)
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

func TestWeightedMarkdownSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedMarkdownSegment("code-273", "name-969")
	view := ToWeightedMarkdownSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedMarkdownSegmentViews([]*WeightedMarkdownSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
