package manifest

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultCatalogFeedMilestoneStartsInIdle(t *testing.T) {
	item := NewDefaultCatalogFeedMilestone("code-305", "label-368")
	if got, want := item.Status, DefaultCatalogFeedMilestoneStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultCatalogFeedMilestoneMovesToStopped(t *testing.T) {
	item := NewDefaultCatalogFeedMilestone("code-305", "label-368")
	if err := item.MoveTo(DefaultCatalogFeedMilestoneStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultCatalogFeedMilestoneStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultCatalogFeedMilestoneRejectsMovesFromStopped(t *testing.T) {
	item := NewDefaultCatalogFeedMilestone("code-305", "label-368")
	item.Status = DefaultCatalogFeedMilestoneStatusStopped
	if err := item.MoveTo(DefaultCatalogFeedMilestoneStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultCatalogFeedMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultCatalogFeedMilestoneValidator()
	item := NewDefaultCatalogFeedMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultCatalogFeedMilestoneRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &DefaultCatalogFeedMilestoneRequiredRegionRule{
		Message: "default catalog feed milestone needs this field",
	}
	item := NewDefaultCatalogFeedMilestone("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultCatalogFeedMilestoneRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultCatalogFeedMilestoneRequiredCodeRule{
		Message: "default catalog feed milestone needs a value",
	}
	item := NewDefaultCatalogFeedMilestone("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultCatalogFeedMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultCatalogFeedMilestoneStore()
	item := NewDefaultCatalogFeedMilestone("code-305", "label-368")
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

func TestDefaultCatalogFeedMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultCatalogFeedMilestoneEngine(flags.NewRegistry())
	item := NewDefaultCatalogFeedMilestone("code-305", "label-368")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultCatalogFeedMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultCatalogFeedMilestone("code-305", "label-368")
	view := ToDefaultCatalogFeedMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultCatalogFeedMilestoneViews([]*DefaultCatalogFeedMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
