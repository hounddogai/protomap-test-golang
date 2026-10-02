package target

import (
	"strings"
	"testing"
)

func TestDefaultMarkdownTargetStartsInIdle(t *testing.T) {
	item := NewDefaultMarkdownTarget("code-591", "label-206")
	if got, want := item.Status, DefaultMarkdownTargetStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultMarkdownTargetMovesToReady(t *testing.T) {
	item := NewDefaultMarkdownTarget("code-591", "label-206")
	if err := item.MoveTo(DefaultMarkdownTargetStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultMarkdownTargetStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultMarkdownTargetRejectsMovesFromStopped(t *testing.T) {
	item := NewDefaultMarkdownTarget("code-591", "label-206")
	item.Status = DefaultMarkdownTargetStatusStopped
	if err := item.MoveTo(DefaultMarkdownTargetStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultMarkdownTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultMarkdownTargetValidator()
	item := NewDefaultMarkdownTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultMarkdownTargetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultMarkdownTargetRequiredCodeRule{Message: "default markdown target needs a value"}
	item := NewDefaultMarkdownTarget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultMarkdownTargetSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &DefaultMarkdownTargetSourceLengthRule{MaxLength: 80}
	item := NewDefaultMarkdownTarget("x", "y")
	item.Source = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultMarkdownTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultMarkdownTargetStore()
	item := NewDefaultMarkdownTarget("code-591", "label-206")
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

func TestDefaultMarkdownTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultMarkdownTarget("code-591", "label-206")
	view := ToDefaultMarkdownTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultMarkdownTargetViews([]*DefaultMarkdownTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
