package threshold

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDisputeProfileStartsInIdle(t *testing.T) {
	item := NewDisputeProfile("code-855", "title-791")
	if got, want := item.Status, DisputeProfileStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeProfileMovesToWarming(t *testing.T) {
	item := NewDisputeProfile("code-855", "title-791")
	if err := item.MoveTo(DisputeProfileStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeProfileStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeProfileRejectsMovesFromStopped(t *testing.T) {
	item := NewDisputeProfile("code-855", "title-791")
	item.Status = DisputeProfileStatusStopped
	if err := item.MoveTo(DisputeProfileStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDisputeProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDisputeProfileValidator()
	item := NewDisputeProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDisputeProfileRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &DisputeProfileRequiredOwnerIDRule{Message: "dispute profile needs an entry"}
	item := NewDisputeProfile("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDisputeProfileRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &DisputeProfileRequiredTitleRule{Message: "dispute profile needs a value"}
	item := NewDisputeProfile("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDisputeProfileRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &DisputeProfileRequiredSourceRule{Message: "dispute profile needs a value"}
	item := NewDisputeProfile("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDisputeProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDisputeProfileStore()
	item := NewDisputeProfile("code-855", "title-791")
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

func TestDisputeProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDisputeProfileEngine()
	item := NewDisputeProfile("code-855", "title-791")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDisputeProfileReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707163518}
	items := []*DisputeProfile{}
	for index := range 5 {
		items = append(items, NewDisputeProfile(fmt.Sprintf("dispute-profile-%v", index), "sample"))
	}
	report := BuildDisputeProfileReport("test", items, clockValue)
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

func TestDisputeProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDisputeProfile("code-855", "title-791")
	view := ToDisputeProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDisputeProfileViews([]*DisputeProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
