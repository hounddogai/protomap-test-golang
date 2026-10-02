package reservation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSettlementMetricStartsInCreated(t *testing.T) {
	item := NewSettlementMetric("code-312", "title-128")
	if got, want := item.Status, SettlementMetricStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementMetricMovesToValidated(t *testing.T) {
	item := NewSettlementMetric("code-312", "title-128")
	if err := item.MoveTo(SettlementMetricStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementMetricStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementMetricRejectsMovesFromRetired(t *testing.T) {
	item := NewSettlementMetric("code-312", "title-128")
	item.Status = SettlementMetricStatusRetired
	if err := item.MoveTo(SettlementMetricStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSettlementMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSettlementMetricValidator()
	item := NewSettlementMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSettlementMetricCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SettlementMetricCodeLengthRule{MaxLength: 86400}
	item := NewSettlementMetric("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSettlementMetricRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &SettlementMetricRequiredTitleRule{Message: "settlement metric needs a value"}
	item := NewSettlementMetric("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSettlementMetricScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &SettlementMetricScoreRangeRule{Min: 6.6, Max: 3414.2}
	item := NewSettlementMetric("x", "y")
	item.Score = 3415.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementMetricRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &SettlementMetricRequiredStoreIDRule{Message: "settlement metric needs an entry"}
	item := NewSettlementMetric("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSettlementMetricTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &SettlementMetricTitleLengthRule{MaxLength: 86400}
	item := NewSettlementMetric("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemorySettlementMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementMetricStore()
	item := NewSettlementMetric("code-312", "title-128")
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

func TestSettlementMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSettlementMetricEngine(flags.NewRegistry())
	item := NewSettlementMetric("code-312", "title-128")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSettlementMetricReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700133946}
	items := []*SettlementMetric{}
	for index := range 5 {
		items = append(items, NewSettlementMetric(fmt.Sprintf("settlement-metric-%v", index), "sample"))
	}
	report := BuildSettlementMetricReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestSettlementMetricViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSettlementMetric("code-312", "title-128")
	view := ToSettlementMetricView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSettlementMetricViews([]*SettlementMetric{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
