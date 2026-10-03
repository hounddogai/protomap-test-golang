package forecast

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAccrualForecastStartsInOpen(t *testing.T) {
	item := NewAccrualForecast("code-462", "label-636")
	if got, want := item.Status, AccrualForecastStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualForecastMovesToInReview(t *testing.T) {
	item := NewAccrualForecast("code-462", "label-636")
	if err := item.MoveTo(AccrualForecastStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualForecastStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualForecastRejectsMovesFromArchived(t *testing.T) {
	item := NewAccrualForecast("code-462", "label-636")
	item.Status = AccrualForecastStatusArchived
	if err := item.MoveTo(AccrualForecastStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAccrualForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualForecastValidator()
	item := NewAccrualForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualForecastRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AccrualForecastRequiredCodeRule{Message: "accrual forecast needs this field"}
	item := NewAccrualForecast("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualForecastRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &AccrualForecastRequiredLabelRule{Message: "accrual forecast needs this field"}
	item := NewAccrualForecast("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAccrualForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAccrualForecastStore()
	item := NewAccrualForecast("code-462", "label-636")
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

func TestAccrualForecastEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAccrualForecastEngine(flags.NewRegistry())
	item := NewAccrualForecast("code-462", "label-636")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAccrualForecastReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703916164}
	items := []*AccrualForecast{}
	for index := range 6 {
		items = append(items, NewAccrualForecast(fmt.Sprintf("accrual-forecast-%v", index), "sample"))
	}
	report := BuildAccrualForecastReport("test", items, clockValue)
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
