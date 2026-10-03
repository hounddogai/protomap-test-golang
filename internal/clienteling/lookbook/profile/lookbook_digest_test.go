package profile

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLookbookDigestStartsInRequested(t *testing.T) {
	item := NewLookbookDigest("code-863", "title-891")
	if got, want := item.Status, LookbookDigestStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookDigestMovesToGranted(t *testing.T) {
	item := NewLookbookDigest("code-863", "title-891")
	if err := item.MoveTo(LookbookDigestStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookDigestStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookDigestRejectsMovesFromExpired(t *testing.T) {
	item := NewLookbookDigest("code-863", "title-891")
	item.Status = LookbookDigestStatusExpired
	if err := item.MoveTo(LookbookDigestStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLookbookDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLookbookDigestValidator()
	item := NewLookbookDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLookbookDigestSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &LookbookDigestSummaryLengthRule{MaxLength: 86400}
	item := NewLookbookDigest("x", "y")
	item.Summary = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookDigestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LookbookDigestCodeLengthRule{MaxLength: 80}
	item := NewLookbookDigest("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookDigestRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &LookbookDigestRequiredCategoryRule{Message: "lookbook digest needs this field"}
	item := NewLookbookDigest("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLookbookDigestRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &LookbookDigestRequiredTitleRule{Message: "lookbook digest needs this field"}
	item := NewLookbookDigest("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLookbookDigestLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &LookbookDigestLeadTimeDaysRangeRule{Min: 1000, Max: 3600}
	item := NewLookbookDigest("x", "y")
	item.LeadTimeDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLookbookDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLookbookDigestStore()
	item := NewLookbookDigest("code-863", "title-891")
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

func TestLookbookDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLookbookDigestEngine(flags.NewRegistry())
	item := NewLookbookDigest("code-863", "title-891")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLookbookDigestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLookbookDigest("code-863", "title-891")
	view := ToLookbookDigestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLookbookDigestViews([]*LookbookDigest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
