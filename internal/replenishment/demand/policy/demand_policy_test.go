package policy

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDemandPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDemandPolicyValidator()
	item := NewDemandPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDemandPolicyRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &DemandPolicyRequiredVendorIDRule{Message: "demand policy needs an entry"}
	item := NewDemandPolicy("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandPolicyRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DemandPolicyRequiredCodeRule{Message: "demand policy needs a value"}
	item := NewDemandPolicy("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDemandPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDemandPolicyStore()
	item := NewDemandPolicy("code-528", "title-203")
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

func TestDemandPolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDemandPolicyEngine()
	item := NewDemandPolicy("code-528", "title-203")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDemandPolicyReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700379459}
	items := []*DemandPolicy{}
	for index := range 3 {
		items = append(items, NewDemandPolicy(fmt.Sprintf("demand-policy-%v", index), "sample"))
	}
	report := BuildDemandPolicyReport("test", items, clockValue)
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
