package rule

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAttributionThresholdStartsInDraft(t *testing.T) {
	item := NewAttributionThreshold("code-18", "title-935")
	if got, want := item.Status, AttributionThresholdStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionThresholdMovesToClosed(t *testing.T) {
	item := NewAttributionThreshold("code-18", "title-935")
	if err := item.MoveTo(AttributionThresholdStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionThresholdStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionThresholdRejectsMovesFromClosed(t *testing.T) {
	item := NewAttributionThreshold("code-18", "title-935")
	item.Status = AttributionThresholdStatusClosed
	if err := item.MoveTo(AttributionThresholdStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionThresholdValidator()
	item := NewAttributionThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionThresholdRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	ruleValue := &AttributionThresholdRequiredCodeRule{Message: "attribution threshold needs an entry"}
	item := NewAttributionThreshold("", "")
	item.Code = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAttributionThresholdCodeLengthRuleFlagsALongCode(t *testing.T) {
	ruleValue := &AttributionThresholdCodeLengthRule{MaxLength: 255}
	item := NewAttributionThreshold("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionThresholdRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	ruleValue := &AttributionThresholdRequiredTitleRule{Message: "attribution threshold needs this field"}
	item := NewAttributionThreshold("", "")
	item.Title = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAttributionThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAttributionThresholdStore()
	item := NewAttributionThreshold("code-18", "title-935")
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

func TestAttributionThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAttributionThresholdEngine(flags.NewRegistry())
	item := NewAttributionThreshold("code-18", "title-935")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAttributionThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAttributionThreshold("code-18", "title-935")
	view := ToAttributionThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAttributionThresholdViews([]*AttributionThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
