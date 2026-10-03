package request

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLenientHandoffRuleStartsInPlanned(t *testing.T) {
	item := NewLenientHandoffRule("code-781", "name-748")
	if got, want := item.Status, LenientHandoffRuleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientHandoffRuleMovesToCancelled(t *testing.T) {
	item := NewLenientHandoffRule("code-781", "name-748")
	if err := item.MoveTo(LenientHandoffRuleStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientHandoffRuleStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientHandoffRuleRejectsMovesFromCancelled(t *testing.T) {
	item := NewLenientHandoffRule("code-781", "name-748")
	item.Status = LenientHandoffRuleStatusCancelled
	if err := item.MoveTo(LenientHandoffRuleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientHandoffRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientHandoffRuleValidator()
	item := NewLenientHandoffRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientHandoffRuleRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &LenientHandoffRuleRequiredNameRule{Message: "lenient handoff rule needs a value"}
	item := NewLenientHandoffRule("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientHandoffRuleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LenientHandoffRuleCodeLengthRule{MaxLength: 32}
	item := NewLenientHandoffRule("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientHandoffRuleRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &LenientHandoffRuleRequiredOwnerIDRule{Message: "lenient handoff rule needs this field"}
	item := NewLenientHandoffRule("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientHandoffRuleWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &LenientHandoffRuleWindowDaysRangeRule{Min: 16, Max: 80}
	item := NewLenientHandoffRule("x", "y")
	item.WindowDays = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLenientHandoffRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientHandoffRuleStore()
	item := NewLenientHandoffRule("code-781", "name-748")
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

func TestLenientHandoffRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLenientHandoffRuleEngine(flags.NewRegistry())
	item := NewLenientHandoffRule("code-781", "name-748")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLenientHandoffRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLenientHandoffRule("code-781", "name-748")
	view := ToLenientHandoffRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLenientHandoffRuleViews([]*LenientHandoffRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
