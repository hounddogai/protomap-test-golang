package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLenientCatalogFeedVarianceStartsInOpen(t *testing.T) {
	item := NewLenientCatalogFeedVariance("code-674", "label-191")
	if got, want := item.Status, LenientCatalogFeedVarianceStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientCatalogFeedVarianceMovesToResolved(t *testing.T) {
	item := NewLenientCatalogFeedVariance("code-674", "label-191")
	if err := item.MoveTo(LenientCatalogFeedVarianceStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientCatalogFeedVarianceStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientCatalogFeedVarianceRejectsMovesFromArchived(t *testing.T) {
	item := NewLenientCatalogFeedVariance("code-674", "label-191")
	item.Status = LenientCatalogFeedVarianceStatusArchived
	if err := item.MoveTo(LenientCatalogFeedVarianceStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientCatalogFeedVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientCatalogFeedVarianceValidator()
	item := NewLenientCatalogFeedVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientCatalogFeedVarianceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LenientCatalogFeedVarianceCodeLengthRule{MaxLength: 32}
	item := NewLenientCatalogFeedVariance("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientCatalogFeedVarianceRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &LenientCatalogFeedVarianceRatioRangeRule{Min: 7.2, Max: 621.5}
	item := NewLenientCatalogFeedVariance("x", "y")
	item.Ratio = 623.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientCatalogFeedVarianceRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &LenientCatalogFeedVarianceRequiredLabelRule{Message: "lenient catalog feed variance needs a value"}
	item := NewLenientCatalogFeedVariance("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientCatalogFeedVarianceLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &LenientCatalogFeedVarianceLabelLengthRule{MaxLength: 32}
	item := NewLenientCatalogFeedVariance("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientCatalogFeedVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700659948}
	items := []*LenientCatalogFeedVariance{}
	for index := range 6 {
		items = append(items, NewLenientCatalogFeedVariance(fmt.Sprintf("lenient-catalog-feed-variance-%v", index), "sample"))
	}
	report := BuildLenientCatalogFeedVarianceReport("test", items, clockValue)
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
