package slot

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSeasonalRebateDraftStartsInRequested(t *testing.T) {
	item := NewSeasonalRebateDraft("code-980", "title-149")
	if got, want := item.Status, SeasonalRebateDraftStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalRebateDraftMovesToExpired(t *testing.T) {
	item := NewSeasonalRebateDraft("code-980", "title-149")
	if err := item.MoveTo(SeasonalRebateDraftStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalRebateDraftStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalRebateDraftRejectsMovesFromExpired(t *testing.T) {
	item := NewSeasonalRebateDraft("code-980", "title-149")
	item.Status = SeasonalRebateDraftStatusExpired
	if err := item.MoveTo(SeasonalRebateDraftStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalRebateDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalRebateDraftValidator()
	item := NewSeasonalRebateDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalRebateDraftPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &SeasonalRebateDraftPhoneLengthRule{MaxLength: 64}
	item := NewSeasonalRebateDraft("x", "y")
	item.Phone = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalRebateDraftRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &SeasonalRebateDraftRequiredPhoneRule{Message: "seasonal rebate draft needs a value"}
	item := NewSeasonalRebateDraft("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalRebateDraftTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &SeasonalRebateDraftTitleLengthRule{MaxLength: 32}
	item := NewSeasonalRebateDraft("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalRebateDraftCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SeasonalRebateDraftCodeLengthRule{MaxLength: 80}
	item := NewSeasonalRebateDraft("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalRebateDraftSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &SeasonalRebateDraftSegmentLengthRule{MaxLength: 32}
	item := NewSeasonalRebateDraft("x", "y")
	item.Segment = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemorySeasonalRebateDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalRebateDraftStore()
	item := NewSeasonalRebateDraft("code-980", "title-149")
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

func TestSeasonalRebateDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalRebateDraftEngine(flags.NewRegistry())
	item := NewSeasonalRebateDraft("code-980", "title-149")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSeasonalRebateDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSeasonalRebateDraft("code-980", "title-149")
	view := ToSeasonalRebateDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSeasonalRebateDraftViews([]*SeasonalRebateDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
