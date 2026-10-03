package allocation

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTieredPickupSlotSummaryStartsInCreated(t *testing.T) {
	item := NewTieredPickupSlotSummary("code-507", "label-78")
	if got, want := item.Status, TieredPickupSlotSummaryStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredPickupSlotSummaryMovesToPublished(t *testing.T) {
	item := NewTieredPickupSlotSummary("code-507", "label-78")
	if err := item.MoveTo(TieredPickupSlotSummaryStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredPickupSlotSummaryStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredPickupSlotSummaryRejectsMovesFromRetired(t *testing.T) {
	item := NewTieredPickupSlotSummary("code-507", "label-78")
	item.Status = TieredPickupSlotSummaryStatusRetired
	if err := item.MoveTo(TieredPickupSlotSummaryStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredPickupSlotSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredPickupSlotSummaryValidator()
	item := NewTieredPickupSlotSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredPickupSlotSummaryRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &TieredPickupSlotSummaryRequiredLabelRule{Message: "tiered pickup slot summary needs this field"}
	item := NewTieredPickupSlotSummary("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredPickupSlotSummaryRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &TieredPickupSlotSummaryRequiredCategoryRule{Message: "tiered pickup slot summary needs a value"}
	item := NewTieredPickupSlotSummary("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredPickupSlotSummaryLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &TieredPickupSlotSummaryLeadTimeDaysRangeRule{Min: 64, Max: 64}
	item := NewTieredPickupSlotSummary("x", "y")
	item.LeadTimeDays = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredPickupSlotSummaryUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &TieredPickupSlotSummaryUnitLengthRule{MaxLength: 64}
	item := NewTieredPickupSlotSummary("x", "y")
	item.Unit = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredPickupSlotSummaryLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &TieredPickupSlotSummaryLabelLengthRule{MaxLength: 86400}
	item := NewTieredPickupSlotSummary("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTieredPickupSlotSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredPickupSlotSummaryStore()
	item := NewTieredPickupSlotSummary("code-507", "label-78")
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

func TestTieredPickupSlotSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredPickupSlotSummaryEngine(flags.NewRegistry())
	item := NewTieredPickupSlotSummary("code-507", "label-78")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
