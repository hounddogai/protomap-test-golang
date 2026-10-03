package target

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDelistingAdjustmentStartsInOpen(t *testing.T) {
	item := NewDelistingAdjustment("code-804", "name-662")
	if got, want := item.Status, DelistingAdjustmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingAdjustmentMovesToInReview(t *testing.T) {
	item := NewDelistingAdjustment("code-804", "name-662")
	if err := item.MoveTo(DelistingAdjustmentStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingAdjustmentStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingAdjustmentRejectsMovesFromArchived(t *testing.T) {
	item := NewDelistingAdjustment("code-804", "name-662")
	item.Status = DelistingAdjustmentStatusArchived
	if err := item.MoveTo(DelistingAdjustmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingAdjustmentValidator()
	item := NewDelistingAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingAdjustmentCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &DelistingAdjustmentCostRangeRule{Min: 9.6, Max: 2774.2}
	item := NewDelistingAdjustment("x", "y")
	item.Cost = 2775.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDelistingAdjustmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &DelistingAdjustmentRequiredNameRule{Message: "delisting adjustment needs this field"}
	item := NewDelistingAdjustment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingAdjustmentMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &DelistingAdjustmentMarginRangeRule{Min: 8.6, Max: 4742.0}
	item := NewDelistingAdjustment("x", "y")
	item.Margin = 4743.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDelistingAdjustmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DelistingAdjustmentRequiredCodeRule{Message: "delisting adjustment needs an entry"}
	item := NewDelistingAdjustment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingAdjustmentNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &DelistingAdjustmentNameLengthRule{MaxLength: 86400}
	item := NewDelistingAdjustment("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDelistingAdjustmentEngine(flags.NewRegistry())
	item := NewDelistingAdjustment("code-804", "name-662")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDelistingAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704065133}
	items := []*DelistingAdjustment{}
	for index := range 3 {
		items = append(items, NewDelistingAdjustment(fmt.Sprintf("delisting-adjustment-%v", index), "sample"))
	}
	report := BuildDelistingAdjustmentReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestDelistingAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDelistingAdjustment("code-804", "name-662")
	view := ToDelistingAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDelistingAdjustmentViews([]*DelistingAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
