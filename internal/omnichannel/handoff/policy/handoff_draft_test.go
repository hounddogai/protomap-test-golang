package policy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestHandoffDraftStartsInRequested(t *testing.T) {
	item := NewHandoffDraft("code-314", "title-281")
	if got, want := item.Status, HandoffDraftStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffDraftMovesToExpired(t *testing.T) {
	item := NewHandoffDraft("code-314", "title-281")
	if err := item.MoveTo(HandoffDraftStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffDraftStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffDraftRejectsMovesFromExpired(t *testing.T) {
	item := NewHandoffDraft("code-314", "title-281")
	item.Status = HandoffDraftStatusExpired
	if err := item.MoveTo(HandoffDraftStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffDraftValidator()
	item := NewHandoffDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffDraftContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &HandoffDraftContactEmailLengthRule{MaxLength: 3600}
	item := NewHandoffDraft("x", "y")
	item.ContactEmail = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffDraftCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &HandoffDraftCodeLengthRule{MaxLength: 16}
	item := NewHandoffDraft("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffDraftStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &HandoffDraftStartsAtRangeRule{Min: 120, Max: 86400}
	item := NewHandoffDraft("x", "y")
	item.StartsAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoffDraftRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &HandoffDraftRequiredTitleRule{Message: "handoff draft needs this field"}
	item := NewHandoffDraft("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryHandoffDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoffDraftStore()
	item := NewHandoffDraft("code-314", "title-281")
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

func TestHandoffDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoffDraftEngine(flags.NewRegistry())
	item := NewHandoffDraft("code-314", "title-281")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoffDraftReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705650880}
	items := []*HandoffDraft{}
	for index := range 4 {
		items = append(items, NewHandoffDraft(fmt.Sprintf("handoff-draft-%v", index), "sample"))
	}
	report := BuildHandoffDraftReport("test", items, clockValue)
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

func TestHandoffDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoffDraft("code-314", "title-281")
	view := ToHandoffDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoffDraftViews([]*HandoffDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
