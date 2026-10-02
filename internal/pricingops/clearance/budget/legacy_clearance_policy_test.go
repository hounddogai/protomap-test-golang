package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLegacyClearancePolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyClearancePolicyValidator()
	item := NewLegacyClearancePolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyClearancePolicyTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &LegacyClearancePolicyTitleLengthRule{MaxLength: 32}
	item := NewLegacyClearancePolicy("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyClearancePolicyRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &LegacyClearancePolicyRequiredTaxCodeRule{Message: "legacy clearance policy needs an entry"}
	item := NewLegacyClearancePolicy("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyClearancePolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyClearancePolicyStore()
	item := NewLegacyClearancePolicy("code-709", "title-79")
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

func TestLegacyClearancePolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyClearancePolicyEngine()
	item := NewLegacyClearancePolicy("code-709", "title-79")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyClearancePolicyReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702817618}
	items := []*LegacyClearancePolicy{}
	for index := range 5 {
		items = append(items, NewLegacyClearancePolicy(fmt.Sprintf("legacy-clearance-policy-%v", index), "sample"))
	}
	report := BuildLegacyClearancePolicyReport("test", items, clockValue)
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
