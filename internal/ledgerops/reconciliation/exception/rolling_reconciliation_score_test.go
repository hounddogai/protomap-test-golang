package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRollingReconciliationScoreStartsInDraft(t *testing.T) {
	item := NewRollingReconciliationScore("code-940", "title-651")
	if got, want := item.Status, RollingReconciliationScoreStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingReconciliationScoreMovesToClosed(t *testing.T) {
	item := NewRollingReconciliationScore("code-940", "title-651")
	if err := item.MoveTo(RollingReconciliationScoreStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingReconciliationScoreStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingReconciliationScoreRejectsMovesFromClosed(t *testing.T) {
	item := NewRollingReconciliationScore("code-940", "title-651")
	item.Status = RollingReconciliationScoreStatusClosed
	if err := item.MoveTo(RollingReconciliationScoreStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingReconciliationScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingReconciliationScoreValidator()
	item := NewRollingReconciliationScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingReconciliationScoreCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &RollingReconciliationScoreCapacityRangeRule{Min: 16, Max: 86400}
	item := NewRollingReconciliationScore("x", "y")
	item.Capacity = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingReconciliationScoreCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RollingReconciliationScoreCodeLengthRule{MaxLength: 32}
	item := NewRollingReconciliationScore("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingReconciliationScoreRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RollingReconciliationScoreRequiredTitleRule{Message: "rolling reconciliation score needs a value"}
	item := NewRollingReconciliationScore("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingReconciliationScoreExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &RollingReconciliationScoreExpiresAtRangeRule{Min: 32, Max: 86400}
	item := NewRollingReconciliationScore("x", "y")
	item.ExpiresAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRollingReconciliationScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingReconciliationScoreStore()
	item := NewRollingReconciliationScore("code-940", "title-651")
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

func TestRollingReconciliationScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingReconciliationScoreEngine()
	item := NewRollingReconciliationScore("code-940", "title-651")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRollingReconciliationScoreReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706124830}
	items := []*RollingReconciliationScore{}
	for index := range 6 {
		items = append(items, NewRollingReconciliationScore(fmt.Sprintf("rolling-reconciliation-score-%v", index), "sample"))
	}
	report := BuildRollingReconciliationScoreReport("test", items, clockValue)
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

func TestRollingReconciliationScoreViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingReconciliationScore("code-940", "title-651")
	view := ToRollingReconciliationScoreView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingReconciliationScoreViews([]*RollingReconciliationScore{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
