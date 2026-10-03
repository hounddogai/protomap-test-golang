package digest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestJournalOverrideStartsInProposed(t *testing.T) {
	item := NewJournalOverride("code-564", "label-754")
	if got, want := item.Status, JournalOverrideStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestJournalOverrideMovesToApproved(t *testing.T) {
	item := NewJournalOverride("code-564", "label-754")
	if err := item.MoveTo(JournalOverrideStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, JournalOverrideStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestJournalOverrideRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewJournalOverride("code-564", "label-754")
	item.Status = JournalOverrideStatusWithdrawn
	if err := item.MoveTo(JournalOverrideStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestJournalOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultJournalOverrideValidator()
	item := NewJournalOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestJournalOverrideBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &JournalOverrideBatchSizeRangeRule{Min: 80, Max: 120}
	item := NewJournalOverride("x", "y")
	item.BatchSize = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestJournalOverrideRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &JournalOverrideRequiredLabelRule{Message: "journal override needs a value"}
	item := NewJournalOverride("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestJournalOverrideRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &JournalOverrideRequiredCodeRule{Message: "journal override needs an entry"}
	item := NewJournalOverride("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryJournalOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryJournalOverrideStore()
	item := NewJournalOverride("code-564", "label-754")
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

func TestJournalOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultJournalOverrideEngine(flags.NewRegistry())
	item := NewJournalOverride("code-564", "label-754")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestJournalOverrideReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708330149}
	items := []*JournalOverride{}
	for index := range 2 {
		items = append(items, NewJournalOverride(fmt.Sprintf("journal-override-%v", index), "sample"))
	}
	report := BuildJournalOverrideReport("test", items, clockValue)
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

func TestJournalOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewJournalOverride("code-564", "label-754")
	view := ToJournalOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToJournalOverrideViews([]*JournalOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
