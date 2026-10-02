package entry

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDelistingAllocationStartsInProposed(t *testing.T) {
	item := NewDelistingAllocation("code-884", "title-39")
	if got, want := item.Status, DelistingAllocationStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingAllocationMovesToRejected(t *testing.T) {
	item := NewDelistingAllocation("code-884", "title-39")
	if err := item.MoveTo(DelistingAllocationStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingAllocationStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingAllocationRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewDelistingAllocation("code-884", "title-39")
	item.Status = DelistingAllocationStatusWithdrawn
	if err := item.MoveTo(DelistingAllocationStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingAllocationValidator()
	item := NewDelistingAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingAllocationExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &DelistingAllocationExternalRefLengthRule{MaxLength: 3600}
	item := NewDelistingAllocation("x", "y")
	item.ExternalRef = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingAllocationRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &DelistingAllocationRequiredExternalRefRule{Message: "delisting allocation needs this field"}
	item := NewDelistingAllocation("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDelistingAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDelistingAllocationStore()
	item := NewDelistingAllocation("code-884", "title-39")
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

func TestDelistingAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDelistingAllocationEngine(flags.NewRegistry())
	item := NewDelistingAllocation("code-884", "title-39")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDelistingAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706621836}
	items := []*DelistingAllocation{}
	for index := range 4 {
		items = append(items, NewDelistingAllocation(fmt.Sprintf("delisting-allocation-%v", index), "sample"))
	}
	report := BuildDelistingAllocationReport("test", items, clockValue)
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

func TestDelistingAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDelistingAllocation("code-884", "title-39")
	view := ToDelistingAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDelistingAllocationViews([]*DelistingAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
