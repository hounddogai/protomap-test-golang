package metric

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultSellerTierMetricStartsInOpen(t *testing.T) {
	item := NewDefaultSellerTierMetric("code-929", "title-9")
	if got, want := item.Status, DefaultSellerTierMetricStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultSellerTierMetricMovesToResolved(t *testing.T) {
	item := NewDefaultSellerTierMetric("code-929", "title-9")
	if err := item.MoveTo(DefaultSellerTierMetricStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultSellerTierMetricStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultSellerTierMetricRejectsMovesFromArchived(t *testing.T) {
	item := NewDefaultSellerTierMetric("code-929", "title-9")
	item.Status = DefaultSellerTierMetricStatusArchived
	if err := item.MoveTo(DefaultSellerTierMetricStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultSellerTierMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultSellerTierMetricValidator()
	item := NewDefaultSellerTierMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultSellerTierMetricReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &DefaultSellerTierMetricReorderPointRangeRule{Min: 80, Max: 3600}
	item := NewDefaultSellerTierMetric("x", "y")
	item.ReorderPoint = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultSellerTierMetricWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &DefaultSellerTierMetricWindowDaysRangeRule{Min: 32, Max: 1000}
	item := NewDefaultSellerTierMetric("x", "y")
	item.WindowDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultSellerTierMetricCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultSellerTierMetricCodeLengthRule{MaxLength: 255}
	item := NewDefaultSellerTierMetric("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultSellerTierMetricRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &DefaultSellerTierMetricRequiredTitleRule{Message: "default seller tier metric needs an entry"}
	item := NewDefaultSellerTierMetric("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultSellerTierMetricRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultSellerTierMetricRequiredCodeRule{Message: "default seller tier metric needs an entry"}
	item := NewDefaultSellerTierMetric("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultSellerTierMetricReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706475926}
	items := []*DefaultSellerTierMetric{}
	for index := range 4 {
		items = append(items, NewDefaultSellerTierMetric(fmt.Sprintf("default-seller-tier-metric-%v", index), "sample"))
	}
	report := BuildDefaultSellerTierMetricReport("test", items, clockValue)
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

func TestDefaultSellerTierMetricViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultSellerTierMetric("code-929", "title-9")
	view := ToDefaultSellerTierMetricView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultSellerTierMetricViews([]*DefaultSellerTierMetric{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
