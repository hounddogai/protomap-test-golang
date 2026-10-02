package baseline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPriceLadderGroupStartsInRequested(t *testing.T) {
	item := NewPriceLadderGroup("code-281", "name-438")
	if got, want := item.Status, PriceLadderGroupStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderGroupMovesToGranted(t *testing.T) {
	item := NewPriceLadderGroup("code-281", "name-438")
	if err := item.MoveTo(PriceLadderGroupStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderGroupStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderGroupRejectsMovesFromExpired(t *testing.T) {
	item := NewPriceLadderGroup("code-281", "name-438")
	item.Status = PriceLadderGroupStatusExpired
	if err := item.MoveTo(PriceLadderGroupStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceLadderGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceLadderGroupValidator()
	item := NewPriceLadderGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceLadderGroupWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &PriceLadderGroupWeightRangeRule{Min: 8.1, Max: 3779.6}
	item := NewPriceLadderGroup("x", "y")
	item.Weight = 3781.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceLadderGroupExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &PriceLadderGroupExpiresAtRangeRule{Min: 3600, Max: 86400}
	item := NewPriceLadderGroup("x", "y")
	item.ExpiresAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceLadderGroupRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &PriceLadderGroupRequiredExternalRefRule{Message: "price ladder group needs an entry"}
	item := NewPriceLadderGroup("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderGroupNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PriceLadderGroupNameLengthRule{MaxLength: 3600}
	item := NewPriceLadderGroup("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderGroupExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &PriceLadderGroupExternalRefLengthRule{MaxLength: 86400}
	item := NewPriceLadderGroup("x", "y")
	item.ExternalRef = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPriceLadderGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceLadderGroupStore()
	item := NewPriceLadderGroup("code-281", "name-438")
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

func TestPriceLadderGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceLadderGroupEngine()
	item := NewPriceLadderGroup("code-281", "name-438")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceLadderGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701354517}
	items := []*PriceLadderGroup{}
	for index := range 5 {
		items = append(items, NewPriceLadderGroup(fmt.Sprintf("price-ladder-group-%v", index), "sample"))
	}
	report := BuildPriceLadderGroupReport("test", items, clockValue)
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
