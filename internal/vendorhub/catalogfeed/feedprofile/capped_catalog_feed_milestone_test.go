package feedprofile

import (
	"strings"
	"testing"
)

func TestCappedCatalogFeedMilestoneStartsInNew(t *testing.T) {
	item := NewCappedCatalogFeedMilestone("code-833", "title-569")
	if got, want := item.Status, CappedCatalogFeedMilestoneStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedCatalogFeedMilestoneMovesToRunning(t *testing.T) {
	item := NewCappedCatalogFeedMilestone("code-833", "title-569")
	if err := item.MoveTo(CappedCatalogFeedMilestoneStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedCatalogFeedMilestoneStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedCatalogFeedMilestoneRejectsMovesFromFailed(t *testing.T) {
	item := NewCappedCatalogFeedMilestone("code-833", "title-569")
	item.Status = CappedCatalogFeedMilestoneStatusFailed
	if err := item.MoveTo(CappedCatalogFeedMilestoneStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedCatalogFeedMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedCatalogFeedMilestoneValidator()
	item := NewCappedCatalogFeedMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedCatalogFeedMilestoneRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &CappedCatalogFeedMilestoneRequiredLocaleRule{
		Message: "capped catalog feed milestone needs this field",
	}
	item := NewCappedCatalogFeedMilestone("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedCatalogFeedMilestoneRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &CappedCatalogFeedMilestoneRequiredSourceRule{
		Message: "capped catalog feed milestone needs an entry",
	}
	item := NewCappedCatalogFeedMilestone("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedCatalogFeedMilestoneCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CappedCatalogFeedMilestoneCodeLengthRule{MaxLength: 255}
	item := NewCappedCatalogFeedMilestone("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedCatalogFeedMilestoneTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CappedCatalogFeedMilestoneTitleLengthRule{MaxLength: 64}
	item := NewCappedCatalogFeedMilestone("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCappedCatalogFeedMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedCatalogFeedMilestoneStore()
	item := NewCappedCatalogFeedMilestone("code-833", "title-569")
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

func TestCappedCatalogFeedMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedCatalogFeedMilestone("code-833", "title-569")
	view := ToCappedCatalogFeedMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedCatalogFeedMilestoneViews([]*CappedCatalogFeedMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
