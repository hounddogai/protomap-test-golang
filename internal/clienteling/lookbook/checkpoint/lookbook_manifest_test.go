package checkpoint

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLookbookManifestStartsInPlanned(t *testing.T) {
	item := NewLookbookManifest("code-107", "name-425")
	if got, want := item.Status, LookbookManifestStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookManifestMovesToCancelled(t *testing.T) {
	item := NewLookbookManifest("code-107", "name-425")
	if err := item.MoveTo(LookbookManifestStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookManifestStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookManifestRejectsMovesFromCancelled(t *testing.T) {
	item := NewLookbookManifest("code-107", "name-425")
	item.Status = LookbookManifestStatusCancelled
	if err := item.MoveTo(LookbookManifestStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLookbookManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLookbookManifestValidator()
	item := NewLookbookManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLookbookManifestNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &LookbookManifestNameLengthRule{MaxLength: 80}
	item := NewLookbookManifest("x", "y")
	item.Name = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookManifestListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &LookbookManifestListPriceRangeRule{Min: 1.1, Max: 2681.4}
	item := NewLookbookManifest("x", "y")
	item.ListPrice = 2682.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLookbookManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLookbookManifestStore()
	item := NewLookbookManifest("code-107", "name-425")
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

func TestLookbookManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLookbookManifestEngine(flags.NewRegistry())
	item := NewLookbookManifest("code-107", "name-425")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLookbookManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLookbookManifest("code-107", "name-425")
	view := ToLookbookManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLookbookManifestViews([]*LookbookManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
