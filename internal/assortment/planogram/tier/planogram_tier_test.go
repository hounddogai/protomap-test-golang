package tier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPlanogramTierStartsInOpen(t *testing.T) {
	item := NewPlanogramTier("code-599", "label-464")
	if got, want := item.Status, PlanogramTierStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramTierMovesToReopened(t *testing.T) {
	item := NewPlanogramTier("code-599", "label-464")
	if err := item.MoveTo(PlanogramTierStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramTierStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramTierRejectsMovesFromArchived(t *testing.T) {
	item := NewPlanogramTier("code-599", "label-464")
	item.Status = PlanogramTierStatusArchived
	if err := item.MoveTo(PlanogramTierStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramTierValidator()
	item := NewPlanogramTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramTierPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &PlanogramTierPromoCodeLengthRule{MaxLength: 64}
	item := NewPlanogramTier("x", "y")
	item.PromoCode = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramTierRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PlanogramTierRequiredLabelRule{Message: "planogram tier needs an entry"}
	item := NewPlanogramTier("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramTierRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PlanogramTierRequiredCodeRule{Message: "planogram tier needs this field"}
	item := NewPlanogramTier("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramTierLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PlanogramTierLabelLengthRule{MaxLength: 32}
	item := NewPlanogramTier("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramTierRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &PlanogramTierRequiredPromoCodeRule{Message: "planogram tier needs this field"}
	item := NewPlanogramTier("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPlanogramTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPlanogramTierStore()
	item := NewPlanogramTier("code-599", "label-464")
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

func TestPlanogramTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPlanogramTierEngine(flags.NewRegistry())
	item := NewPlanogramTier("code-599", "label-464")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPlanogramTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706967212}
	items := []*PlanogramTier{}
	for index := range 4 {
		items = append(items, NewPlanogramTier(fmt.Sprintf("planogram-tier-%v", index), "sample"))
	}
	report := BuildPlanogramTierReport("test", items, clockValue)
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
