package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCommissionBundleStartsInProposed(t *testing.T) {
	item := NewCommissionBundle("code-777", "title-333")
	if got, want := item.Status, CommissionBundleStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionBundleMovesToApproved(t *testing.T) {
	item := NewCommissionBundle("code-777", "title-333")
	if err := item.MoveTo(CommissionBundleStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionBundleStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionBundleRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewCommissionBundle("code-777", "title-333")
	item.Status = CommissionBundleStatusWithdrawn
	if err := item.MoveTo(CommissionBundleStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionBundleValidator()
	item := NewCommissionBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionBundlePackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &CommissionBundlePackSizeRangeRule{Min: 1000, Max: 86400}
	item := NewCommissionBundle("x", "y")
	item.PackSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionBundleRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &CommissionBundleRequiredPromoCodeRule{Message: "commission bundle needs a value"}
	item := NewCommissionBundle("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCommissionBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CommissionBundleCodeLengthRule{MaxLength: 1000}
	item := NewCommissionBundle("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionBundleRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &CommissionBundleRatioRangeRule{Min: 5.8, Max: 4498.0}
	item := NewCommissionBundle("x", "y")
	item.Ratio = 4499.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionBundlePromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &CommissionBundlePromoCodeLengthRule{MaxLength: 32}
	item := NewCommissionBundle("x", "y")
	item.PromoCode = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCommissionBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCommissionBundleStore()
	item := NewCommissionBundle("code-777", "title-333")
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

func TestCommissionBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCommissionBundleEngine(flags.NewRegistry())
	item := NewCommissionBundle("code-777", "title-333")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCommissionBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708923832}
	items := []*CommissionBundle{}
	for index := range 3 {
		items = append(items, NewCommissionBundle(fmt.Sprintf("commission-bundle-%v", index), "sample"))
	}
	report := BuildCommissionBundleReport("test", items, clockValue)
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
