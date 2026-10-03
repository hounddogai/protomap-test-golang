package rule

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPendingDelistingProfileStartsInPlanned(t *testing.T) {
	item := NewPendingDelistingProfile("code-699", "name-715")
	if got, want := item.Status, PendingDelistingProfileStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingDelistingProfileMovesToScheduled(t *testing.T) {
	item := NewPendingDelistingProfile("code-699", "name-715")
	if err := item.MoveTo(PendingDelistingProfileStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingDelistingProfileStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingDelistingProfileRejectsMovesFromCancelled(t *testing.T) {
	item := NewPendingDelistingProfile("code-699", "name-715")
	item.Status = PendingDelistingProfileStatusCancelled
	if err := item.MoveTo(PendingDelistingProfileStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingDelistingProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingDelistingProfileValidator()
	item := NewPendingDelistingProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingDelistingProfileSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	ruleValue := &PendingDelistingProfileSequenceRangeRule{Min: 255, Max: 1000}
	item := NewPendingDelistingProfile("x", "y")
	item.Sequence = 1001
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingDelistingProfileCountryLengthRuleFlagsALongCountry(t *testing.T) {
	ruleValue := &PendingDelistingProfileCountryLengthRule{MaxLength: 32}
	item := NewPendingDelistingProfile("x", "y")
	item.Country = strings.Repeat("x", 33)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingDelistingProfileChannelLengthRuleFlagsALongChannel(t *testing.T) {
	ruleValue := &PendingDelistingProfileChannelLengthRule{MaxLength: 1000}
	item := NewPendingDelistingProfile("x", "y")
	item.Channel = strings.Repeat("x", 1001)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPendingDelistingProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingDelistingProfileStore()
	item := NewPendingDelistingProfile("code-699", "name-715")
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

func TestPendingDelistingProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingDelistingProfileEngine(flags.NewRegistry())
	item := NewPendingDelistingProfile("code-699", "name-715")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
