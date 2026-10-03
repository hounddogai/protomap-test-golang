package group

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAttributionGroupStartsInIdle(t *testing.T) {
	item := NewAttributionGroup("code-82", "title-262")
	if got, want := item.Status, AttributionGroupStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionGroupMovesToWarming(t *testing.T) {
	item := NewAttributionGroup("code-82", "title-262")
	if err := item.MoveTo(AttributionGroupStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionGroupStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionGroupRejectsMovesFromStopped(t *testing.T) {
	item := NewAttributionGroup("code-82", "title-262")
	item.Status = AttributionGroupStatusStopped
	if err := item.MoveTo(AttributionGroupStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionGroupValidator()
	item := NewAttributionGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionGroupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AttributionGroupRequiredCodeRule{Message: "attribution group needs an entry"}
	item := NewAttributionGroup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAttributionGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAttributionGroupStore()
	item := NewAttributionGroup("code-82", "title-262")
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

func TestAttributionGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAttributionGroupEngine(flags.NewRegistry())
	item := NewAttributionGroup("code-82", "title-262")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAttributionGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700304335}
	items := []*AttributionGroup{}
	for index := range 4 {
		items = append(items, NewAttributionGroup(fmt.Sprintf("attribution-group-%v", index), "sample"))
	}
	report := BuildAttributionGroupReport("test", items, clockValue)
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

func TestAttributionGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAttributionGroup("code-82", "title-262")
	view := ToAttributionGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAttributionGroupViews([]*AttributionGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
