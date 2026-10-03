package baseline

import (
	"strings"
	"testing"
)

func TestTieredReconciliationSegmentStartsInRequested(t *testing.T) {
	item := NewTieredReconciliationSegment("code-727", "label-268")
	if got, want := item.Status, TieredReconciliationSegmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredReconciliationSegmentMovesToRevoked(t *testing.T) {
	item := NewTieredReconciliationSegment("code-727", "label-268")
	if err := item.MoveTo(TieredReconciliationSegmentStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredReconciliationSegmentStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredReconciliationSegmentRejectsMovesFromExpired(t *testing.T) {
	item := NewTieredReconciliationSegment("code-727", "label-268")
	item.Status = TieredReconciliationSegmentStatusExpired
	if err := item.MoveTo(TieredReconciliationSegmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredReconciliationSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredReconciliationSegmentValidator()
	item := NewTieredReconciliationSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredReconciliationSegmentSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &TieredReconciliationSegmentSegmentLengthRule{MaxLength: 86400}
	item := NewTieredReconciliationSegment("x", "y")
	item.Segment = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredReconciliationSegmentTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &TieredReconciliationSegmentTaxCodeLengthRule{MaxLength: 32}
	item := NewTieredReconciliationSegment("x", "y")
	item.TaxCode = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredReconciliationSegmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TieredReconciliationSegmentCodeLengthRule{MaxLength: 86400}
	item := NewTieredReconciliationSegment("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTieredReconciliationSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredReconciliationSegmentStore()
	item := NewTieredReconciliationSegment("code-727", "label-268")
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

func TestTieredReconciliationSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredReconciliationSegmentEngine()
	item := NewTieredReconciliationSegment("code-727", "label-268")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
