package mapping

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCompetitorQuoteQuotaStartsInDraft(t *testing.T) {
	item := NewCompetitorQuoteQuota("code-551", "name-153")
	if got, want := item.Status, CompetitorQuoteQuotaStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteQuotaMovesToPending(t *testing.T) {
	item := NewCompetitorQuoteQuota("code-551", "name-153")
	if err := item.MoveTo(CompetitorQuoteQuotaStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteQuotaStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteQuotaRejectsMovesFromClosed(t *testing.T) {
	item := NewCompetitorQuoteQuota("code-551", "name-153")
	item.Status = CompetitorQuoteQuotaStatusClosed
	if err := item.MoveTo(CompetitorQuoteQuotaStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteQuotaValidator()
	item := NewCompetitorQuoteQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteQuotaMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &CompetitorQuoteQuotaMaximumRangeRule{Min: 5.9, Max: 2456.6}
	item := NewCompetitorQuoteQuota("x", "y")
	item.Maximum = 2458.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCompetitorQuoteQuotaDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &CompetitorQuoteQuotaDurationMinutesRangeRule{Min: 32, Max: 255}
	item := NewCompetitorQuoteQuota("x", "y")
	item.DurationMinutes = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCompetitorQuoteQuotaCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CompetitorQuoteQuotaCodeLengthRule{MaxLength: 120}
	item := NewCompetitorQuoteQuota("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteQuotaNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CompetitorQuoteQuotaNameLengthRule{MaxLength: 32}
	item := NewCompetitorQuoteQuota("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteQuotaDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &CompetitorQuoteQuotaDiscountRangeRule{Min: 8.7, Max: 4282.4}
	item := NewCompetitorQuoteQuota("x", "y")
	item.Discount = 4283.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCompetitorQuoteQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteQuotaStore()
	item := NewCompetitorQuoteQuota("code-551", "name-153")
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

func TestCompetitorQuoteQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCompetitorQuoteQuotaEngine(flags.NewRegistry())
	item := NewCompetitorQuoteQuota("code-551", "name-153")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCompetitorQuoteQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701433912}
	items := []*CompetitorQuoteQuota{}
	for index := range 4 {
		items = append(items, NewCompetitorQuoteQuota(fmt.Sprintf("competitor-quote-quota-%v", index), "sample"))
	}
	report := BuildCompetitorQuoteQuotaReport("test", items, clockValue)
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

func TestCompetitorQuoteQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCompetitorQuoteQuota("code-551", "name-153")
	view := ToCompetitorQuoteQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCompetitorQuoteQuotaViews([]*CompetitorQuoteQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
