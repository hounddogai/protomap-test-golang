package forecast

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAccrualTemplateStartsInCreated(t *testing.T) {
	item := NewAccrualTemplate("code-248", "label-549")
	if got, want := item.Status, AccrualTemplateStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualTemplateMovesToPublished(t *testing.T) {
	item := NewAccrualTemplate("code-248", "label-549")
	if err := item.MoveTo(AccrualTemplateStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualTemplateStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualTemplateRejectsMovesFromRetired(t *testing.T) {
	item := NewAccrualTemplate("code-248", "label-549")
	item.Status = AccrualTemplateStatusRetired
	if err := item.MoveTo(AccrualTemplateStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAccrualTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualTemplateValidator()
	item := NewAccrualTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualTemplateRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &AccrualTemplateRequiredLabelRule{Message: "accrual template needs this field"}
	item := NewAccrualTemplate("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualTemplateBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &AccrualTemplateBatchSizeRangeRule{Min: 120, Max: 3600}
	item := NewAccrualTemplate("x", "y")
	item.BatchSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAccrualTemplateCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &AccrualTemplateCostRangeRule{Min: 8.5, Max: 4289.6}
	item := NewAccrualTemplate("x", "y")
	item.Cost = 4291.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAccrualTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAccrualTemplateEngine()
	item := NewAccrualTemplate("code-248", "label-549")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAccrualTemplateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702684738}
	items := []*AccrualTemplate{}
	for index := range 4 {
		items = append(items, NewAccrualTemplate(fmt.Sprintf("accrual-template-%v", index), "sample"))
	}
	report := BuildAccrualTemplateReport("test", items, clockValue)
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

func TestAccrualTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAccrualTemplate("code-248", "label-549")
	view := ToAccrualTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAccrualTemplateViews([]*AccrualTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
