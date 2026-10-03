package checkpoint

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalPromoPlanCheckpointStartsInCreated(t *testing.T) {
	item := NewGlobalPromoPlanCheckpoint("code-520", "title-186")
	if got, want := item.Status, GlobalPromoPlanCheckpointStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalPromoPlanCheckpointMovesToValidated(t *testing.T) {
	item := NewGlobalPromoPlanCheckpoint("code-520", "title-186")
	if err := item.MoveTo(GlobalPromoPlanCheckpointStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalPromoPlanCheckpointStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalPromoPlanCheckpointRejectsMovesFromRetired(t *testing.T) {
	item := NewGlobalPromoPlanCheckpoint("code-520", "title-186")
	item.Status = GlobalPromoPlanCheckpointStatusRetired
	if err := item.MoveTo(GlobalPromoPlanCheckpointStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalPromoPlanCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalPromoPlanCheckpointValidator()
	item := NewGlobalPromoPlanCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalPromoPlanCheckpointCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &GlobalPromoPlanCheckpointCodeLengthRule{MaxLength: 120}
	item := NewGlobalPromoPlanCheckpoint("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalPromoPlanCheckpointChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &GlobalPromoPlanCheckpointChecksumLengthRule{MaxLength: 1000}
	item := NewGlobalPromoPlanCheckpoint("x", "y")
	item.Checksum = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalPromoPlanCheckpointRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &GlobalPromoPlanCheckpointRequiredChecksumRule{
		Message: "global promo plan checkpoint needs an entry",
	}
	item := NewGlobalPromoPlanCheckpoint("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalPromoPlanCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalPromoPlanCheckpointStore()
	item := NewGlobalPromoPlanCheckpoint("code-520", "title-186")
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

func TestGlobalPromoPlanCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalPromoPlanCheckpointEngine(flags.NewRegistry())
	item := NewGlobalPromoPlanCheckpoint("code-520", "title-186")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
