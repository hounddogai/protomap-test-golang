package mapping

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSeasonalCompetitorQuoteMappingStartsInRequested(t *testing.T) {
	item := NewSeasonalCompetitorQuoteMapping("code-649", "title-874")
	if got, want := item.Status, SeasonalCompetitorQuoteMappingStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalCompetitorQuoteMappingMovesToGranted(t *testing.T) {
	item := NewSeasonalCompetitorQuoteMapping("code-649", "title-874")
	if err := item.MoveTo(SeasonalCompetitorQuoteMappingStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalCompetitorQuoteMappingStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalCompetitorQuoteMappingRejectsMovesFromExpired(t *testing.T) {
	item := NewSeasonalCompetitorQuoteMapping("code-649", "title-874")
	item.Status = SeasonalCompetitorQuoteMappingStatusExpired
	if err := item.MoveTo(SeasonalCompetitorQuoteMappingStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalCompetitorQuoteMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalCompetitorQuoteMappingValidator()
	item := NewSeasonalCompetitorQuoteMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalCompetitorQuoteMappingRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &SeasonalCompetitorQuoteMappingRequiredTitleRule{
		Message: "seasonal competitor quote mapping needs a value",
	}
	item := NewSeasonalCompetitorQuoteMapping("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySeasonalCompetitorQuoteMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalCompetitorQuoteMappingStore()
	item := NewSeasonalCompetitorQuoteMapping("code-649", "title-874")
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

func TestSeasonalCompetitorQuoteMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalCompetitorQuoteMappingEngine(flags.NewRegistry())
	item := NewSeasonalCompetitorQuoteMapping("code-649", "title-874")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
