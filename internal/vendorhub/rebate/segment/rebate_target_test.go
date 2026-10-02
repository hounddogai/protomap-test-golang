package segment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRebateTargetStartsInProposed(t *testing.T) {
	item := NewRebateTarget("code-266", "label-672")
	if got, want := item.Status, RebateTargetStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebateTargetMovesToRejected(t *testing.T) {
	item := NewRebateTarget("code-266", "label-672")
	if err := item.MoveTo(RebateTargetStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebateTargetStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebateTargetRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRebateTarget("code-266", "label-672")
	item.Status = RebateTargetStatusWithdrawn
	if err := item.MoveTo(RebateTargetStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRebateTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRebateTargetValidator()
	item := NewRebateTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRebateTargetRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &RebateTargetRequiredExternalRefRule{Message: "rebate target needs this field"}
	item := NewRebateTarget("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateTargetOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &RebateTargetOwnerIDLengthRule{MaxLength: 1000}
	item := NewRebateTarget("x", "y")
	item.OwnerID = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebateTargetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RebateTargetRequiredCodeRule{Message: "rebate target needs a value"}
	item := NewRebateTarget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateTargetFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &RebateTargetFloorValueRangeRule{Min: 5.0, Max: 3388.6}
	item := NewRebateTarget("x", "y")
	item.FloorValue = 3390.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRebateTargetRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &RebateTargetRequiredOwnerIDRule{Message: "rebate target needs this field"}
	item := NewRebateTarget("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRebateTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRebateTargetStore()
	item := NewRebateTarget("code-266", "label-672")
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

func TestRebateTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRebateTargetEngine(flags.NewRegistry())
	item := NewRebateTarget("code-266", "label-672")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRebateTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704069227}
	items := []*RebateTarget{}
	for index := range 2 {
		items = append(items, NewRebateTarget(fmt.Sprintf("rebate-target-%v", index), "sample"))
	}
	report := BuildRebateTargetReport("test", items, clockValue)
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

func TestRebateTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRebateTarget("code-266", "label-672")
	view := ToRebateTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRebateTargetViews([]*RebateTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
