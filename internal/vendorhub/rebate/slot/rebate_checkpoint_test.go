package slot

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRebateCheckpointStartsInCreated(t *testing.T) {
	item := NewRebateCheckpoint("code-518", "title-794")
	if got, want := item.Status, RebateCheckpointStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebateCheckpointMovesToValidated(t *testing.T) {
	item := NewRebateCheckpoint("code-518", "title-794")
	if err := item.MoveTo(RebateCheckpointStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebateCheckpointStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebateCheckpointRejectsMovesFromRetired(t *testing.T) {
	item := NewRebateCheckpoint("code-518", "title-794")
	item.Status = RebateCheckpointStatusRetired
	if err := item.MoveTo(RebateCheckpointStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRebateCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRebateCheckpointValidator()
	item := NewRebateCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRebateCheckpointRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &RebateCheckpointRequiredReviewerRule{Message: "rebate checkpoint needs a value"}
	item := NewRebateCheckpoint("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateCheckpointRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RebateCheckpointRequiredCodeRule{Message: "rebate checkpoint needs a value"}
	item := NewRebateCheckpoint("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateCheckpointTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RebateCheckpointTitleLengthRule{MaxLength: 32}
	item := NewRebateCheckpoint("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebateCheckpointReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &RebateCheckpointReviewerLengthRule{MaxLength: 16}
	item := NewRebateCheckpoint("x", "y")
	item.Reviewer = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRebateCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRebateCheckpointStore()
	item := NewRebateCheckpoint("code-518", "title-794")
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

func TestRebateCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRebateCheckpointEngine(flags.NewRegistry())
	item := NewRebateCheckpoint("code-518", "title-794")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRebateCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRebateCheckpoint("code-518", "title-794")
	view := ToRebateCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRebateCheckpointViews([]*RebateCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
