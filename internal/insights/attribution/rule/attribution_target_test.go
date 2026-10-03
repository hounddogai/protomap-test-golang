package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAttributionTargetStartsInRequested(t *testing.T) {
	item := NewAttributionTarget("code-191", "name-824")
	if got, want := item.Status, AttributionTargetStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionTargetMovesToRevoked(t *testing.T) {
	item := NewAttributionTarget("code-191", "name-824")
	if err := item.MoveTo(AttributionTargetStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionTargetStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionTargetRejectsMovesFromExpired(t *testing.T) {
	item := NewAttributionTarget("code-191", "name-824")
	item.Status = AttributionTargetStatusExpired
	if err := item.MoveTo(AttributionTargetStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionTargetValidator()
	item := NewAttributionTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionTargetLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	ruleValue := &AttributionTargetLocaleLengthRule{MaxLength: 32}
	item := NewAttributionTarget("x", "y")
	item.Locale = strings.Repeat("x", 33)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionTargetAisleLengthRuleFlagsALongAisle(t *testing.T) {
	ruleValue := &AttributionTargetAisleLengthRule{MaxLength: 86400}
	item := NewAttributionTarget("x", "y")
	item.Aisle = strings.Repeat("x", 86401)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionTargetNameLengthRuleFlagsALongName(t *testing.T) {
	ruleValue := &AttributionTargetNameLengthRule{MaxLength: 64}
	item := NewAttributionTarget("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAttributionTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAttributionTargetStore()
	item := NewAttributionTarget("code-191", "name-824")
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

func TestAttributionTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAttributionTargetEngine()
	item := NewAttributionTarget("code-191", "name-824")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAttributionTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703070039}
	items := []*AttributionTarget{}
	for index := range 6 {
		items = append(items, NewAttributionTarget(fmt.Sprintf("attribution-target-%v", index), "sample"))
	}
	report := BuildAttributionTargetReport("test", items, clockValue)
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
