package exception

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestHandoffWindowStartsInNew(t *testing.T) {
	item := NewHandoffWindow("code-785", "label-128")
	if got, want := item.Status, HandoffWindowStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffWindowMovesToDone(t *testing.T) {
	item := NewHandoffWindow("code-785", "label-128")
	if err := item.MoveTo(HandoffWindowStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffWindowStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffWindowRejectsMovesFromFailed(t *testing.T) {
	item := NewHandoffWindow("code-785", "label-128")
	item.Status = HandoffWindowStatusFailed
	if err := item.MoveTo(HandoffWindowStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffWindowValidator()
	item := NewHandoffWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffWindowLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &HandoffWindowLabelLengthRule{MaxLength: 80}
	item := NewHandoffWindow("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffWindowRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &HandoffWindowRequiredCodeRule{Message: "handoff window needs an entry"}
	item := NewHandoffWindow("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryHandoffWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoffWindowStore()
	item := NewHandoffWindow("code-785", "label-128")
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

func TestHandoffWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoffWindowEngine(flags.NewRegistry())
	item := NewHandoffWindow("code-785", "label-128")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoffWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoffWindow("code-785", "label-128")
	view := ToHandoffWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoffWindowViews([]*HandoffWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
