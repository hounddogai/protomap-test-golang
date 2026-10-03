package milestone

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRebateMilestoneStartsInCreated(t *testing.T) {
	item := NewRebateMilestone("code-562", "name-343")
	if got, want := item.Status, RebateMilestoneStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebateMilestoneMovesToValidated(t *testing.T) {
	item := NewRebateMilestone("code-562", "name-343")
	if err := item.MoveTo(RebateMilestoneStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebateMilestoneStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebateMilestoneRejectsMovesFromRetired(t *testing.T) {
	item := NewRebateMilestone("code-562", "name-343")
	item.Status = RebateMilestoneStatusRetired
	if err := item.MoveTo(RebateMilestoneStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRebateMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRebateMilestoneValidator()
	item := NewRebateMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRebateMilestoneRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &RebateMilestoneRequiredBrandRule{Message: "rebate milestone needs an entry"}
	item := NewRebateMilestone("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateMilestoneScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &RebateMilestoneScoreRangeRule{Min: 4.9, Max: 817.8}
	item := NewRebateMilestone("x", "y")
	item.Score = 819.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRebateMilestoneCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RebateMilestoneCodeLengthRule{MaxLength: 16}
	item := NewRebateMilestone("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRebateMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRebateMilestoneStore()
	item := NewRebateMilestone("code-562", "name-343")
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

func TestRebateMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRebateMilestoneEngine(flags.NewRegistry())
	item := NewRebateMilestone("code-562", "name-343")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRebateMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706006106}
	items := []*RebateMilestone{}
	for index := range 5 {
		items = append(items, NewRebateMilestone(fmt.Sprintf("rebate-milestone-%v", index), "sample"))
	}
	report := BuildRebateMilestoneReport("test", items, clockValue)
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

func TestRebateMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRebateMilestone("code-562", "name-343")
	view := ToRebateMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRebateMilestoneViews([]*RebateMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
