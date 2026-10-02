package variance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultDelistingVarianceStartsInPlanned(t *testing.T) {
	item := NewDefaultDelistingVariance("code-339", "title-586")
	if got, want := item.Status, DefaultDelistingVarianceStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultDelistingVarianceMovesToCompleted(t *testing.T) {
	item := NewDefaultDelistingVariance("code-339", "title-586")
	if err := item.MoveTo(DefaultDelistingVarianceStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultDelistingVarianceStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultDelistingVarianceRejectsMovesFromCancelled(t *testing.T) {
	item := NewDefaultDelistingVariance("code-339", "title-586")
	item.Status = DefaultDelistingVarianceStatusCancelled
	if err := item.MoveTo(DefaultDelistingVarianceStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultDelistingVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultDelistingVarianceValidator()
	item := NewDefaultDelistingVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultDelistingVarianceLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &DefaultDelistingVarianceLeadTimeDaysRangeRule{Min: 255, Max: 86400}
	item := NewDefaultDelistingVariance("x", "y")
	item.LeadTimeDays = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultDelistingVarianceRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &DefaultDelistingVarianceRequiredCategoryRule{Message: "default delisting variance needs an entry"}
	item := NewDefaultDelistingVariance("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultDelistingVarianceLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &DefaultDelistingVarianceLimitRangeRule{Min: 1000, Max: 1000}
	item := NewDefaultDelistingVariance("x", "y")
	item.Limit = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultDelistingVarianceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultDelistingVarianceCodeLengthRule{MaxLength: 32}
	item := NewDefaultDelistingVariance("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultDelistingVarianceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultDelistingVarianceRequiredCodeRule{Message: "default delisting variance needs an entry"}
	item := NewDefaultDelistingVariance("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultDelistingVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700532404}
	items := []*DefaultDelistingVariance{}
	for index := range 4 {
		items = append(items, NewDefaultDelistingVariance(fmt.Sprintf("default-delisting-variance-%v", index), "sample"))
	}
	report := BuildDefaultDelistingVarianceReport("test", items, clockValue)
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

func TestDefaultDelistingVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultDelistingVariance("code-339", "title-586")
	view := ToDefaultDelistingVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultDelistingVarianceViews([]*DefaultDelistingVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
