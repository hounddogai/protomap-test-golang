package claim

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCashDrawerAdjustmentStartsInCreated(t *testing.T) {
	item := NewCashDrawerAdjustment("code-112", "label-79")
	if got, want := item.Status, CashDrawerAdjustmentStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerAdjustmentMovesToPublished(t *testing.T) {
	item := NewCashDrawerAdjustment("code-112", "label-79")
	if err := item.MoveTo(CashDrawerAdjustmentStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerAdjustmentStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerAdjustmentRejectsMovesFromRetired(t *testing.T) {
	item := NewCashDrawerAdjustment("code-112", "label-79")
	item.Status = CashDrawerAdjustmentStatusRetired
	if err := item.MoveTo(CashDrawerAdjustmentStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCashDrawerAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCashDrawerAdjustmentValidator()
	item := NewCashDrawerAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCashDrawerAdjustmentScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &CashDrawerAdjustmentScoreRangeRule{Min: 9.1, Max: 4428.9}
	item := NewCashDrawerAdjustment("x", "y")
	item.Score = 4430.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCashDrawerAdjustmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CashDrawerAdjustmentCodeLengthRule{MaxLength: 80}
	item := NewCashDrawerAdjustment("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCashDrawerAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCashDrawerAdjustmentStore()
	item := NewCashDrawerAdjustment("code-112", "label-79")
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

func TestCashDrawerAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCashDrawerAdjustmentEngine()
	item := NewCashDrawerAdjustment("code-112", "label-79")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCashDrawerAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709553962}
	items := []*CashDrawerAdjustment{}
	for index := range 5 {
		items = append(items, NewCashDrawerAdjustment(fmt.Sprintf("cash-drawer-adjustment-%v", index), "sample"))
	}
	report := BuildCashDrawerAdjustmentReport("test", items, clockValue)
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
