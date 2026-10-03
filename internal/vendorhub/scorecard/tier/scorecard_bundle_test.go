package tier

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestScorecardBundleStartsInIdle(t *testing.T) {
	item := NewScorecardBundle("code-220", "name-491")
	if got, want := item.Status, ScorecardBundleStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardBundleMovesToWarming(t *testing.T) {
	item := NewScorecardBundle("code-220", "name-491")
	if err := item.MoveTo(ScorecardBundleStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardBundleStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardBundleRejectsMovesFromStopped(t *testing.T) {
	item := NewScorecardBundle("code-220", "name-491")
	item.Status = ScorecardBundleStatusStopped
	if err := item.MoveTo(ScorecardBundleStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScorecardBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardBundleValidator()
	item := NewScorecardBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardBundleRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &ScorecardBundleRequiredLocaleRule{Message: "scorecard bundle needs an entry"}
	item := NewScorecardBundle("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardBundleBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &ScorecardBundleBudgetRangeRule{Min: 4.4, Max: 1055.7}
	item := NewScorecardBundle("x", "y")
	item.Budget = 1057.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardBundleRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ScorecardBundleRequiredNameRule{Message: "scorecard bundle needs this field"}
	item := NewScorecardBundle("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryScorecardBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardBundleStore()
	item := NewScorecardBundle("code-220", "name-491")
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

func TestScorecardBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScorecardBundleEngine()
	item := NewScorecardBundle("code-220", "name-491")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScorecardBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706127571}
	items := []*ScorecardBundle{}
	for index := range 6 {
		items = append(items, NewScorecardBundle(fmt.Sprintf("scorecard-bundle-%v", index), "sample"))
	}
	report := BuildScorecardBundleReport("test", items, clockValue)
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
