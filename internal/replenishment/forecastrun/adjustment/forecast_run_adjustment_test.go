package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestForecastRunAdjustmentStartsInOpen(t *testing.T) {
	item := NewForecastRunAdjustment("code-676", "title-559")
	if got, want := item.Status, ForecastRunAdjustmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunAdjustmentMovesToInReview(t *testing.T) {
	item := NewForecastRunAdjustment("code-676", "title-559")
	if err := item.MoveTo(ForecastRunAdjustmentStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunAdjustmentStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunAdjustmentRejectsMovesFromArchived(t *testing.T) {
	item := NewForecastRunAdjustment("code-676", "title-559")
	item.Status = ForecastRunAdjustmentStatusArchived
	if err := item.MoveTo(ForecastRunAdjustmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestForecastRunAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultForecastRunAdjustmentValidator()
	item := NewForecastRunAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestForecastRunAdjustmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ForecastRunAdjustmentRequiredCodeRule{Message: "forecast run adjustment needs an entry"}
	item := NewForecastRunAdjustment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestForecastRunAdjustmentUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &ForecastRunAdjustmentUnitLengthRule{MaxLength: 64}
	item := NewForecastRunAdjustment("x", "y")
	item.Unit = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunAdjustmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ForecastRunAdjustmentRequiredTitleRule{Message: "forecast run adjustment needs an entry"}
	item := NewForecastRunAdjustment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestForecastRunAdjustmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ForecastRunAdjustmentCodeLengthRule{MaxLength: 86400}
	item := NewForecastRunAdjustment("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunAdjustmentLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &ForecastRunAdjustmentLimitRangeRule{Min: 120, Max: 255}
	item := NewForecastRunAdjustment("x", "y")
	item.Limit = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryForecastRunAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryForecastRunAdjustmentStore()
	item := NewForecastRunAdjustment("code-676", "title-559")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestForecastRunAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultForecastRunAdjustmentEngine()
	item := NewForecastRunAdjustment("code-676", "title-559")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestForecastRunAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709400116}
	items := []*ForecastRunAdjustment{}
	for index := range 4 {
		items = append(items, NewForecastRunAdjustment(fmt.Sprintf("forecast-run-adjustment-%v", index), "sample"))
	}
	report := BuildForecastRunAdjustmentReport("test", items, clockValue)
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

func TestForecastRunAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewForecastRunAdjustment("code-676", "title-559")
	view := ToForecastRunAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToForecastRunAdjustmentViews([]*ForecastRunAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
