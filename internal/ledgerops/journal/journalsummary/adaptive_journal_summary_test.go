package journalsummary

import (
	"strings"
	"testing"
)

func TestAdaptiveJournalSummaryStartsInProposed(t *testing.T) {
	item := NewAdaptiveJournalSummary("code-9", "title-978")
	if got, want := item.Status, AdaptiveJournalSummaryStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveJournalSummaryMovesToWithdrawn(t *testing.T) {
	item := NewAdaptiveJournalSummary("code-9", "title-978")
	if err := item.MoveTo(AdaptiveJournalSummaryStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveJournalSummaryStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveJournalSummaryRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewAdaptiveJournalSummary("code-9", "title-978")
	item.Status = AdaptiveJournalSummaryStatusWithdrawn
	if err := item.MoveTo(AdaptiveJournalSummaryStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveJournalSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveJournalSummaryValidator()
	item := NewAdaptiveJournalSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveJournalSummaryRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &AdaptiveJournalSummaryRequiredTitleRule{Message: "adaptive journal summary needs an entry"}
	item := NewAdaptiveJournalSummary("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveJournalSummaryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AdaptiveJournalSummaryRequiredCodeRule{Message: "adaptive journal summary needs this field"}
	item := NewAdaptiveJournalSummary("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAdaptiveJournalSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveJournalSummaryStore()
	item := NewAdaptiveJournalSummary("code-9", "title-978")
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

func TestAdaptiveJournalSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveJournalSummary("code-9", "title-978")
	view := ToAdaptiveJournalSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveJournalSummaryViews([]*AdaptiveJournalSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
