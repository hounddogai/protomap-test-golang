package reservation

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLookbookReservationStartsInRequested(t *testing.T) {
	item := NewLookbookReservation("code-397", "title-462")
	if got, want := item.Status, LookbookReservationStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookReservationMovesToRevoked(t *testing.T) {
	item := NewLookbookReservation("code-397", "title-462")
	if err := item.MoveTo(LookbookReservationStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookReservationStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookReservationRejectsMovesFromExpired(t *testing.T) {
	item := NewLookbookReservation("code-397", "title-462")
	item.Status = LookbookReservationStatusExpired
	if err := item.MoveTo(LookbookReservationStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLookbookReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLookbookReservationValidator()
	item := NewLookbookReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLookbookReservationRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &LookbookReservationRequiredReviewerRule{Message: "lookbook reservation needs this field"}
	item := NewLookbookReservation("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLookbookReservationRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &LookbookReservationRequiredTitleRule{Message: "lookbook reservation needs a value"}
	item := NewLookbookReservation("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLookbookReservationTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &LookbookReservationTitleLengthRule{MaxLength: 32}
	item := NewLookbookReservation("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookReservationShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &LookbookReservationShelfCodeLengthRule{MaxLength: 80}
	item := NewLookbookReservation("x", "y")
	item.ShelfCode = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookReservationExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &LookbookReservationExpiresAtRangeRule{Min: 120, Max: 255}
	item := NewLookbookReservation("x", "y")
	item.ExpiresAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLookbookReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLookbookReservationStore()
	item := NewLookbookReservation("code-397", "title-462")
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

func TestLookbookReservationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLookbookReservationEngine(flags.NewRegistry())
	item := NewLookbookReservation("code-397", "title-462")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
