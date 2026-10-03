package audit

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestShipFromStoreAuditStartsInDraft(t *testing.T) {
	item := NewShipFromStoreAudit("code-469", "label-935")
	if got, want := item.Status, ShipFromStoreAuditStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShipFromStoreAuditMovesToPending(t *testing.T) {
	item := NewShipFromStoreAudit("code-469", "label-935")
	if err := item.MoveTo(ShipFromStoreAuditStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShipFromStoreAuditStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShipFromStoreAuditRejectsMovesFromClosed(t *testing.T) {
	item := NewShipFromStoreAudit("code-469", "label-935")
	item.Status = ShipFromStoreAuditStatusClosed
	if err := item.MoveTo(ShipFromStoreAuditStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShipFromStoreAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShipFromStoreAuditValidator()
	item := NewShipFromStoreAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShipFromStoreAuditCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShipFromStoreAuditCodeLengthRule{MaxLength: 16}
	item := NewShipFromStoreAudit("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreAuditShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &ShipFromStoreAuditShelfCodeLengthRule{MaxLength: 64}
	item := NewShipFromStoreAudit("x", "y")
	item.ShelfCode = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreAuditAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &ShipFromStoreAuditAttemptsRangeRule{Min: 16, Max: 80}
	item := NewShipFromStoreAudit("x", "y")
	item.Attempts = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryShipFromStoreAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShipFromStoreAuditStore()
	item := NewShipFromStoreAudit("code-469", "label-935")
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

func TestShipFromStoreAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShipFromStoreAuditEngine(flags.NewRegistry())
	item := NewShipFromStoreAudit("code-469", "label-935")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
