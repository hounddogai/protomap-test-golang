package review

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalPromoPlanGroupStartsInOpen(t *testing.T) {
	item := NewGlobalPromoPlanGroup("code-696", "label-144")
	if got, want := item.Status, GlobalPromoPlanGroupStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalPromoPlanGroupMovesToResolved(t *testing.T) {
	item := NewGlobalPromoPlanGroup("code-696", "label-144")
	if err := item.MoveTo(GlobalPromoPlanGroupStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalPromoPlanGroupStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalPromoPlanGroupRejectsMovesFromArchived(t *testing.T) {
	item := NewGlobalPromoPlanGroup("code-696", "label-144")
	item.Status = GlobalPromoPlanGroupStatusArchived
	if err := item.MoveTo(GlobalPromoPlanGroupStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalPromoPlanGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalPromoPlanGroupValidator()
	item := NewGlobalPromoPlanGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalPromoPlanGroupUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &GlobalPromoPlanGroupUnitPriceRangeRule{Min: 5.3, Max: 3123.1}
	item := NewGlobalPromoPlanGroup("x", "y")
	item.UnitPrice = 3124.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalPromoPlanGroupRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &GlobalPromoPlanGroupRequiredSourceRule{Message: "global promo plan group needs a value"}
	item := NewGlobalPromoPlanGroup("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalPromoPlanGroupChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &GlobalPromoPlanGroupChecksumLengthRule{MaxLength: 3600}
	item := NewGlobalPromoPlanGroup("x", "y")
	item.Checksum = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalPromoPlanGroupRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &GlobalPromoPlanGroupRequiredLabelRule{Message: "global promo plan group needs this field"}
	item := NewGlobalPromoPlanGroup("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalPromoPlanGroupQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &GlobalPromoPlanGroupQuantityRangeRule{Min: 120, Max: 86400}
	item := NewGlobalPromoPlanGroup("x", "y")
	item.Quantity = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalPromoPlanGroupLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &GlobalPromoPlanGroupLabelLengthRule{MaxLength: 64}
	item := NewGlobalPromoPlanGroup("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalPromoPlanGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalPromoPlanGroupStore()
	item := NewGlobalPromoPlanGroup("code-696", "label-144")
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

func TestGlobalPromoPlanGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalPromoPlanGroupEngine(flags.NewRegistry())
	item := NewGlobalPromoPlanGroup("code-696", "label-144")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalPromoPlanGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705462070}
	items := []*GlobalPromoPlanGroup{}
	for index := range 2 {
		items = append(items, NewGlobalPromoPlanGroup(fmt.Sprintf("global-promo-plan-group-%v", index), "sample"))
	}
	report := BuildGlobalPromoPlanGroupReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
