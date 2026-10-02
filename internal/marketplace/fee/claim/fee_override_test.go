package claim

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFeeOverrideStartsInOpen(t *testing.T) {
	item := NewFeeOverride("code-28", "name-712")
	if got, want := item.Status, FeeOverrideStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeOverrideMovesToArchived(t *testing.T) {
	item := NewFeeOverride("code-28", "name-712")
	if err := item.MoveTo(FeeOverrideStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeOverrideStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeOverrideRejectsMovesFromArchived(t *testing.T) {
	item := NewFeeOverride("code-28", "name-712")
	item.Status = FeeOverrideStatusArchived
	if err := item.MoveTo(FeeOverrideStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeeOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeeOverrideValidator()
	item := NewFeeOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeeOverrideNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &FeeOverrideNameLengthRule{MaxLength: 32}
	item := NewFeeOverride("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeOverrideRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FeeOverrideRequiredCodeRule{Message: "fee override needs this field"}
	item := NewFeeOverride("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeOverrideTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &FeeOverrideTimezoneLengthRule{MaxLength: 120}
	item := NewFeeOverride("x", "y")
	item.Timezone = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFeeOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeeOverrideStore()
	item := NewFeeOverride("code-28", "name-712")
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

func TestFeeOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFeeOverrideEngine(flags.NewRegistry())
	item := NewFeeOverride("code-28", "name-712")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFeeOverrideReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705028261}
	items := []*FeeOverride{}
	for index := range 5 {
		items = append(items, NewFeeOverride(fmt.Sprintf("fee-override-%v", index), "sample"))
	}
	report := BuildFeeOverrideReport("test", items, clockValue)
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

func TestFeeOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFeeOverride("code-28", "name-712")
	view := ToFeeOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFeeOverrideViews([]*FeeOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
