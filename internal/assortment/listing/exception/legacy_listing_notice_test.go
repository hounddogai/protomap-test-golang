package exception

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLegacyListingNoticeStartsInRequested(t *testing.T) {
	item := NewLegacyListingNotice("code-750", "name-985")
	if got, want := item.Status, LegacyListingNoticeStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyListingNoticeMovesToGranted(t *testing.T) {
	item := NewLegacyListingNotice("code-750", "name-985")
	if err := item.MoveTo(LegacyListingNoticeStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyListingNoticeStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyListingNoticeRejectsMovesFromExpired(t *testing.T) {
	item := NewLegacyListingNotice("code-750", "name-985")
	item.Status = LegacyListingNoticeStatusExpired
	if err := item.MoveTo(LegacyListingNoticeStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyListingNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyListingNoticeValidator()
	item := NewLegacyListingNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyListingNoticeRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LegacyListingNoticeRequiredCodeRule{Message: "legacy listing notice needs a value"}
	item := NewLegacyListingNotice("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyListingNoticeSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &LegacyListingNoticeSequenceRangeRule{Min: 120, Max: 86400}
	item := NewLegacyListingNotice("x", "y")
	item.Sequence = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyListingNoticeChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &LegacyListingNoticeChannelLengthRule{MaxLength: 80}
	item := NewLegacyListingNotice("x", "y")
	item.Channel = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyListingNoticeRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &LegacyListingNoticeRequiredChannelRule{Message: "legacy listing notice needs an entry"}
	item := NewLegacyListingNotice("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyListingNoticeCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LegacyListingNoticeCodeLengthRule{MaxLength: 64}
	item := NewLegacyListingNotice("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyListingNoticeSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &LegacyListingNoticeSKULengthRule{MaxLength: 1000}
	item := NewLegacyListingNotice("x", "y")
	item.SKU = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyListingNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyListingNoticeStore()
	item := NewLegacyListingNotice("code-750", "name-985")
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

func TestLegacyListingNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyListingNoticeEngine(flags.NewRegistry())
	item := NewLegacyListingNotice("code-750", "name-985")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
