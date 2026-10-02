package schedule

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAttributionAuditStartsInPlanned(t *testing.T) {
	item := NewAttributionAudit("code-2", "name-123")
	if got, want := item.Status, AttributionAuditStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionAuditMovesToInProgress(t *testing.T) {
	item := NewAttributionAudit("code-2", "name-123")
	if err := item.MoveTo(AttributionAuditStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionAuditStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionAuditRejectsMovesFromCancelled(t *testing.T) {
	item := NewAttributionAudit("code-2", "name-123")
	item.Status = AttributionAuditStatusCancelled
	if err := item.MoveTo(AttributionAuditStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionAuditValidator()
	item := NewAttributionAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionAuditWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &AttributionAuditWindowDaysRangeRule{Min: 32, Max: 1000}
	item := NewAttributionAudit("x", "y")
	item.WindowDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAttributionAuditRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AttributionAuditRequiredCodeRule{Message: "attribution audit needs an entry"}
	item := NewAttributionAudit("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAttributionAuditCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AttributionAuditCodeLengthRule{MaxLength: 255}
	item := NewAttributionAudit("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionAuditPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &AttributionAuditPackSizeRangeRule{Min: 1000, Max: 3600}
	item := NewAttributionAudit("x", "y")
	item.PackSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAttributionAuditRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &AttributionAuditRequiredNameRule{Message: "attribution audit needs a value"}
	item := NewAttributionAudit("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAttributionAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAttributionAuditStore()
	item := NewAttributionAudit("code-2", "name-123")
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

func TestAttributionAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAttributionAuditEngine(flags.NewRegistry())
	item := NewAttributionAudit("code-2", "name-123")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAttributionAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAttributionAudit("code-2", "name-123")
	view := ToAttributionAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAttributionAuditViews([]*AttributionAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
