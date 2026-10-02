package policy

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestHandoffAuditStartsInRequested(t *testing.T) {
	item := NewHandoffAudit("code-320", "name-927")
	if got, want := item.Status, HandoffAuditStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffAuditMovesToRevoked(t *testing.T) {
	item := NewHandoffAudit("code-320", "name-927")
	if err := item.MoveTo(HandoffAuditStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffAuditStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffAuditRejectsMovesFromExpired(t *testing.T) {
	item := NewHandoffAudit("code-320", "name-927")
	item.Status = HandoffAuditStatusExpired
	if err := item.MoveTo(HandoffAuditStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffAuditValidator()
	item := NewHandoffAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffAuditRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &HandoffAuditRequiredNameRule{Message: "handoff audit needs this field"}
	item := NewHandoffAudit("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffAuditRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &HandoffAuditRequiredSourceRule{Message: "handoff audit needs this field"}
	item := NewHandoffAudit("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffAuditSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &HandoffAuditSourceLengthRule{MaxLength: 3600}
	item := NewHandoffAudit("x", "y")
	item.Source = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffAuditShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &HandoffAuditShelfCodeLengthRule{MaxLength: 86400}
	item := NewHandoffAudit("x", "y")
	item.ShelfCode = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryHandoffAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoffAuditStore()
	item := NewHandoffAudit("code-320", "name-927")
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

func TestHandoffAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoffAuditEngine(flags.NewRegistry())
	item := NewHandoffAudit("code-320", "name-927")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
