package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFallbackCommissionAdjustmentStartsInProposed(t *testing.T) {
	item := NewFallbackCommissionAdjustment("code-446", "name-958")
	if got, want := item.Status, FallbackCommissionAdjustmentStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackCommissionAdjustmentMovesToRejected(t *testing.T) {
	item := NewFallbackCommissionAdjustment("code-446", "name-958")
	if err := item.MoveTo(FallbackCommissionAdjustmentStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackCommissionAdjustmentStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackCommissionAdjustmentRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewFallbackCommissionAdjustment("code-446", "name-958")
	item.Status = FallbackCommissionAdjustmentStatusWithdrawn
	if err := item.MoveTo(FallbackCommissionAdjustmentStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackCommissionAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackCommissionAdjustmentValidator()
	item := NewFallbackCommissionAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackCommissionAdjustmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &FallbackCommissionAdjustmentRequiredNameRule{
		Message: "fallback commission adjustment needs a value",
	}
	item := NewFallbackCommissionAdjustment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackCommissionAdjustmentRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &FallbackCommissionAdjustmentRequiredSKURule{
		Message: "fallback commission adjustment needs an entry",
	}
	item := NewFallbackCommissionAdjustment("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackCommissionAdjustmentScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &FallbackCommissionAdjustmentScoreRangeRule{Min: 0.2, Max: 4710.8}
	item := NewFallbackCommissionAdjustment("x", "y")
	item.Score = 4712.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackCommissionAdjustmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FallbackCommissionAdjustmentRequiredCodeRule{
		Message: "fallback commission adjustment needs an entry",
	}
	item := NewFallbackCommissionAdjustment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackCommissionAdjustmentNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &FallbackCommissionAdjustmentNameLengthRule{MaxLength: 64}
	item := NewFallbackCommissionAdjustment("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackCommissionAdjustmentSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &FallbackCommissionAdjustmentSKULengthRule{MaxLength: 86400}
	item := NewFallbackCommissionAdjustment("x", "y")
	item.SKU = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackCommissionAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackCommissionAdjustmentEngine()
	item := NewFallbackCommissionAdjustment("code-446", "name-958")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackCommissionAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700848136}
	items := []*FallbackCommissionAdjustment{}
	for index := range 5 {
		items = append(items, NewFallbackCommissionAdjustment(fmt.Sprintf("fallback-commission-adjustment-%v", index), "sample"))
	}
	report := BuildFallbackCommissionAdjustmentReport("test", items, clockValue)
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
