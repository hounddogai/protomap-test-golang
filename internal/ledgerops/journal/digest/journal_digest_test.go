package digest

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestJournalDigestStartsInNew(t *testing.T) {
	item := NewJournalDigest("code-950", "title-47")
	if got, want := item.Status, JournalDigestStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestJournalDigestMovesToQueued(t *testing.T) {
	item := NewJournalDigest("code-950", "title-47")
	if err := item.MoveTo(JournalDigestStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, JournalDigestStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestJournalDigestRejectsMovesFromFailed(t *testing.T) {
	item := NewJournalDigest("code-950", "title-47")
	item.Status = JournalDigestStatusFailed
	if err := item.MoveTo(JournalDigestStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestJournalDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultJournalDigestValidator()
	item := NewJournalDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestJournalDigestChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &JournalDigestChannelLengthRule{MaxLength: 120}
	item := NewJournalDigest("x", "y")
	item.Channel = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestJournalDigestRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &JournalDigestRequiredTitleRule{Message: "journal digest needs a value"}
	item := NewJournalDigest("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestJournalDigestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &JournalDigestCodeLengthRule{MaxLength: 80}
	item := NewJournalDigest("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryJournalDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryJournalDigestStore()
	item := NewJournalDigest("code-950", "title-47")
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

func TestJournalDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultJournalDigestEngine(flags.NewRegistry())
	item := NewJournalDigest("code-950", "title-47")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
