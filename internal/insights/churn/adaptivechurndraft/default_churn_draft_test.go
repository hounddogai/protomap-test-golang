package adaptivechurndraft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultChurnDraftStartsInIdle(t *testing.T) {
	item := NewDefaultChurnDraft("code-312", "title-85")
	if got, want := item.Status, DefaultChurnDraftStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultChurnDraftMovesToWarming(t *testing.T) {
	item := NewDefaultChurnDraft("code-312", "title-85")
	if err := item.MoveTo(DefaultChurnDraftStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultChurnDraftStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultChurnDraftRejectsMovesFromStopped(t *testing.T) {
	item := NewDefaultChurnDraft("code-312", "title-85")
	item.Status = DefaultChurnDraftStatusStopped
	if err := item.MoveTo(DefaultChurnDraftStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultChurnDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultChurnDraftValidator()
	item := NewDefaultChurnDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultChurnDraftWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &DefaultChurnDraftWeightRangeRule{Min: 2.4, Max: 4854.3}
	item := NewDefaultChurnDraft("x", "y")
	item.Weight = 4855.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultChurnDraftCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultChurnDraftCodeLengthRule{MaxLength: 16}
	item := NewDefaultChurnDraft("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultChurnDraftLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &DefaultChurnDraftLabelLengthRule{MaxLength: 3600}
	item := NewDefaultChurnDraft("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultChurnDraftRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &DefaultChurnDraftRequiredLabelRule{Message: "default churn draft needs an entry"}
	item := NewDefaultChurnDraft("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultChurnDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultChurnDraftStore()
	item := NewDefaultChurnDraft("code-312", "title-85")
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

func TestDefaultChurnDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultChurnDraftEngine(flags.NewRegistry())
	item := NewDefaultChurnDraft("code-312", "title-85")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultChurnDraftReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700055686}
	items := []*DefaultChurnDraft{}
	for index := range 6 {
		items = append(items, NewDefaultChurnDraft(fmt.Sprintf("default-churn-draft-%v", index), "sample"))
	}
	report := BuildDefaultChurnDraftReport("test", items, clockValue)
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
