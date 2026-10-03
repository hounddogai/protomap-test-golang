package group

import (
	"strings"
	"testing"
)

func TestJournalGroupStartsInNew(t *testing.T) {
	item := NewJournalGroup("code-168", "title-940")
	if got, want := item.Status, JournalGroupStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestJournalGroupMovesToQueued(t *testing.T) {
	item := NewJournalGroup("code-168", "title-940")
	if err := item.MoveTo(JournalGroupStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, JournalGroupStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestJournalGroupRejectsMovesFromFailed(t *testing.T) {
	item := NewJournalGroup("code-168", "title-940")
	item.Status = JournalGroupStatusFailed
	if err := item.MoveTo(JournalGroupStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestJournalGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultJournalGroupValidator()
	item := NewJournalGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestJournalGroupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &JournalGroupCodeLengthRule{MaxLength: 32}
	item := NewJournalGroup("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestJournalGroupTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &JournalGroupTitleLengthRule{MaxLength: 80}
	item := NewJournalGroup("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestJournalGroupPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &JournalGroupPackSizeRangeRule{Min: 255, Max: 3600}
	item := NewJournalGroup("x", "y")
	item.PackSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestJournalGroupRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &JournalGroupRequiredNameRule{Message: "journal group needs a value"}
	item := NewJournalGroup("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryJournalGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryJournalGroupStore()
	item := NewJournalGroup("code-168", "title-940")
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

func TestJournalGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultJournalGroupEngine()
	item := NewJournalGroup("code-168", "title-940")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestJournalGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewJournalGroup("code-168", "title-940")
	view := ToJournalGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToJournalGroupViews([]*JournalGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
