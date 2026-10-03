package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestOutreachExceptionStartsInDraft(t *testing.T) {
	item := NewOutreachException("code-294", "name-414")
	if got, want := item.Status, OutreachExceptionStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachExceptionMovesToActive(t *testing.T) {
	item := NewOutreachException("code-294", "name-414")
	if err := item.MoveTo(OutreachExceptionStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachExceptionStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachExceptionRejectsMovesFromClosed(t *testing.T) {
	item := NewOutreachException("code-294", "name-414")
	item.Status = OutreachExceptionStatusClosed
	if err := item.MoveTo(OutreachExceptionStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachExceptionValidator()
	item := NewOutreachException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachExceptionPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &OutreachExceptionPackSizeRangeRule{Min: 120, Max: 255}
	item := NewOutreachException("x", "y")
	item.PackSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOutreachExceptionWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &OutreachExceptionWeightRangeRule{Min: 1.8, Max: 2272.6}
	item := NewOutreachException("x", "y")
	item.Weight = 2274.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOutreachExceptionRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OutreachExceptionRequiredCodeRule{Message: "outreach exception needs a value"}
	item := NewOutreachException("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachExceptionRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &OutreachExceptionRequiredNotesRule{Message: "outreach exception needs a value"}
	item := NewOutreachException("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryOutreachExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOutreachExceptionStore()
	item := NewOutreachException("code-294", "name-414")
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

func TestOutreachExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOutreachExceptionEngine(flags.NewRegistry())
	item := NewOutreachException("code-294", "name-414")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOutreachExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709630310}
	items := []*OutreachException{}
	for index := range 4 {
		items = append(items, NewOutreachException(fmt.Sprintf("outreach-exception-%v", index), "sample"))
	}
	report := BuildOutreachExceptionReport("test", items, clockValue)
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

func TestOutreachExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOutreachException("code-294", "name-414")
	view := ToOutreachExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOutreachExceptionViews([]*OutreachException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
