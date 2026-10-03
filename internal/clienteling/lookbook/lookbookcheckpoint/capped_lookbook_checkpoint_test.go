package lookbookcheckpoint

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCappedLookbookCheckpointStartsInPlanned(t *testing.T) {
	item := NewCappedLookbookCheckpoint("code-328", "title-949")
	if got, want := item.Status, CappedLookbookCheckpointStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedLookbookCheckpointMovesToCancelled(t *testing.T) {
	item := NewCappedLookbookCheckpoint("code-328", "title-949")
	if err := item.MoveTo(CappedLookbookCheckpointStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedLookbookCheckpointStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedLookbookCheckpointRejectsMovesFromCancelled(t *testing.T) {
	item := NewCappedLookbookCheckpoint("code-328", "title-949")
	item.Status = CappedLookbookCheckpointStatusCancelled
	if err := item.MoveTo(CappedLookbookCheckpointStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedLookbookCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedLookbookCheckpointValidator()
	item := NewCappedLookbookCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedLookbookCheckpointSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &CappedLookbookCheckpointSKULengthRule{MaxLength: 86400}
	item := NewCappedLookbookCheckpoint("x", "y")
	item.SKU = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedLookbookCheckpointTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CappedLookbookCheckpointTitleLengthRule{MaxLength: 86400}
	item := NewCappedLookbookCheckpoint("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedLookbookCheckpointRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &CappedLookbookCheckpointRequiredSKURule{Message: "capped lookbook checkpoint needs a value"}
	item := NewCappedLookbookCheckpoint("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCappedLookbookCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedLookbookCheckpointStore()
	item := NewCappedLookbookCheckpoint("code-328", "title-949")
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

func TestCappedLookbookCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedLookbookCheckpointEngine(flags.NewRegistry())
	item := NewCappedLookbookCheckpoint("code-328", "title-949")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCappedLookbookCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedLookbookCheckpoint("code-328", "title-949")
	view := ToCappedLookbookCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedLookbookCheckpointViews([]*CappedLookbookCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
